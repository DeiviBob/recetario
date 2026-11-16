package recetas

import (
	"math"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// TipoUnidad dice cómo se muestra una cantidad (ARQUITECTURA §5.1).
type TipoUnidad string

// Tipos de unidad. UnidadConteo incluye "sin unidad" (3 huevos): se muestra solo el número.
const (
	UnidadMetrica TipoUnidad = "metrica"
	UnidadCocina  TipoUnidad = "cocina"
	UnidadConteo  TipoUnidad = "conteo"
	UnidadOtra    TipoUnidad = "otra"
)

// PorcionesMax es el máximo de porciones (base o elegidas).
const PorcionesMax = 1000

// Unidades conocidas con su tipo y su plural ("" = no se pluraliza).
var unidades = map[string]struct {
	tipo   TipoUnidad
	plural string
}{
	"g": {UnidadMetrica, ""}, "kg": {UnidadMetrica, ""}, "ml": {UnidadMetrica, ""}, "l": {UnidadMetrica, ""},
	"taza": {UnidadCocina, "tazas"}, "cucharada": {UnidadCocina, "cucharadas"},
	"cucharadita": {UnidadCocina, "cucharaditas"}, "pizca": {UnidadCocina, "pizcas"},
	"unidad": {UnidadConteo, ""}, "diente": {UnidadConteo, "dientes"}, "hoja": {UnidadConteo, "hojas"},
	"rama": {UnidadConteo, "ramas"}, "rodaja": {UnidadConteo, "rodajas"}, "lata": {UnidadConteo, "latas"},
	"paquete": {UnidadConteo, "paquetes"}, "sobre": {UnidadConteo, "sobres"},
	"atado": {UnidadConteo, "atados"}, "puñado": {UnidadConteo, "puñados"},
}

// UnidadesConocidas en el orden en que se ofrecen en el editor.
var UnidadesConocidas = []string{
	"g", "kg", "ml", "l", "taza", "cucharada", "cucharadita", "pizca",
	"unidad", "diente", "hoja", "rama", "rodaja", "lata", "paquete", "sobre", "atado", "puñado",
}

// fraccionesCocina son las fracciones a las que se redondea en cocina y conteo, de menor a mayor.
var fraccionesCocina = []struct {
	valor float64
	texto string
}{
	{0, ""}, {1.0 / 8, "⅛"}, {1.0 / 4, "¼"}, {1.0 / 3, "⅓"}, {1.0 / 2, "½"},
	{2.0 / 3, "⅔"}, {3.0 / 4, "¾"}, {1, ""},
}

// epsilonRedondeo compensa errores de punto flotante en "mitad hacia arriba"
// (1.005 × 100 = 100.4999…). El front usa el mismo valor.
const epsilonRedondeo = 1e-9

func claveUnidad(u string) string {
	return strings.ToLower(strings.TrimSpace(norm.NFC.String(u)))
}

// TipoDeUnidad clasifica una unidad. nil o vacía cuenta como conteo sin texto.
func TipoDeUnidad(unidad *string) TipoUnidad {
	if unidad == nil || strings.TrimSpace(*unidad) == "" {
		return UnidadConteo
	}
	if u, ok := unidades[claveUnidad(*unidad)]; ok {
		return u.tipo
	}
	return UnidadOtra
}

// Escalar devuelve cantidad × porcionesElegidas / porcionesBase, sin redondear.
func Escalar(cantidad float64, porcionesBase, porcionesElegidas int) (float64, error) {
	if err := validarPorciones(porcionesBase, porcionesElegidas); err != nil {
		return 0, err
	}
	return cantidad * float64(porcionesElegidas) / float64(porcionesBase), nil
}

func validarPorciones(base, elegidas int) error {
	if base < 1 || elegidas < 1 || base > PorcionesMax || elegidas > PorcionesMax {
		return ErrPorcionesInvalidas
	}
	return nil
}

// CantidadMostrada es el texto de una cantidad para porcionesElegidas
// (algoritmo de ARQUITECTURA §5.1, casos en testdata/compartido/escalado.json).
// Sin cantidad → nil.
func CantidadMostrada(cantidad *float64, unidad *string, porcionesBase, porcionesElegidas int) (*string, error) {
	if err := validarPorciones(porcionesBase, porcionesElegidas); err != nil {
		return nil, err
	}
	if cantidad == nil {
		return nil, nil //nolint:nilnil // sin cantidad no hay texto
	}
	v, _ := Escalar(*cantidad, porcionesBase, porcionesElegidas)
	sinEscalar := porcionesBase == porcionesElegidas

	var texto string
	switch TipoDeUnidad(unidad) {
	case UnidadMetrica:
		texto = mostrarMetrica(v, claveUnidad(*unidad), sinEscalar)
	case UnidadCocina, UnidadConteo:
		texto = mostrarFraccion(v, unidad)
	default:
		texto = mostrarOtra(v, strings.TrimSpace(*unidad), sinEscalar)
	}
	return &texto, nil
}

func mostrarMetrica(v float64, unidad string, sinEscalar bool) string {
	if sinEscalar {
		return decimal(conMinimo(redondear(v, 2), 2)) + " " + unidad
	}
	chica, grande := "g", "kg"
	if unidad == "ml" || unidad == "l" {
		chica, grande = "ml", "l"
	}
	// Se trabaja en la unidad chica y se decide la conversión después.
	enChica := v
	if unidad == grande {
		enChica = v * 1000
	}
	if enChica < 1000 {
		var r float64
		precision := 0
		switch {
		case enChica < 10:
			precision = 1
			r = redondear(enChica, 1)
		case enChica < 100:
			r = redondear(enChica, 0)
		default:
			r = math.Floor(enChica/5+0.5+epsilonRedondeo) * 5
		}
		if r < 1000 {
			return decimal(conMinimo(r, precision)) + " " + chica
		}
		enChica = r // 998 g → 1000 → 1 kg
	}
	enGrande := enChica / 1000
	if enGrande < 10 {
		return decimal(redondear(enGrande, 2)) + " " + grande
	}
	return decimal(redondear(enGrande, 1)) + " " + grande
}

func mostrarFraccion(v float64, unidad *string) string {
	entero := math.Floor(v)
	resto := v - entero
	elegida := 0
	for i, f := range fraccionesCocina {
		// Con empate gana la mayor ("mitad hacia arriba").
		if math.Abs(resto-f.valor) <= math.Abs(resto-fraccionesCocina[elegida].valor)+epsilonRedondeo {
			elegida = i
		}
	}
	frac := fraccionesCocina[elegida]
	if frac.valor == 1 {
		entero++
		frac = fraccionesCocina[0]
	}
	if entero == 0 && frac.valor == 0 {
		frac = fraccionesCocina[1] // mínimo ⅛
	}

	var numero string
	switch {
	case entero > 0 && frac.texto != "":
		numero = strconv.FormatFloat(entero, 'f', 0, 64) + " " + frac.texto
	case entero > 0:
		numero = strconv.FormatFloat(entero, 'f', 0, 64)
	default:
		numero = frac.texto
	}

	clave := ""
	if unidad != nil {
		clave = claveUnidad(*unidad)
	}
	if clave == "" || clave == "unidad" {
		return numero // "3" y no "3 unidades"
	}
	nombre := clave
	if entero+frac.valor > 1 && unidades[clave].plural != "" {
		nombre = unidades[clave].plural
	}
	return numero + " " + nombre
}

func mostrarOtra(v float64, unidad string, sinEscalar bool) string {
	switch {
	case sinEscalar:
		return decimal(conMinimo(redondear(v, 2), 2)) + " " + unidad
	case v < 10:
		return decimal(conMinimo(redondear(v, 1), 1)) + " " + unidad
	default:
		return decimal(redondear(v, 0)) + " " + unidad
	}
}

// redondear con "mitad hacia arriba" a la cantidad de decimales dada.
func redondear(v float64, decimales int) float64 {
	p := math.Pow(10, float64(decimales))
	return math.Floor(v*p+0.5+epsilonRedondeo) / p
}

// conMinimo: si el redondeo dio 0, se muestra el mínimo de esa precisión (0,1 g).
func conMinimo(v float64, decimales int) float64 {
	if v > 0 {
		return v
	}
	return math.Pow(10, -float64(decimales))
}

// decimal formatea con coma decimal, sin ceros sobrantes ni separador de miles.
func decimal(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	return strings.Replace(s, ".", ",", 1)
}
