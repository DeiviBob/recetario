package usuarios

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// Nick es un nick ya normalizado: sin '@', en minúsculas, válido y no reservado.
type Nick string

// Mostrar devuelve el nick como se ve en la app (con '@').
func (n Nick) Mostrar() string { return "@" + string(n) }

// Usuario es lo que el resto del sistema sabe de una cuenta.
type Usuario struct {
	ID   uuid.UUID
	Nick Nick
}

// Reglas del nick y la contraseña (ARQUITECTURA §4).
const (
	NickLargoMin       = 3
	NickLargoMax       = 30
	ContrasenaLargoMin = 8
	ContrasenaLargoMax = 128
)

// NickAnonimo es como se muestra cualquier autor eliminado (ARQUITECTURA §9).
const NickAnonimo Nick = "anonimo"

// IDAnonimo es la fila fija del autor anónimo (migración 00001): las recetas públicas
// que se conservan al borrar una cuenta pasan a ser suyas (R15).
var IDAnonimo = uuid.MustParse("00000000-0000-7000-8000-000000000000")

// NicksReservados no se pueden registrar. "yo" queda aunque sea más corto que
// el mínimo, por si el mínimo cambia (protege la ruta /usuarios/yo).
var NicksReservados = map[Nick]bool{
	"anonimo":   true,
	"admin":     true,
	"soporte":   true,
	"api":       true,
	"yo":        true,
	NickSistema: true,
}

// NickSistema es la cuenta oficial (catálogo de plantillas, ARQUITECTURA §13.38). Está
// reservado para el registro, pero la cuenta existe: puede ingresar y tiene perfil. Solo la
// crea cmd/cuenta-sistema.
const NickSistema Nick = "recetario"

var patronNick = regexp.MustCompile(`^[a-z0-9_]+$`)

// errorDeDominio es un error con un código estable que viaja a la API tal cual.
type errorDeDominio struct{ codigo string }

func (e *errorDeDominio) Error() string { return e.codigo }

func nuevoError(codigo string) error { return &errorDeDominio{codigo: codigo} }

// Errores de dominio. El texto de cada uno es su código estable.
var (
	ErrNickCorto             = nuevoError("nick_corto")
	ErrNickLargo             = nuevoError("nick_largo")
	ErrNickInvalido          = nuevoError("nick_invalido")
	ErrNickReservado         = nuevoError("nick_reservado")
	ErrNickTomado            = nuevoError("nick_tomado")
	ErrContrasenaCorta       = nuevoError("contrasena_corta")
	ErrContrasenaLarga       = nuevoError("contrasena_larga")
	ErrCredencialesInvalidas = nuevoError("credenciales_invalidas")
	ErrNoAutenticado         = nuevoError("no_autenticado")
	ErrDemasiadosIntentos    = nuevoError("demasiados_intentos")
	ErrContrasenaIncorrecta  = nuevoError("contrasena_incorrecta")
	ErrCuentaSistema         = nuevoError("cuenta_sistema")
)

// Codigo devuelve el código estable de un error de dominio, o "" si no lo es.
func Codigo(err error) string {
	var e *errorDeDominio
	if errors.As(err, &e) {
		return e.codigo
	}
	return ""
}

// NormalizarNick aplica, en orden: recortar espacios, quitar un '@' inicial,
// pasar a minúsculas, largo (en caracteres), caracteres válidos y reservados.
// Es la regla del registro. Casos en testdata/compartido/nick.json.
func NormalizarNick(entrada string) (Nick, error) {
	nick, err := normalizarFormato(entrada)
	if err != nil {
		return "", err
	}
	if NicksReservados[nick] {
		return "", ErrNickReservado
	}
	return nick, nil
}

// NormalizarNickExistente es NormalizarNick para buscar una cuenta que ya existe
// (ingreso, perfil): acepta además NickSistema, reservado solo para el registro.
func NormalizarNickExistente(entrada string) (Nick, error) {
	nick, err := normalizarFormato(entrada)
	if err != nil {
		return "", err
	}
	if NicksReservados[nick] && nick != NickSistema {
		return "", ErrNickReservado
	}
	return nick, nil
}

func normalizarFormato(entrada string) (Nick, error) {
	s := strings.TrimSpace(entrada)
	s = strings.TrimPrefix(s, "@")
	s = strings.ToLower(s)
	switch n := utf8.RuneCountInString(s); {
	case n < NickLargoMin:
		return "", ErrNickCorto
	case n > NickLargoMax:
		return "", ErrNickLargo
	}
	if !patronNick.MatchString(s) {
		return "", ErrNickInvalido
	}
	return Nick(s), nil
}

// NormalizarContrasena pasa la contraseña a NFC (la misma "ñ" puede llegar
// precompuesta o descompuesta según el teclado) y valida el largo en
// caracteres. No hay reglas de composición. Devuelve la forma a hashear.
func NormalizarContrasena(entrada string) (string, error) {
	s := norm.NFC.String(entrada)
	switch n := utf8.RuneCountInString(s); {
	case n < ContrasenaLargoMin:
		return "", ErrContrasenaCorta
	case n > ContrasenaLargoMax:
		return "", ErrContrasenaLarga
	}
	return s, nil
}

// Vida de una sesión (ARQUITECTURA §4): 30 días desde el último uso, con un
// tope absoluto de 365 días desde que se creó. Es un número fijo de días (no
// "un año" de calendario) para que Go y el CHECK de Postgres coincidan siempre.
const (
	DuracionSesion = 30 * 24 * time.Hour
	TopeSesion     = 365 * 24 * time.Hour
	// SesionesPorLote es cuántas sesiones vencidas borra cada DELETE del barrido.
	SesionesPorLote        = 1000
	IntervaloRenovarSesion = 10 * time.Minute
)

// VencimientoSesion es cuándo vence una sesión creada en creada si se usa en ahora.
func VencimientoSesion(creada, ahora time.Time) time.Time {
	deslizante := ahora.Add(DuracionSesion)
	tope := creada.Add(TopeSesion)
	if deslizante.After(tope) {
		return tope
	}
	return deslizante
}

// DebeRenovarSesion limita las escrituras: ultimo_uso_en y expira_en se
// actualizan como mucho cada IntervaloRenovarSesion.
func DebeRenovarSesion(ultimoUso, ahora time.Time) bool {
	return ahora.Sub(ultimoUso) >= IntervaloRenovarSesion
}
