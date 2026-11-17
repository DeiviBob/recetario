package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"recetario/internal/plataforma/ids"
	"recetario/internal/plataforma/limite"
)

// Reglas de la subida y de la limpieza (ARQUITECTURA §8).
const (
	// SubidasPorHora por usuario (rate limit de POST /media).
	SubidasPorHora = 60
	// HuerfanaDespues es cuánto puede estar una foto sin receta antes de borrarse.
	HuerfanaDespues = 24 * time.Hour
	// HuerfanasPorPasada acota cada pasada de la limpieza.
	HuerfanasPorPasada = 500
	// versionMaxBytes acota lo que se lee de una versión guardada (pantalla ronda los 200 KB).
	versionMaxBytes = 8 << 20
)

var reglaSubidas = limite.Regla{Max: SubidasPorHora, Ventana: time.Hour}

// LimiteExcedido es ErrDemasiadosIntentos con el tiempo de espera (→ 429 + Retry-After).
type LimiteExcedido struct {
	Espera time.Duration
}

func (e *LimiteExcedido) Error() string { return ErrDemasiadosIntentos.Error() }

// Unwrap permite errors.Is(err, ErrDemasiadosIntentos) y Codigo(err).
func (e *LimiteExcedido) Unwrap() error { return ErrDemasiadosIntentos }

// RecetasFunc adapta una función a Recetas (main la usa para cablear
// recetas.Servicio, que se construye después que media).
type RecetasFunc func(ctx context.Context, viewer uuid.UUID, conSesion bool, recetaID uuid.UUID) (bool, error)

// PuedeVerReceta implementa Recetas.
func (f RecetasFunc) PuedeVerReceta(ctx context.Context, viewer uuid.UUID, conSesion bool, recetaID uuid.UUID) (bool, error) {
	return f(ctx, viewer, conSesion, recetaID)
}

// Servicio son los casos de uso de media. La autorización vive acá (CLAUDE.md regla 5).
type Servicio struct {
	repo        Repositorio
	almacen     Almacen
	recetas     Recetas
	presupuesto *Presupuesto
	limitador   limite.Limitador
	reloj       func() time.Time
}

// NuevoServicio crea el servicio. reloj es time.Now en main.
func NuevoServicio(repo Repositorio, almacen Almacen, recetas Recetas, presupuesto *Presupuesto,
	limitador limite.Limitador, reloj func() time.Time) *Servicio {
	return &Servicio{repo: repo, almacen: almacen, recetas: recetas, presupuesto: presupuesto, limitador: limitador, reloj: reloj}
}

func (s *Servicio) ahora() time.Time { return s.reloj().UTC().Truncate(time.Microsecond) }

// PermitirSubida verifica la sesión y el límite de subidas. El handler la llama
// antes de leer el cuerpo: un 401 o un 429 no cuestan recibir 10 MB.
func (s *Servicio) PermitirSubida(usuario uuid.UUID, autenticado bool) error {
	if !autenticado {
		return ErrNoAutenticado
	}
	if ok, espera := s.limitador.Permitir("media:"+usuario.String(), reglaSubidas); !ok {
		return &LimiteExcedido{Espera: espera}
	}
	return nil
}

// Subir procesa y guarda una foto del usuario, todavía sin receta. Reserva
// memoria del presupuesto según la cabecera (antes de decodificar).
func (s *Servicio) Subir(ctx context.Context, usuario uuid.UUID, datos []byte) (Media, error) {
	cab, err := Inspeccionar(datos)
	if err != nil {
		return Media{}, err
	}
	var v Versiones
	if err := s.presupuesto.Con(ctx, cab.Peso(), func() error {
		var err error
		v, err = Procesar(datos)
		return err
	}); err != nil {
		return Media{}, err
	}

	id, err := ids.Nuevo()
	if err != nil {
		return Media{}, err
	}
	m := Media{
		ID: id, UsuarioID: usuario, Ancho: v.Ancho, Alto: v.Alto,
		ClaveMiniatura: clave(id, Miniatura), ClavePantalla: clave(id, Pantalla),
		Bytes: len(v.Miniatura.JPEG) + len(v.Pantalla.JPEG), CreadoEn: s.ahora(),
	}
	for _, ver := range []Version{v.Miniatura, v.Pantalla} {
		if err := s.almacen.Guardar(ctx, m.Clave(ver.Tamano), ver.JPEG); err != nil {
			s.borrarArchivos(context.WithoutCancel(ctx), m)
			return Media{}, err
		}
	}
	if err := s.repo.Crear(ctx, m); err != nil {
		s.borrarArchivos(context.WithoutCancel(ctx), m)
		return Media{}, err
	}
	return m, nil
}

// clave arma la ubicación de una versión a partir del id: los dos últimos
// caracteres (al azar en un UUIDv7) reparten los archivos en 256 directorios.
// Nunca sale a la API (R9).
func clave(id uuid.UUID, t Tamano) string {
	s := id.String()
	return s[len(s)-2:] + "/" + s + "-" + string(t) + ".jpg"
}

func (s *Servicio) borrarArchivos(ctx context.Context, m Media) {
	_ = s.almacen.Borrar(ctx, m.ClaveMiniatura)
	_ = s.almacen.Borrar(ctx, m.ClavePantalla)
}

// Archivo es una versión lista para servir. Si NoCambio, el cliente ya la tiene
// (mismo ETag) y Datos va vacío.
type Archivo struct {
	Datos    []byte
	ETag     string
	NoCambio bool
}

// ETagDe es el ETag de una versión: el contenido de un id no cambia nunca.
func ETagDe(id uuid.UUID, t Tamano) string { return `"` + id.String() + "-" + string(t) + `"` }

// Abrir devuelve una versión si quien mira puede verla (R9): una foto sin receta
// solo la ve quien la subió; una con receta, quien puede ver la receta. Si no →
// ErrNoEncontrada, igual que si no existiera. La visibilidad se verifica antes
// de comparar el ETag: un 304 nunca confirma que algo existe.
func (s *Servicio) Abrir(ctx context.Context, viewer uuid.UUID, conSesion bool, id uuid.UUID, t Tamano, siNoCoincide string) (Archivo, error) {
	if !t.Valido() {
		return Archivo{}, ErrNoEncontrada
	}
	m, err := s.repo.PorID(ctx, id)
	if err != nil {
		return Archivo{}, err
	}
	visible := conSesion && m.UsuarioID == viewer && m.RecetaID == nil
	if m.RecetaID != nil {
		if visible, err = s.recetas.PuedeVerReceta(ctx, viewer, conSesion, *m.RecetaID); err != nil {
			return Archivo{}, fmt.Errorf("visibilidad de la receta: %w", err)
		}
	}
	if !visible {
		return Archivo{}, ErrNoEncontrada
	}
	etag := ETagDe(id, t)
	if siNoCoincide == etag {
		return Archivo{ETag: etag, NoCambio: true}, nil
	}
	r, _, err := s.almacen.Abrir(ctx, m.Clave(t))
	if err != nil {
		return Archivo{}, fmt.Errorf("leer %s de %s: %w", t, id, err)
	}
	defer func() { _ = r.Close() }()
	datos, err := io.ReadAll(io.LimitReader(r, versionMaxBytes))
	if err != nil {
		return Archivo{}, fmt.Errorf("leer %s de %s: %w", t, id, err)
	}
	return Archivo{Datos: datos, ETag: etag}, nil
}

// Asociar deja las fotos mediaIDs en la receta (lo usa recetas al guardar, en su
// transacción). Cada una tiene que ser del usuario y estar libre o ya en esta
// receta; las que no, vuelven en invalidos y no se toca nada más. Si todas valen,
// las fotos de la receta que no están en mediaIDs se sueltan (quedan huérfanas).
func (s *Servicio) Asociar(ctx context.Context, usuario, recetaID uuid.UUID, mediaIDs []uuid.UUID) ([]uuid.UUID, error) {
	ahora := s.ahora()
	asociadas, err := s.repo.Asociar(ctx, usuario, recetaID, mediaIDs, ahora)
	if err != nil {
		return nil, err
	}
	var invalidos []uuid.UUID
	for _, id := range mediaIDs {
		if !contiene(asociadas, id) {
			invalidos = append(invalidos, id)
		}
	}
	if len(invalidos) > 0 {
		return invalidos, nil
	}
	return nil, s.repo.Desasociar(ctx, recetaID, mediaIDs, ahora)
}

// TransferirA pasa a destino la media de las recetas (lo usa recetas al conservar las
// públicas de una cuenta borrada, R15), en la transacción del borrado.
func (s *Servicio) TransferirA(ctx context.Context, recetaIDs []uuid.UUID, destino uuid.UUID) error {
	return s.repo.Transferir(ctx, recetaIDs, destino)
}

// LiberarDe deja sin receta toda la media que le queda al usuario (borrado de cuenta,
// después de TransferirA): no se sirve más y la limpieza la borra a las 24 h. Una
// cuenta eliminada no se restaura, así que no hace falta conservar sus fotos (§14, Fase 7).
func (s *Servicio) LiberarDe(ctx context.Context, usuarioID uuid.UUID) error {
	return s.repo.LiberarDe(ctx, usuarioID, s.ahora())
}

func contiene(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// Duplicar crea para usuario una foto nueva por cada una de mediaIDs que sigue en
// recetaOrigen, con los mismos archivos (copia de una receta, Fase 8; la usa recetas en
// la transacción de la copia, con recetaOrigen bloqueada). Quedan sin receta hasta que
// el guardado de la copia las asocia. Devuelve id original → id nuevo de las creadas.
func (s *Servicio) Duplicar(ctx context.Context, usuario, recetaOrigen uuid.UUID, mediaIDs []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	nuevos := make([]uuid.UUID, len(mediaIDs))
	for i := range mediaIDs {
		id, err := ids.Nuevo()
		if err != nil {
			return nil, err
		}
		nuevos[i] = id
	}
	creadas, err := s.repo.Duplicar(ctx, usuario, recetaOrigen, mediaIDs, nuevos, s.ahora())
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]uuid.UUID, len(creadas))
	for i, id := range mediaIDs {
		if contiene(creadas, nuevos[i]) {
			out[id] = nuevos[i]
		}
	}
	return out, nil
}

// LimpiarHuerfanas borra las fotos que llevan más de HuerfanaDespues sin receta.
// Primero la fila (solo si sigue sin receta: si se asoció mientras tanto, queda)
// y después los archivos, salvo que otra fila los use (las copias comparten archivos,
// Fase 8): los borra la última. Si falla un archivo queda en disco sin fila: no se
// puede servir y no rompe nada. Devuelve cuántas filas borró.
func (s *Servicio) LimpiarHuerfanas(ctx context.Context) (int, error) {
	lista, err := s.repo.Huerfanas(ctx, s.ahora().Add(-HuerfanaDespues), HuerfanasPorPasada)
	if err != nil {
		return 0, err
	}
	borradas := 0
	var errs []error
	for _, m := range lista {
		ok, enUso, err := s.repo.Borrar(ctx, m.ID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !ok {
			continue
		}
		borradas++
		if enUso {
			continue // otra fila (copia u original) sigue usando los archivos
		}
		for _, c := range []string{m.ClaveMiniatura, m.ClavePantalla} {
			if err := s.almacen.Borrar(ctx, c); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return borradas, errors.Join(errs...)
}
