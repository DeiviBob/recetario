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

// CantidadMostrada es el texto de una cantidad (o de un rango, si cantidadMax no
// es nil) para porcionesElegidas (algoritmo de ARQUITECTURA §5.1, casos en
// testdata/compartido/escalado.json). Sin cantidad → nil. Una cantidad sola es
// el rango [cantidad, cantidad]: los extremos iguales se muestran una vez.
func CantidadMostrada(cantidad, cantidadMax *float64, unidad *string, porcionesBase, porcionesElegidas int) (*string, error) {
	if err := validarPorciones(porcionesBase, porcionesElegidas); err != nil {
		return nil, err
	}
	if cantidad == nil {
		return nil, nil //nolint:nilnil // sin cantidad no hay texto
	}
	vMin, _ := Escalar(*cantidad, porcionesBase, porcionesElegidas)
	vMax := vMin
	if cantidadMax != nil {
		vMax, _ = Escalar(*cantidadMax, porcionesBase, porcionesElegidas)
	}
	sinEscalar := porcionesBase == porcionesElegidas

	var texto string
	switch TipoDeUnidad(unidad) {
	case UnidadMetrica:
		texto = mostrarMetrica(vMin, vMax, claveUnidad(*unidad), sinEscalar)
	case UnidadCocina, UnidadConteo:
		texto = mostrarFraccion(vMin, vMax, unidad)
	default:
		texto = unir(numeroOtra(vMin, sinEscalar), numeroOtra(vMax, sinEscalar), strings.TrimSpace(*unidad))
	}
	return &texto, nil
}

// separadorRango va entre los extremos de un rango ("60–70 ml"): guion corto, sin espacios.
const separadorRango = "–"

// unir arma "a–b unidad", o "a unidad" si los dos números quedaron iguales.
func unir(a, b, unidad string) string {
	numero := a
	if a != b {
		numero = a + separadorRango + b
	}
	if unidad == "" {
		return numero
	}
	return numero + " " + unidad
}

func mostrarMetrica(vMin, vMax float64, unidad string, sinEscalar bool) string {
	if sinEscalar {
		return unir(decimal(conMinimo(redondear(vMin, 2), 2)), decimal(conMinimo(redondear(vMax, 2), 2)), unidad)
	}
	chica, grande := "g", "kg"
	if unidad == "ml" || unidad == "l" {
		chica, grande = "ml", "l"
	}
	// Se trabaja en la unidad chica y se decide la conversión después.
	minChica, maxChica := vMin, vMax
	if unidad == grande {
		minChica, maxChica = vMin*1000, vMax*1000
	}
	maxNum, maxUnidad := redondearMetrica(maxChica, chica, grande)
	if maxUnidad == chica {
		minNum, _ := redondearMetrica(minChica, chica, grande)
		return unir(decimal(minNum), decimal(maxNum), chica)
	}
	// La unidad la decide el máximo. Si en esa unidad el mínimo redondea a 0 o al
	// mínimo de la precisión, cada extremo va en la suya ("4 g–4 kg", §13.40).
	enGrande := minChica / 1000
	precision := precisionGrande(enGrande)
	r := redondear(enGrande, precision)
	if r <= math.Pow(10, -float64(precision))+epsilonRedondeo {
		minNum, minUnidad := redondearMetrica(minChica, chica, grande)
		return decimal(minNum) + " " + minUnidad + separadorRango + decimal(maxNum) + " " + grande
	}
	return unir(decimal(r), decimal(maxNum), grande)
}

// redondearMetrica redondea un valor en la unidad chica (g, ml) y elige la unidad
// en que se muestra: < 1000 queda en la chica; si no (o si al redondear llega a
// 1000: 998 g → 1 kg), pasa a la grande.
func redondearMetrica(enChica float64, chica, grande string) (float64, string) {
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
			return conMinimo(r, precision), chica
		}
		enChica = r
	}
	enGrande := enChica / 1000
	return redondear(enGrande, precisionGrande(enGrande)), grande
}

// precisionGrande: en kg/l, < 10 → hasta 2 decimales; si no, hasta 1.
func precisionGrande(v float64) int {
	if v < 10 {
		return 2
	}
	return 1
}

func mostrarFraccion(vMin, vMax float64, unidad *string) string {
	a, _ := numeroFraccion(vMin)
	b, valor := numeroFraccion(vMax)

	clave := ""
	if unidad != nil {
		clave = claveUnidad(*unidad)
	}
	if clave == "unidad" {
		clave = "" // "3" y no "3 unidades"
	}
	nombre := clave
	// Plural según el máximo ya redondeado (ARQUITECTURA §14.4, Fase 2).
	if clave != "" && valor > 1 && unidades[clave].plural != "" {
		nombre = unidades[clave].plural
	}
	return unir(a, b, nombre)
}

// numeroFraccion redondea v a parte entera + fracción de cocina y devuelve el
// texto y el valor redondeado.
func numeroFraccion(v float64) (string, float64) {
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

	switch {
	case entero > 0 && frac.texto != "":
		return strconv.FormatFloat(entero, 'f', 0, 64) + " " + frac.texto, entero + frac.valor
	case entero > 0:
		return strconv.FormatFloat(entero, 'f', 0, 64), entero
	default:
		return frac.texto, frac.valor
	}
}

func numeroOtra(v float64, sinEscalar bool) string {
	switch {
	case sinEscalar:
		return decimal(conMinimo(redondear(v, 2), 2))
	case v < 10:
		return decimal(conMinimo(redondear(v, 1), 1))
	default:
		return decimal(redondear(v, 0))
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
