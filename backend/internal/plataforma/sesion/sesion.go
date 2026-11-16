// Package sesion tiene lo transversal de la sesión: el token opaco y su hash,
// la cookie, el UsuarioID en el contexto y el middleware que lo carga
// (ARQUITECTURA §4). No sabe de usuarios: la validación la hace quien
// implemente Validador (el servicio de usuarios).
package sesion

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	phttp "recetario/internal/plataforma/http"
)

// NombreCookie es el nombre de la cookie de sesión.
const NombreCookie = "sesion"

// RutaCookie limita la cookie a la API: el navegador no la manda al pedir la SPA.
const RutaCookie = "/api"

const bytesToken = 32

var codificacion = base64.RawURLEncoding

// largoToken es el largo del token codificado (43 caracteres).
var largoToken = codificacion.EncodedLen(bytesToken)

// ErrSesionInvalida indica que el token no corresponde a una sesión vigente.
var ErrSesionInvalida = errors.New("sesión inválida o vencida")

// NuevoToken genera un token aleatorio (va a la cookie) y su hash (va a la base).
func NuevoToken() (token string, hash []byte, err error) {
	b := make([]byte, bytesToken)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = codificacion.EncodeToString(b)
	return token, Hash(token), nil
}

// Hash es el SHA-256 del token tal como viaja en la cookie.
func Hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// tokenBienFormado evita ir a la base con basura.
func tokenBienFormado(token string) bool {
	if len(token) != largoToken {
		return false
	}
	_, err := codificacion.DecodeString(token)
	return err == nil
}

// Cookies arma las cookies de sesión. Secure va en todos lados salvo en dev
// (http://localhost).
type Cookies struct {
	Secure bool
}

// Crear devuelve la cookie con el token, que vence en expira.
func (c Cookies) Crear(token string, expira, ahora time.Time) *http.Cookie {
	maxAge := int(expira.Sub(ahora).Round(time.Second).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	return &http.Cookie{ //nolint:gosec // Secure es false solo en dev (http://localhost); en prod lo fuerza config
		Name:     NombreCookie,
		Value:    token,
		Path:     RutaCookie,
		MaxAge:   maxAge,
		Expires:  expira.UTC(),
		HttpOnly: true,
		Secure:   c.Secure,
		SameSite: http.SameSiteLaxMode,
	}
}

// Borrar devuelve la cookie que borra la sesión del navegador.
func (c Cookies) Borrar() *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure es false solo en dev (http://localhost); en prod lo fuerza config
		Name:     NombreCookie,
		Value:    "",
		Path:     RutaCookie,
		MaxAge:   -1, // se serializa como Max-Age=0
		HttpOnly: true,
		Secure:   c.Secure,
		SameSite: http.SameSiteLaxMode,
	}
}

// Resultado de validar una sesión.
type Resultado struct {
	UsuarioID uuid.UUID
	// Renovada indica que se extendió el vencimiento y hay que reenviar la cookie.
	Renovada bool
	ExpiraEn time.Time
}

// Validador valida el hash de un token. Devuelve ErrSesionInvalida si no hay
// sesión vigente.
type Validador interface {
	ValidarSesion(ctx context.Context, tokenHash []byte) (Resultado, error)
}

type claveUsuario struct{}
type claveToken struct{}

// ConUsuario pone el usuario autenticado en el contexto.
func ConUsuario(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, claveUsuario{}, id)
}

// UsuarioDe devuelve el usuario autenticado, si hay sesión vigente.
func UsuarioDe(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(claveUsuario{}).(uuid.UUID)
	return id, ok
}

// ConTokenHash pone en el contexto el hash del token que trajo la solicitud.
func ConTokenHash(ctx context.Context, h []byte) context.Context {
	return context.WithValue(ctx, claveToken{}, h)
}

// TokenHashDe devuelve el hash del token que trajo la solicitud aunque la
// sesión no sea vigente (para cerrarla al salir o al volver a ingresar).
func TokenHashDe(ctx context.Context) ([]byte, bool) {
	h, ok := ctx.Value(claveToken{}).([]byte)
	return h, ok
}

// Cargar lee la cookie, valida la sesión y deja el UsuarioID en el contexto.
// Sin cookie o con sesión inválida la solicitud sigue como anónima: cada
// handler decide si exige sesión. Si la sesión se renovó, reenvía la cookie.
func Cargar(v Validador, cookies Cookies, ahora func() time.Time, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(NombreCookie)
			if err != nil || !tokenBienFormado(c.Value) {
				next.ServeHTTP(w, r)
				return
			}
			hash := Hash(c.Value)
			ctx := ConTokenHash(r.Context(), hash)
			res, err := v.ValidarSesion(ctx, hash)
			switch {
			case errors.Is(err, ErrSesionInvalida):
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			case err != nil:
				phttp.EscribirError(logger, w, r, err)
				return
			}
			if res.Renovada {
				http.SetCookie(w, cookies.Crear(c.Value, res.ExpiraEn, ahora()))
			}
			next.ServeHTTP(w, r.WithContext(ConUsuario(ctx, res.UsuarioID)))
		})
	}
}
