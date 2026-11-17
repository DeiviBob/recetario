package usuarios_test

import (
	"errors"
	"strings"
	"testing"

	"recetario/internal/usuarios"
)

func TestGenerarContrasena(t *testing.T) {
	permitidos := usuarios.AlfabetoMayusculas + usuarios.AlfabetoMinusculas + usuarios.AlfabetoDigitos + usuarios.AlfabetoSignos
	const prohibidos = "0Oo1lI'\"` \\"
	vistas := map[string]bool{}
	for range 1000 {
		c, err := usuarios.GenerarContrasena(nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != usuarios.LargoContrasenaGenerada {
			t.Fatalf("%q: largo %d", c, len(c))
		}
		for _, clase := range []string{usuarios.AlfabetoMayusculas, usuarios.AlfabetoMinusculas, usuarios.AlfabetoDigitos, usuarios.AlfabetoSignos} {
			if !strings.ContainsAny(c, clase) {
				t.Errorf("%q no tiene ningún carácter de %q", c, clase)
			}
		}
		for _, r := range c {
			if !strings.ContainsRune(permitidos, r) || strings.ContainsRune(prohibidos, r) {
				t.Errorf("%q tiene %q", c, r)
			}
		}
		if _, err := usuarios.NormalizarContrasena(c); err != nil {
			t.Errorf("%q: %v", c, err)
		}
		vistas[c] = true
	}
	if len(vistas) < 1000 {
		t.Errorf("hubo contraseñas repetidas: %d distintas de 1000", len(vistas))
	}
}

func TestAlfabetosSinAmbiguos(t *testing.T) {
	todos := usuarios.AlfabetoMayusculas + usuarios.AlfabetoMinusculas + usuarios.AlfabetoDigitos + usuarios.AlfabetoSignos
	if strings.ContainsAny(todos, "0Oo1lI'\"` \\!$&#~;|^*()<>?[]{}") {
		t.Errorf("un alfabeto tiene un carácter prohibido: %q", todos)
	}
}

// Las posiciones de cada clase no quedan fijas (el shuffle mezcla las cuatro obligatorias).
func TestGenerarContrasenaMezcla(t *testing.T) {
	primeraEsMayuscula := 0
	for range 1000 {
		c, err := usuarios.GenerarContrasena(nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsRune(usuarios.AlfabetoMayusculas, rune(c[0])) {
			primeraEsMayuscula++
		}
	}
	// Sin mezclar sería 1000; mezclado ronda el 40 %.
	if primeraEsMayuscula > 600 {
		t.Errorf("la primera es mayúscula %d de 1000 veces: no se mezcla", primeraEsMayuscula)
	}
}

type lectorRoto struct{}

func (lectorRoto) Read([]byte) (int, error) { return 0, errors.New("sin entropía") }

func TestGenerarContrasenaFallaSinEntropia(t *testing.T) {
	if _, err := usuarios.GenerarContrasena(lectorRoto{}); err == nil {
		t.Error("se esperaba error")
	}
}
