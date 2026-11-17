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
