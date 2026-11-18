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
	// Rango: "60-70", "60 – 70", "60—70" o "60 a 70" (la "a" con espacios). Se parte
	// en el primer separador; cada lado tiene que ser una cantidad.
	patronRangoGuion = regexp.MustCompile(`^(.+?)\s*[-–—]\s*(.+)$`)
	patronRangoA     = regexp.MustCompile(`^(.+?)\s+a\s+(.+)$`)
)

// CantidadCargada es lo que se obtiene del campo cantidad: una cantidad sola
// (Max nil), un rango, o nada (las dos nil, "c/n").
type CantidadCargada struct {
	Cantidad *float64
	Max      *float64
}

// ValidarCantidad aplica R2 a un número ya parseado: > 0, ≤ CantidadMax y finito.
func ValidarCantidad(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > CantidadMax {
		return ErrCantidadInvalida
	}
	return nil
}

// ValidarRango aplica las reglas del máximo de un rango (ARQUITECTURA §5.1):
// sin máximo no hay nada que validar; con máximo tiene que haber cantidad y
// cumplirse cantidad < cantidadMax ≤ CantidadMax. Supone la cantidad ya validada.
func ValidarRango(cantidad, cantidadMax *float64) error {
	if cantidadMax == nil {
		return nil
	}
	if err := ValidarCantidad(*cantidadMax); err != nil {
		return err
	}
	if cantidad == nil || *cantidadMax <= *cantidad {
		return ErrRangoInvalido
	}
	return nil
}

// ParsearCantidad convierte lo que escribe el usuario en el campo cantidad
// (ARQUITECTURA §5.1, casos en testdata/compartido/cantidad.json). Vacío → sin
// cantidad. "60-70" → rango. Un texto que no es un número (o un rango de
// números) válido → ErrCantidadInvalida; un rango con el máximo ≤ el mínimo → ErrRangoInvalido.
func ParsearCantidad(entrada string) (CantidadCargada, error) {
	s := strings.TrimSpace(entrada)
	if s == "" {
		return CantidadCargada{}, nil
	}
	m := patronRangoGuion.FindStringSubmatch(s)
	if m == nil {
		m = patronRangoA.FindStringSubmatch(s)
	}
	if m == nil {
		v, err := cantidadDe(s)
		if err != nil {
			return CantidadCargada{}, err
		}
		return CantidadCargada{Cantidad: &v}, nil
	}
	minimo, err := cantidadDe(strings.TrimSpace(m[1]))
	if err != nil {
		return CantidadCargada{}, err
	}
	maximo, err := cantidadDe(strings.TrimSpace(m[2]))
	if err != nil {
		return CantidadCargada{}, err
	}
	if err := ValidarRango(&minimo, &maximo); err != nil {
		return CantidadCargada{}, err
	}
	return CantidadCargada{Cantidad: &minimo, Max: &maximo}, nil
}

func cantidadDe(s string) (float64, error) {
	v, ok := numeroDe(s)
	if !ok {
		return 0, ErrCantidadInvalida
	}
	if err := ValidarCantidad(v); err != nil {
		return 0, err
	}
	return v, nil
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
