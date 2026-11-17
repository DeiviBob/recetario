package usuarios

import (
	"errors"
	"strings"
	"testing"
	"time"

	"recetario/internal/plataforma/casos"
)

func TestNormalizarNick_CasosCompartidos(t *testing.T) {
	archivo := casos.Cargar[string, string](t, "nick.json")
	for _, c := range archivo.Casos {
		t.Run(c.Nombre, func(t *testing.T) {
			nick, err := NormalizarNick(c.Entrada)
			if c.TieneEsperado {
				if err != nil {
					t.Fatalf("NormalizarNick(%q) error = %v, se esperaba %q", c.Entrada, err, *c.Esperado)
				}
				if string(nick) != *c.Esperado {
					t.Fatalf("NormalizarNick(%q) = %q, se esperaba %q", c.Entrada, nick, *c.Esperado)
				}
				return
			}
			if err == nil {
				t.Fatalf("NormalizarNick(%q) = %q, se esperaba error %q", c.Entrada, nick, c.Error)
			}
			if got := Codigo(err); got != c.Error {
				t.Fatalf("NormalizarNick(%q) código = %q, se esperaba %q", c.Entrada, got, c.Error)
			}
		})
	}
}

func TestNick_Mostrar(t *testing.T) {
	if got := Nick("david_93").Mostrar(); got != "@david_93" {
		t.Fatalf("Mostrar() = %q", got)
	}
}

func TestNormalizarNick_LargoEnCaracteres(t *testing.T) {
	// 30 caracteres pero con una tilde: es inválido por el carácter, no largo por bytes.
	entrada := strings.Repeat("a", 29) + "é"
	_, err := NormalizarNick(entrada)
	if !errors.Is(err, ErrNickInvalido) {
		t.Fatalf("error = %v, se esperaba ErrNickInvalido", err)
	}
}

// Ingreso y perfil: la cuenta de sistema se encuentra, el resto de los reservados no.
func TestNormalizarNickExistente(t *testing.T) {
	for _, entrada := range []string{"recetario", "@Recetario", " RECETARIO "} {
		if n, err := NormalizarNickExistente(entrada); err != nil || n != NickSistema {
			t.Errorf("%q = %q, %v", entrada, n, err)
		}
	}
	for _, entrada := range []string{"anonimo", "@admin", "soporte", "api"} {
		if _, err := NormalizarNickExistente(entrada); !errors.Is(err, ErrNickReservado) {
			t.Errorf("%q: err = %v, se esperaba ErrNickReservado", entrada, err)
		}
	}
	if n, err := NormalizarNickExistente("@David_93"); err != nil || n != "david_93" {
		t.Errorf("david_93 = %q, %v", n, err)
	}
	if _, err := NormalizarNickExistente("juan.perez"); !errors.Is(err, ErrNickInvalido) {
		t.Errorf("juan.perez: err = %v", err)
	}
}

func TestNormalizarNick_Vacio(t *testing.T) {
	for _, entrada := range []string{"", "   ", "@"} {
		if _, err := NormalizarNick(entrada); !errors.Is(err, ErrNickCorto) {
			t.Errorf("NormalizarNick(%q) error = %v, se esperaba ErrNickCorto", entrada, err)
		}
	}
}

func TestNormalizarContrasena(t *testing.T) {
	casosContrasena := []struct {
		nombre  string
		entrada string
		err     error
	}{
		{"vacía", "", ErrContrasenaCorta},
		{"7 caracteres", "1234567", ErrContrasenaCorta},
		{"8 caracteres", "12345678", nil},
		{"sin reglas de composición", "aaaaaaaa", nil},
		{"espacios cuentan", "        ", nil},
		{"128 caracteres", strings.Repeat("x", 128), nil},
		{"129 caracteres", strings.Repeat("x", 129), ErrContrasenaLarga},
		{"cuenta caracteres, no bytes", strings.Repeat("ñ", 128), nil},
		{"7 caracteres multibyte", strings.Repeat("ñ", 7), ErrContrasenaCorta},
	}
	for _, c := range casosContrasena {
		t.Run(c.nombre, func(t *testing.T) {
			_, err := NormalizarContrasena(c.entrada)
			if !errors.Is(err, c.err) {
				t.Fatalf("error = %v, se esperaba %v", err, c.err)
			}
		})
	}
}

func TestNormalizarContrasena_NFC(t *testing.T) {
	// "ñ" precompuesta (U+00F1) y descompuesta (n + U+0303) son la misma contraseña.
	compuesta := "contraseñaa"
	descompuesta := "contraseñaa"
	a, err := NormalizarContrasena(compuesta)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NormalizarContrasena(descompuesta)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("NFC: %q != %q", a, b)
	}
}

func TestCodigo(t *testing.T) {
	if got := Codigo(errors.New("otra cosa")); got != "" {
		t.Fatalf("Codigo de error ajeno = %q, se esperaba vacío", got)
	}
	if got := Codigo(ErrNickTomado); got != "nick_tomado" {
		t.Fatalf("Codigo(ErrNickTomado) = %q", got)
	}
}

func TestVencimientoSesion(t *testing.T) {
	creada := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	tope := creada.Add(TopeSesion)

	if got := VencimientoSesion(creada, creada); !got.Equal(creada.Add(30 * 24 * time.Hour)) {
		t.Errorf("recién creada vence a los 30 días: %v", got)
	}
	ahora := creada.AddDate(0, 6, 0)
	if got := VencimientoSesion(creada, ahora); !got.Equal(ahora.Add(DuracionSesion)) {
		t.Errorf("se desliza con el uso: %v", got)
	}
	ahora = tope.Add(-10 * 24 * time.Hour)
	if got := VencimientoSesion(creada, ahora); !got.Equal(tope) {
		t.Errorf("cerca del año no pasa del tope: %v, se esperaba %v", got, tope)
	}
	if got := VencimientoSesion(creada, tope.Add(time.Hour)); !got.Equal(tope) {
		t.Errorf("pasado el año queda en el tope: %v", got)
	}
}

func TestDebeRenovarSesion(t *testing.T) {
	uso := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	if DebeRenovarSesion(uso, uso.Add(9*time.Minute+59*time.Second)) {
		t.Error("antes de 10 minutos no se escribe")
	}
	if !DebeRenovarSesion(uso, uso.Add(10*time.Minute)) {
		t.Error("a los 10 minutos se renueva")
	}
}
