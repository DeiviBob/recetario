package usuarios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"recetario/internal/plataforma/ids"
	"recetario/internal/plataforma/limite"
	"recetario/internal/plataforma/sesion"
)

// Límites de intentos (ARQUITECTURA §4). El de nick solo es más alto que el de
// nick + IP para que un atacante desde una IP no trabe el ingreso de otra persona.
var (
	LimiteRegistroPorIP    = limite.Regla{Max: 5, Ventana: time.Hour}
	LimiteIngresoPorIP     = limite.Regla{Max: 30, Ventana: time.Minute}
	LimiteIngresoPorNickIP = limite.Regla{Max: 10, Ventana: time.Minute}
	LimiteIngresoPorNick   = limite.Regla{Max: 100, Ventana: time.Hour}
	// Borrar la cuenta pide la contraseña: con una cookie robada serviría para probarlas.
	LimiteEliminarPorUsuario = limite.Regla{Max: 5, Ventana: time.Hour}
	LimiteEliminarPorIP      = limite.Regla{Max: 30, Ventana: time.Hour}
)

// PlazoBloqueoBorrado es el lock_timeout de la transacción del borrado de cuenta: si
// otra operación tiene bloqueada una de sus filas más que esto, no se borra nada (503).
const PlazoBloqueoBorrado = 3 * time.Second

// NoSePudoEliminar es una falla de la transacción del borrado de cuenta (bloqueo que
// no se liberó a tiempo, error de la base…). Se hizo rollback: nada cambió (→ 503).
type NoSePudoEliminar struct{ Err error }

func (e *NoSePudoEliminar) Error() string { return "no se pudo eliminar la cuenta: " + e.Err.Error() }

func (e *NoSePudoEliminar) Unwrap() error { return e.Err }

const contrasenaSenuelo = "señuelo-para-igualar-tiempos"

// CampoInvalido es un error de validación de un campo de entrada.
type CampoInvalido struct {
	Campo string
	Err   error
}

// ErrorValidacion junta los campos inválidos de una solicitud (→ 422).
type ErrorValidacion struct {
	Campos []CampoInvalido
}

func (e *ErrorValidacion) Error() string {
	partes := make([]string, len(e.Campos))
	for i, c := range e.Campos {
		partes[i] = c.Campo + ": " + c.Err.Error()
	}
	return "validación: " + strings.Join(partes, ", ")
}

// LimiteExcedido es ErrDemasiadosIntentos con el tiempo de espera (→ 429 + Retry-After).
type LimiteExcedido struct {
	Espera time.Duration
}

func (e *LimiteExcedido) Error() string { return ErrDemasiadosIntentos.Error() }

// Unwrap permite errors.Is(err, ErrDemasiadosIntentos) y Codigo(err).
func (e *LimiteExcedido) Unwrap() error { return ErrDemasiadosIntentos }

// Ingreso es el resultado de registrarse o ingresar: el usuario y la sesión
// nueva. Token va a la cookie y nunca se guarda.
type Ingreso struct {
	Usuario  Usuario
	Token    string
	ExpiraEn time.Time
}

// Servicio son los casos de uso de cuentas y sesiones.
type Servicio struct {
	repo      Repositorio
	hasheador Hasheador
	limitador Limitador
	reloj     func() time.Time

	muSenuelo sync.Mutex
	senuelo   string

	// Contadores del perfil público. Se asignan después de crear recetas y
	// colecciones, que dependen de este servicio (UsarContadores).
	recetasPublicas, coleccionesPublicas ContadorPublicas

	// Borrado de cuenta (UsarBorrado), por el mismo motivo.
	recetasDeCuenta     RecetasDeCuenta
	coleccionesDeCuenta ColeccionesDeCuenta
	plazoBloqueo        time.Duration
}

// Perfil es lo que muestra /@nick.
type Perfil struct {
	Nick                Nick
	EsSistema           bool
	RecetasPublicas     int
	ColeccionesPublicas int
}

// ErrPerfilNoEncontrado se devuelve con un nick inexistente, eliminado, reservado o con formato inválido (→ 404).
var ErrPerfilNoEncontrado = nuevoError("no_encontrado")

// NuevoServicio crea el servicio. reloj es time.Now en main.
func NuevoServicio(repo Repositorio, h Hasheador, l Limitador, reloj func() time.Time) *Servicio {
	return &Servicio{repo: repo, hasheador: h, limitador: l, reloj: reloj, plazoBloqueo: PlazoBloqueoBorrado}
}

// UsarBorrado conecta recetas y colecciones para el borrado de cuenta. Lo llama main una vez.
func (s *Servicio) UsarBorrado(recetas RecetasDeCuenta, colecciones ColeccionesDeCuenta) {
	s.recetasDeCuenta, s.coleccionesDeCuenta = recetas, colecciones
}

// UsarPlazoBloqueo cambia el lock_timeout del borrado (los tests lo bajan). Antes de servir.
func (s *Servicio) UsarPlazoBloqueo(d time.Duration) { s.plazoBloqueo = d }

// UsarContadores conecta los contadores del perfil (recetas y colecciones públicas).
// Lo llama main una vez, antes de servir.
func (s *Servicio) UsarContadores(recetas, colecciones ContadorPublicas) {
	s.recetasPublicas, s.coleccionesPublicas = recetas, colecciones
}

// ahora en UTC y con la precisión de Postgres (microsegundos), para que lo que
// se calcula en Go coincida con lo que se lee de la base.
func (s *Servicio) ahora() time.Time {
	return s.reloj().UTC().Truncate(time.Microsecond)
}

func (s *Servicio) permitir(clave string, r limite.Regla) error {
	if ok, espera := s.limitador.Permitir(clave, r); !ok {
		return &LimiteExcedido{Espera: espera}
	}
	return nil
}

// Registrar crea la cuenta e inicia sesión.
func (s *Servicio) Registrar(ctx context.Context, ip, nickEntrada, contrasenaEntrada string) (Ingreso, error) {
	nick, errNick := NormalizarNick(nickEntrada)
	contrasena, errContrasena := NormalizarContrasena(contrasenaEntrada)
	var v ErrorValidacion
	if errNick != nil {
		v.Campos = append(v.Campos, CampoInvalido{Campo: "nick", Err: errNick})
	}
	if errContrasena != nil {
		v.Campos = append(v.Campos, CampoInvalido{Campo: "contrasena", Err: errContrasena})
	}
	if len(v.Campos) > 0 {
		return Ingreso{}, &v
	}
	// El límite se cuenta después de validar: un error de tipeo no gasta intentos.
	if err := s.permitir("registro:ip:"+ip, LimiteRegistroPorIP); err != nil {
		return Ingreso{}, err
	}

	hash, err := s.hasheador.Hashear(ctx, contrasena)
	if err != nil {
		return Ingreso{}, fmt.Errorf("hashear contraseña: %w", err)
	}
	id, err := ids.Nuevo()
	if err != nil {
		return Ingreso{}, err
	}
	u := Usuario{ID: id, Nick: nick}
	if err := s.repo.CrearUsuario(ctx, u, hash, s.ahora()); err != nil {
		return Ingreso{}, err
	}
	return s.crearSesion(ctx, u)
}

// Ingresar verifica nick y contraseña e inicia una sesión nueva. Cualquier
// falla de credenciales (nick inválido o inexistente, cuenta eliminada,
// contraseña incorrecta) es ErrCredencialesInvalidas, y tarda lo mismo: si no
// hay hash contra el cual comparar, se compara contra uno señuelo.
// tokenPrevio es el hash de la sesión que traía la solicitud (puede ser nil):
// se cierra antes de crear la nueva.
func (s *Servicio) Ingresar(ctx context.Context, ip, nickEntrada, contrasenaEntrada string, tokenPrevio []byte) (Ingreso, error) {
	if err := s.permitir("ingreso:ip:"+ip, LimiteIngresoPorIP); err != nil {
		return Ingreso{}, err
	}
	nick, errNick := NormalizarNickExistente(nickEntrada)
	if errNick == nil {
		if err := s.permitir("ingreso:nick-ip:"+string(nick)+"|"+ip, LimiteIngresoPorNickIP); err != nil {
			return Ingreso{}, err
		}
		if err := s.permitir("ingreso:nick:"+string(nick), LimiteIngresoPorNick); err != nil {
			return Ingreso{}, err
		}
	}
	contrasena, errContrasena := NormalizarContrasena(contrasenaEntrada)

	var cuenta Cuenta
	errCuenta := ErrNoEncontrado
	if errNick == nil {
		cuenta, errCuenta = s.repo.CuentaPorNick(ctx, nick)
		if errCuenta != nil && !errors.Is(errCuenta, ErrNoEncontrado) {
			return Ingreso{}, errCuenta
		}
	}
	hash := cuenta.PasswordHash
	if errCuenta != nil || hash == "" || errContrasena != nil {
		if err := s.verificarSenuelo(ctx, contrasenaEntrada); err != nil {
			return Ingreso{}, err
		}
		return Ingreso{}, ErrCredencialesInvalidas
	}
	ok, err := s.hasheador.Verificar(ctx, contrasena, hash)
	if err != nil {
		return Ingreso{}, fmt.Errorf("verificar contraseña: %w", err)
	}
	if !ok {
		return Ingreso{}, ErrCredencialesInvalidas
	}

	if tokenPrevio != nil {
		if err := s.repo.BorrarSesion(ctx, tokenPrevio); err != nil {
			return Ingreso{}, err
		}
	}
	if err := s.repo.BorrarSesionesVencidas(ctx, cuenta.ID, s.ahora()); err != nil {
		return Ingreso{}, err
	}
	return s.crearSesion(ctx, cuenta.Usuario)
}

// verificarSenuelo gasta el mismo tiempo que una verificación real.
func (s *Servicio) verificarSenuelo(ctx context.Context, contrasena string) error {
	senuelo, err := s.hashSenuelo(ctx)
	if err != nil {
		return err
	}
	if _, err := s.hasheador.Verificar(ctx, contrasena, senuelo); err != nil {
		return fmt.Errorf("verificar señuelo: %w", err)
	}
	return nil
}

// hashSenuelo se calcula la primera vez que hace falta (y se reintenta si falló).
func (s *Servicio) hashSenuelo(ctx context.Context) (string, error) {
	s.muSenuelo.Lock()
	defer s.muSenuelo.Unlock()
	if s.senuelo == "" {
		h, err := s.hasheador.Hashear(ctx, contrasenaSenuelo)
		if err != nil {
			return "", fmt.Errorf("preparar hash señuelo: %w", err)
		}
		s.senuelo = h
	}
	return s.senuelo, nil
}

func (s *Servicio) crearSesion(ctx context.Context, u Usuario) (Ingreso, error) {
	token, hash, err := sesion.NuevoToken()
	if err != nil {
		return Ingreso{}, fmt.Errorf("generar token: %w", err)
	}
	ahora := s.ahora()
	expira := VencimientoSesion(ahora, ahora)
	if err := s.repo.CrearSesion(ctx, Sesion{
		TokenHash: hash, UsuarioID: u.ID, CreadaEn: ahora, ExpiraEn: expira, UltimoUsoEn: ahora,
	}); err != nil {
		return Ingreso{}, err
	}
	return Ingreso{Usuario: u, Token: token, ExpiraEn: expira}, nil
}

// BarrerSesionesVencidas borra las sesiones vencidas de todos los usuarios, en lotes
// de SesionesPorLote hasta que un lote sale incompleto (tarea de fondo, cada hora;
// ARQUITECTURA §4). Cada lote es su propia sentencia: no bloquea la tabla de una vez.
// Devuelve cuántas borró, también si falla a mitad de camino.
func (s *Servicio) BarrerSesionesVencidas(ctx context.Context) (int, error) {
	total := 0
	for {
		n, err := s.repo.BarrerSesionesVencidas(ctx, s.ahora(), SesionesPorLote)
		total += n
		if err != nil || n < SesionesPorLote {
			return total, err
		}
	}
}

// Salir cierra la sesión del token (si existe). Es idempotente.
func (s *Servicio) Salir(ctx context.Context, tokenHash []byte) error {
	if tokenHash == nil {
		return nil
	}
	return s.repo.BorrarSesion(ctx, tokenHash)
}

// Yo devuelve el usuario de la sesión. usuarioID sale de la sesión, nunca del cliente.
func (s *Servicio) Yo(ctx context.Context, usuarioID uuid.UUID, autenticado bool) (Usuario, error) {
	if !autenticado {
		return Usuario{}, ErrNoAutenticado
	}
	u, err := s.repo.UsuarioPorID(ctx, usuarioID)
	if errors.Is(err, ErrNoEncontrado) {
		return Usuario{}, ErrNoAutenticado
	}
	return u, err
}

// EliminarCuenta borra la cuenta de la sesión (ARQUITECTURA §9). La contraseña se
// verifica antes de abrir la transacción (argon2 usa 64 MiB y tarda: no corre con
// filas bloqueadas). Dentro, en este orden para no cruzarse con otras escrituras:
// usuario (FOR UPDATE) → recetas (por id) → media → colecciones → usuario → sesiones.
// Si algo falla adentro, rollback y *NoSePudoEliminar.
func (s *Servicio) EliminarCuenta(ctx context.Context, ip string, usuarioID uuid.UUID, autenticado bool, contrasenaEntrada string, conservarPublicas bool) error {
	if !autenticado {
		return ErrNoAutenticado
	}
	// La cuenta de sistema no se borra (ARQUITECTURA §13.38): se responde antes de los
	// límites y de argon2, así que no gasta intentos ni prueba la contraseña.
	hash, esSistema, err := s.repo.HashPorID(ctx, usuarioID)
	if errors.Is(err, ErrNoEncontrado) {
		return ErrNoAutenticado
	}
	if err != nil {
		return err
	}
	if esSistema {
		return ErrCuentaSistema
	}
	if err := s.permitir("eliminar:usuario:"+usuarioID.String(), LimiteEliminarPorUsuario); err != nil {
		return err
	}
	if err := s.permitir("eliminar:ip:"+ip, LimiteEliminarPorIP); err != nil {
		return err
	}
	contrasena, errContrasena := NormalizarContrasena(contrasenaEntrada)
	if errContrasena != nil || hash == "" {
		return ErrContrasenaIncorrecta
	}
	ok, err := s.hasheador.Verificar(ctx, contrasena, hash)
	if err != nil {
		return fmt.Errorf("verificar contraseña: %w", err)
	}
	if !ok {
		return ErrContrasenaIncorrecta
	}

	err = s.repo.EnTx(ctx, func(ctx context.Context) error {
		actual, err := s.repo.BloquearParaEliminar(ctx, usuarioID, s.plazoBloqueo)
		if errors.Is(err, ErrNoEncontrado) {
			return ErrNoAutenticado // otra solicitud la borró mientras se verificaba
		}
		if err != nil {
			return err
		}
		if actual != hash {
			return ErrContrasenaIncorrecta
		}
		if err := s.recetasDeCuenta.AnonimizarOEliminarDe(ctx, usuarioID, conservarPublicas, IDAnonimo); err != nil {
			return fmt.Errorf("recetas: %w", err)
		}
		if err := s.coleccionesDeCuenta.EliminarDe(ctx, usuarioID); err != nil {
			return fmt.Errorf("colecciones: %w", err)
		}
		if err := s.repo.MarcarEliminado(ctx, usuarioID, s.ahora()); err != nil {
			return err
		}
		return s.repo.BorrarSesionesDe(ctx, usuarioID)
	})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNoAutenticado), errors.Is(err, ErrContrasenaIncorrecta):
		return err
	default:
		return &NoSePudoEliminar{Err: err}
	}
}

// BloquearVigente bloquea la cuenta hasta el fin de la transacción del contexto si no
// está eliminada (false si lo está). Lo usa recetas al crear: serializa las altas de un
// usuario (tope de recetas) y espera a un borrado de cuenta en curso.
// tope es el tope de recetas de la cuenta (nil = sin tope, cuenta de sistema).
func (s *Servicio) BloquearVigente(ctx context.Context, usuarioID uuid.UUID) (bool, *int, error) {
	return s.repo.BloquearVigente(ctx, usuarioID)
}

// NickDe devuelve el nick visible de un autor (sin '@'). Un autor eliminado se
// muestra como "anonimo". Lo usan otros módulos (recetas.Autores).
func (s *Servicio) NickDe(ctx context.Context, usuarioID uuid.UUID) (string, error) {
	nick, eliminado, err := s.repo.AutorPorID(ctx, usuarioID)
	if err != nil {
		return "", fmt.Errorf("autor %s: %w", usuarioID, err)
	}
	if eliminado {
		return string(NickAnonimo), nil
	}
	return string(nick), nil
}

// NicksDe es NickDe para varios autores en una sola consulta. Si falta alguno → error.
func (s *Servicio) NicksDe(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	autores, err := s.repo.AutoresPorIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		a, ok := autores[id]
		switch {
		case !ok:
			return nil, fmt.Errorf("autor %s: %w", id, ErrNoEncontrado)
		case a.Eliminado:
			out[id] = string(NickAnonimo)
		default:
			out[id] = string(a.Nick)
		}
	}
	return out, nil
}

// IDPublicoDeNick resuelve el nick de un perfil público (con o sin '@', sin distinguir
// mayúsculas). ok = false si el formato no es válido, es reservado (anonimo; la cuenta de
// sistema sí tiene perfil) o la cuenta no existe o está eliminada: para el perfil no se
// distinguen. Lo usan otros módulos.
func (s *Servicio) IDPublicoDeNick(ctx context.Context, entrada string) (uuid.UUID, bool, error) {
	c, ok, err := s.cuentaPublica(ctx, entrada)
	return c.ID, ok, err
}

func (s *Servicio) cuentaPublica(ctx context.Context, entrada string) (Cuenta, bool, error) {
	nick, err := NormalizarNickExistente(entrada)
	if err != nil {
		return Cuenta{}, false, nil
	}
	c, err := s.repo.CuentaPorNick(ctx, nick)
	if errors.Is(err, ErrNoEncontrado) {
		return Cuenta{}, false, nil
	}
	if err != nil {
		return Cuenta{}, false, fmt.Errorf("perfil %s: %w", nick, err)
	}
	return c, true, nil
}

// Perfil devuelve el perfil público de nick con la cantidad de recetas y colecciones
// públicas. ErrPerfilNoEncontrado si no hay perfil (ver IDPublicoDeNick).
func (s *Servicio) Perfil(ctx context.Context, entrada string) (Perfil, error) {
	c, ok, err := s.cuentaPublica(ctx, entrada)
	if err != nil {
		return Perfil{}, err
	}
	if !ok {
		return Perfil{}, ErrPerfilNoEncontrado
	}
	id := c.ID
	p := Perfil{Nick: c.Nick, EsSistema: c.EsSistema}
	if p.RecetasPublicas, err = s.recetasPublicas.ContarPublicasDe(ctx, id); err != nil {
		return Perfil{}, fmt.Errorf("recetas públicas: %w", err)
	}
	if p.ColeccionesPublicas, err = s.coleccionesPublicas.ContarPublicasDe(ctx, id); err != nil {
		return Perfil{}, fmt.Errorf("colecciones públicas: %w", err)
	}
	return p, nil
}

// ValidarSesion implementa sesion.Validador. Renueva el vencimiento como mucho
// cada IntervaloRenovarSesion, sin pasar el tope absoluto.
func (s *Servicio) ValidarSesion(ctx context.Context, tokenHash []byte) (sesion.Resultado, error) {
	ahora := s.ahora()
	ses, err := s.repo.SesionVigente(ctx, tokenHash, ahora)
	if errors.Is(err, ErrNoEncontrado) {
		return sesion.Resultado{}, sesion.ErrSesionInvalida
	}
	if err != nil {
		return sesion.Resultado{}, err
	}
	res := sesion.Resultado{UsuarioID: ses.UsuarioID, ExpiraEn: ses.ExpiraEn}
	if DebeRenovarSesion(ses.UltimoUsoEn, ahora) {
		expira := VencimientoSesion(ses.CreadaEn, ahora)
		if err := s.repo.TocarSesion(ctx, tokenHash, ahora, expira); err != nil {
			return sesion.Resultado{}, err
		}
		res.Renovada, res.ExpiraEn = true, expira
	}
	return res, nil
}

// Errores de la cuenta de sistema (cmd/cuenta-sistema). No llegan a la API.
var (
	// ErrNickSistemaOcupado: el nick de sistema lo tiene una cuenta que no es de sistema,
	// o la de sistema está eliminada (el nick no se libera).
	ErrNickSistemaOcupado = errors.New("@" + string(NickSistema) + " existe y no es una cuenta de sistema vigente")
	// ErrNoExisteCuentaSistema: se pidió rotar la contraseña de una cuenta que no existe.
	ErrNoExisteCuentaSistema = errors.New("no existe la cuenta de sistema @" + string(NickSistema))
)

// CrearCuentaSistema crea @recetario (es_sistema, sin tope de recetas; ARQUITECTURA
// §13.38) con esa contraseña, si no existe. creada = false si ya existía (no cambia nada,
// tampoco si otra corrida la creó al mismo tiempo). La contraseña no se guarda ni se
// loguea: solo su hash.
func (s *Servicio) CrearCuentaSistema(ctx context.Context, contrasena string) (creada bool, err error) {
	if ok, err := s.existeCuentaSistema(ctx); err != nil || ok {
		return false, err
	}
	hash, err := s.hashSistema(ctx, contrasena)
	if err != nil {
		return false, err
	}
	id, err := ids.Nuevo()
	if err != nil {
		return false, err
	}
	err = s.repo.CrearUsuarioSistema(ctx, Usuario{ID: id, Nick: NickSistema}, hash, s.ahora())
	if errors.Is(err, ErrNickTomado) {
		_, err = s.existeCuentaSistema(ctx) // otra corrida la creó recién
		return false, err
	}
	return err == nil, err
}

// existeCuentaSistema: true si @recetario existe como cuenta de sistema vigente; error si
// el nick lo tiene otra cuenta (ErrNickSistemaOcupado).
func (s *Servicio) existeCuentaSistema(ctx context.Context) (bool, error) {
	esSistema, eliminado, err := s.repo.EstadoDeNick(ctx, NickSistema)
	switch {
	case errors.Is(err, ErrNoEncontrado):
		return false, nil
	case err != nil:
		return false, err
	case !esSistema || eliminado:
		return false, ErrNickSistemaOcupado
	}
	return true, nil
}

// RotarContrasenaSistema cambia la contraseña de @recetario y cierra todas sus sesiones,
// en una transacción. ErrNoExisteCuentaSistema si no existe.
func (s *Servicio) RotarContrasenaSistema(ctx context.Context, contrasena string) error {
	hash, err := s.hashSistema(ctx, contrasena) // argon2 fuera de la transacción
	if err != nil {
		return err
	}
	return s.repo.EnTx(ctx, func(ctx context.Context) error {
		id, err := s.repo.CambiarHashSistema(ctx, NickSistema, hash)
		if errors.Is(err, ErrNoEncontrado) {
			return ErrNoExisteCuentaSistema
		}
		if err != nil {
			return fmt.Errorf("cambiar contraseña: %w", err)
		}
		return s.repo.BorrarSesionesDe(ctx, id)
	})
}

// hashSistema valida y hashea la contraseña. Los errores no la incluyen.
func (s *Servicio) hashSistema(ctx context.Context, contrasenaEntrada string) (string, error) {
	contrasena, err := NormalizarContrasena(contrasenaEntrada)
	if err != nil {
		return "", err
	}
	hash, err := s.hasheador.Hashear(ctx, contrasena)
	if err != nil {
		return "", fmt.Errorf("hashear contraseña: %w", err)
	}
	return hash, nil
}
