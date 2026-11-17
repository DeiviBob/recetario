package usuarios

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"recetario/internal/plataforma/limite"
	"recetario/internal/plataforma/sesion"
)

// ErrNoEncontrado lo devuelve el repositorio cuando no hay fila. No llega a la API.
var ErrNoEncontrado = errors.New("no encontrado")

// Cuenta es un usuario con su hash de contraseña. PasswordHash vacío = no
// puede ingresar (anónimo o eliminado).
type Cuenta struct {
	Usuario
	PasswordHash string
	// EsSistema = cuenta oficial (ARQUITECTURA §13.38): no se borra.
	EsSistema bool
}

// Autor es el nick de un usuario y si su cuenta está eliminada.
type Autor struct {
	Nick      Nick
	Eliminado bool
}

// Sesion es una fila de sesiones. El token nunca se guarda: solo su hash.
type Sesion struct {
	TokenHash   []byte
	UsuarioID   uuid.UUID
	CreadaEn    time.Time
	ExpiraEn    time.Time
	UltimoUsoEn time.Time
}

// Repositorio es lo que el módulo necesita de la base (lo implementa usuarios/postgres).
type Repositorio interface {
	// CrearUsuario devuelve ErrNickTomado si el nick ya existe (incluso de una cuenta eliminada).
	CrearUsuario(ctx context.Context, u Usuario, passwordHash string, creado time.Time) error
	// CuentaPorNick solo encuentra cuentas no eliminadas.
	CuentaPorNick(ctx context.Context, nick Nick) (Cuenta, error)
	UsuarioPorID(ctx context.Context, id uuid.UUID) (Usuario, error)
	// AutorPorID encuentra también cuentas eliminadas; eliminado indica si lo está.
	AutorPorID(ctx context.Context, id uuid.UUID) (nick Nick, eliminado bool, err error)
	// AutoresPorIDs es AutorPorID para varios; los ids que no existen no aparecen.
	AutoresPorIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Autor, error)

	CrearSesion(ctx context.Context, s Sesion) error
	// SesionVigente devuelve ErrNoEncontrado si no existe, venció, pasó el tope
	// absoluto o el usuario está eliminado.
	SesionVigente(ctx context.Context, tokenHash []byte, ahora time.Time) (Sesion, error)
	TocarSesion(ctx context.Context, tokenHash []byte, ahora, expira time.Time) error
	BorrarSesion(ctx context.Context, tokenHash []byte) error
	BorrarSesionesVencidas(ctx context.Context, usuarioID uuid.UUID, ahora time.Time) error
	// BarrerSesionesVencidas borra hasta lote sesiones de cualquier usuario con
	// expira_en <= ahora y devuelve cuántas borró.
	BarrerSesionesVencidas(ctx context.Context, ahora time.Time, lote int) (int, error)

	// Borrado de cuenta (ARQUITECTURA §9).

	// EnTx corre fn en una transacción (el pgx.Tx viaja en el contexto).
	EnTx(ctx context.Context, fn func(ctx context.Context) error) error
	// HashPorID devuelve el hash de una cuenta vigente ("" si no tiene) y si es de sistema.
	// ErrNoEncontrado si no existe o está eliminada.
	HashPorID(ctx context.Context, id uuid.UUID) (hash string, esSistema bool, err error)
	// BloquearParaEliminar fija el lock_timeout de la transacción y bloquea la cuenta
	// (FOR UPDATE). Devuelve su hash; ErrNoEncontrado si ya está eliminada o es de sistema.
	BloquearParaEliminar(ctx context.Context, id uuid.UUID, plazo time.Duration) (string, error)
	// MarcarEliminado pone eliminado_en y borra el hash (no puede volver a ingresar).
	MarcarEliminado(ctx context.Context, id uuid.UUID, ahora time.Time) error
	// BorrarSesionesDe borra todas las sesiones del usuario.
	BorrarSesionesDe(ctx context.Context, usuarioID uuid.UUID) error
	// BloquearVigente bloquea la cuenta (FOR NO KEY UPDATE) si no está eliminada; false si lo
	// está. tope es su tope de recetas (nil = sin tope).
	BloquearVigente(ctx context.Context, id uuid.UUID) (vigente bool, tope *int, err error)

	// Cuenta de sistema (cmd/cuenta-sistema, ARQUITECTURA §13.38).

	// CrearUsuarioSistema crea la cuenta con es_sistema y sin tope. ErrNickTomado si el nick existe.
	CrearUsuarioSistema(ctx context.Context, u Usuario, passwordHash string, creado time.Time) error
	// EstadoDeNick dice si la cuenta del nick es de sistema y si está eliminada (incluye
	// eliminadas). ErrNoEncontrado si no existe.
	EstadoDeNick(ctx context.Context, nick Nick) (esSistema, eliminado bool, err error)
	// CambiarHashSistema cambia el hash de la cuenta de sistema vigente del nick y devuelve
	// su id. ErrNoEncontrado si no hay una.
	CambiarHashSistema(ctx context.Context, nick Nick, passwordHash string) (uuid.UUID, error)
}

// RecetasDeCuenta es lo que el borrado de cuenta necesita de recetas (lo implementa
// recetas.Servicio): con conservarPublicas, las públicas vigentes pasan a anonimo con
// su media (R15); el resto se borra; basadaEn deja de apuntar al usuario.
type RecetasDeCuenta interface {
	AnonimizarOEliminarDe(ctx context.Context, usuarioID uuid.UUID, conservarPublicas bool, anonimo uuid.UUID) error
}

// ColeccionesDeCuenta borra (soft delete) todas las colecciones del usuario (lo implementa colecciones.Servicio).
type ColeccionesDeCuenta interface {
	EliminarDe(ctx context.Context, usuarioID uuid.UUID) error
}

// Hasheador hashea y verifica contraseñas (lo implementa Argon2).
type Hasheador interface {
	Hashear(ctx context.Context, contrasena string) (string, error)
	Verificar(ctx context.Context, contrasena, hash string) (bool, error)
}

// ContadorPublicas cuenta lo público de un usuario para su perfil (lo implementan
// recetas.Servicio y colecciones.Servicio).
type ContadorPublicas interface {
	ContarPublicasDe(ctx context.Context, usuarioID uuid.UUID) (int, error)
}

// Lo que el módulo expone a la plataforma: el servicio valida sesiones.
var _ sesion.Validador = (*Servicio)(nil)

// Limitador es el rate limit que usa el servicio.
type Limitador = limite.Limitador
