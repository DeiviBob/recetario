package recetas

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// CantidadMax es el máximo de una cantidad (ARQUITECTURA §5.1).
const CantidadMax = 1_000_000

// fraccionesUnicode son las fracciones que se aceptan al cargar y se usan al mostrar.
var fraccionesUnicode = map[string]float64{
	"½": 1.0 / 2, "⅓": 1.0 / 3, "⅔": 2.0 / 3, "¼": 1.0 / 4, "¾": 3.0 / 4, "⅛": 1.0 / 8,
}

var (
	// "2.500,5": punto de miles (grupos de 3) y coma decimal opcional.
	patronMiles = regexp.MustCompile(`^(\d+)((?:\.\d{3})+)(?:,(\d+))?$`)
	// "1,5", "1.5", "2".
	patronDecimal = regexp.MustCompile(`^(\d+)(?:[.,](\d+))?$`)
	// "1/2", "1 1/2".
	patronFraccion = regexp.MustCompile(`^(?:(\d+)\s+)?(\d+)/(\d+)$`)
	// "½", "1½", "1 ½".
	patronUnicode = regexp.MustCompile(`^(?:(\d+)\s*)?([½⅓⅔¼¾⅛])$`)
)

// ValidarCantidad aplica R2 a un número ya parseado: > 0, ≤ CantidadMax y finito.
func ValidarCantidad(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > CantidadMax {
		return ErrCantidadInvalida
	}
	return nil
}

// ParsearCantidad convierte lo que escribe el usuario en el campo cantidad
// (ARQUITECTURA §5.1, casos en testdata/compartido/cantidad.json). Vacío → nil
// (sin cantidad). Cualquier texto que no sea un número válido → ErrCantidadInvalida.
func ParsearCantidad(entrada string) (*float64, error) {
	s := strings.TrimSpace(entrada)
	if s == "" {
		return nil, nil //nolint:nilnil // nil sin error = "sin cantidad" (c/n, a gusto)
	}
	v, ok := numeroDe(s)
	if !ok {
		return nil, ErrCantidadInvalida
	}
	if err := ValidarCantidad(v); err != nil {
		return nil, err
	}
	return &v, nil
}

func numeroDe(s string) (float64, bool) {
	if m := patronMiles.FindStringSubmatch(s); m != nil && strings.TrimLeft(m[1], "0") != "" {
		texto := m[1] + strings.ReplaceAll(m[2], ".", "")
		if m[3] != "" {
			texto += "." + m[3]
		}
		return flotante(texto)
	}
	if m := patronDecimal.FindStringSubmatch(s); m != nil {
		texto := m[1]
		if m[2] != "" {
			texto += "." + m[2]
		}
		return flotante(texto)
	}
	if m := patronFraccion.FindStringSubmatch(s); m != nil {
		num, ok1 := flotante(m[2])
		den, ok2 := flotante(m[3])
		if !ok1 || !ok2 || den == 0 {
			return 0, false
		}
		entero := 0.0
		if m[1] != "" {
			entero, _ = flotante(m[1])
		}
		return entero + num/den, true
	}
	if m := patronUnicode.FindStringSubmatch(s); m != nil {
		entero := 0.0
		if m[1] != "" {
			entero, _ = flotante(m[1])
		}
		return entero + fraccionesUnicode[m[2]], true
	}
	return 0, false
}

func flotante(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}
