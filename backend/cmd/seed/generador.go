package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Proporciones del seed (ARQUITECTURA §1: ~20 recetas por usuario).
const (
	probPublica     = 0.35
	probBorrada     = 0.02
	probReferencia  = 0.10
	probComplemento = 0.75
	antiguedadMax   = 3 * 365 * 24 * time.Hour
)

type receta struct {
	id                  uuid.UUID
	usuario             uuid.UUID
	visibilidad         string
	nombre              string
	porciones           int
	ingredientes, pasos []byte
	observaciones       []byte
	tags                []string
	ingredientesTexto   string
	creada, actualizada time.Time
	eliminada           *time.Time
}

type generador struct {
	rng                                *rand.Rand
	ahora                              time.Time
	bases                              []receta
	referencias                        [][2]uuid.UUID
	elegirPlato, elegirComp, elegirTag func() string
	elegirIng                          func() ingrediente
}

func nuevoGenerador(rng *rand.Rand, ahora time.Time) *generador {
	g := &generador{rng: rng, ahora: ahora}
	g.elegirPlato = textoPonderado(rng, platos)
	g.elegirComp = textoPonderado(rng, complementos)
	g.elegirTag = textoPonderado(rng, tags)
	pesos := make([]int, len(ingredientes))
	for i, ing := range ingredientes {
		pesos[i] = ing.peso
	}
	elegir := indicePonderado(rng, pesos)
	g.elegirIng = func() ingrediente { return ingredientes[elegir()] }
	return g
}

// indicePonderado elige un índice con probabilidad proporcional a su peso
// (búsqueda binaria en la suma acumulada).
func indicePonderado(rng *rand.Rand, pesos []int) func() int {
	acum := make([]int, len(pesos))
	total := 0
	for i, p := range pesos {
		total += p
		acum[i] = total
	}
	return func() int {
		x := rng.IntN(total)
		lo, hi := 0, len(acum)-1
		for lo < hi {
			m := (lo + hi) / 2
			if acum[m] > x {
				hi = m
			} else {
				lo = m + 1
			}
		}
		return lo
	}
}

func textoPonderado(rng *rand.Rand, opciones []conPeso) func() string {
	pesos := make([]int, len(opciones))
	for i, o := range opciones {
		pesos[i] = o.peso
	}
	elegir := indicePonderado(rng, pesos)
	return func() string { return opciones[elegir()].texto }
}

func (g *generador) id() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}

// usuarios genera n cuentas con nicks realistas y únicos (^[a-z0-9_]{3,30}$).
func (g *generador) usuarios(n int) []cuenta {
	vistos := map[string]bool{"anonimo": true, "admin": true, "soporte": true, "api": true}
	out := make([]cuenta, 0, n)
	for len(out) < n {
		nombre := nombresPersonas[g.rng.IntN(len(nombresPersonas))]
		apellido := apellidos[g.rng.IntN(len(apellidos))]
		var nick string
		switch g.rng.IntN(4) {
		case 0:
			nick = nombre + "_" + apellido
		case 1:
			nick = fmt.Sprintf("%s_%s_%d", nombre, apellido, g.rng.IntN(100))
		case 2:
			nick = fmt.Sprintf("%s%s%d", nombre, apellido, g.rng.IntN(1000))
		default:
			nick = fmt.Sprintf("%c%s_%d", nombre[0], apellido, g.rng.IntN(10000))
		}
		if len(nick) > 30 || vistos[nick] {
			continue
		}
		vistos[nick] = true
		out = append(out, cuenta{id: g.id(), nick: nick})
	}
	return out
}

// cantidadDeRecetas sigue una lognormal con media ~20 y cola larga (algunos con cientos).
// El techo de 600 queda muy por debajo del tope de la app (recetas.RecetasPorUsuarioMax = 5000).
func (g *generador) cantidadDeRecetas() int {
	n := int(math.Exp(2.6 + 0.9*g.rng.NormFloat64()))
	return min(n, 600)
}

// prepararBases crea las recetas base (públicas) que otras usan con [[id|texto]].
// Se arman todas antes de asignar g.bases: así ninguna base referencia a otra.
func (g *generador) prepararBases(dueno uuid.UUID) {
	bases := make([]receta, 0, len(recetasBase))
	for _, nombre := range recetasBase {
		r := g.receta(dueno)
		r.nombre = nombre
		r.visibilidad = "publica"
		r.eliminada = nil
		bases = append(bases, r)
	}
	g.bases = bases
}

type ingredienteJSON struct {
	ID       uuid.UUID `json:"id"`
	Orden    int       `json:"orden"`
	Nombre   string    `json:"nombre"`
	Cantidad *float64  `json:"cantidad"`
	Unidad   *string   `json:"unidad"`
	Nota     *string   `json:"nota"`
}

type pasoJSON struct {
	ID    uuid.UUID `json:"id"`
	Orden int       `json:"orden"`
	Texto string    `json:"texto"`
}

type observacionJSON struct {
	ID    uuid.UUID `json:"id"`
	Texto string    `json:"texto"`
}

func (g *generador) receta(usuario uuid.UUID) receta {
	r := receta{id: g.id(), usuario: usuario, visibilidad: "privada", porciones: []int{1, 2, 2, 4, 4, 4, 4, 6, 6, 8}[g.rng.IntN(10)]}
	if g.rng.Float64() < probPublica {
		r.visibilidad = "publica"
	}
	r.nombre = g.elegirPlato()
	if g.rng.Float64() < probComplemento {
		r.nombre += " " + g.elegirComp()
	}

	// Ingredientes: 3 a 10 distintos, más el que nombra el plato si corresponde.
	elegidos := map[string]bool{}
	var ings []ingrediente
	agregar := func(ing ingrediente) {
		if !elegidos[ing.nombre] {
			elegidos[ing.nombre] = true
			ings = append(ings, ing)
		}
	}
	for _, ing := range ingredientes {
		if strings.Contains(strings.ToLower(r.nombre), strings.ToLower(strings.Fields(ing.nombre)[0])) {
			agregar(ing)
			break
		}
	}
	for n := 3 + g.rng.IntN(8); len(ings) < n; {
		agregar(g.elegirIng())
	}
	ingsJSON := make([]ingredienteJSON, len(ings))
	nombres := make([]string, len(ings))
	for i, ing := range ings {
		ingsJSON[i] = ingredienteJSON{ID: g.id(), Orden: i, Nombre: ing.nombre}
		nombres[i] = ing.nombre
		if ing.unidad == "pizca" && g.rng.IntN(2) == 0 {
			nota := "a gusto"
			ingsJSON[i].Nota = &nota
			continue
		}
		c := cantidad(g.rng, ing)
		u := ing.unidad
		ingsJSON[i].Cantidad = &c
		ingsJSON[i].Unidad = &u
	}
	r.ingredientes = mustJSON(ingsJSON)
	r.ingredientesTexto = strings.Join(nombres, " ")

	// Pasos de plantilla con los ingredientes; a veces usa una receta base.
	var ps []pasoJSON
	for n := 3 + g.rng.IntN(5); len(ps) < n; {
		texto := pasos[g.rng.IntN(len(pasos))]
		if strings.Contains(texto, "%s") {
			texto = fmt.Sprintf(texto, strings.ToLower(nombres[g.rng.IntN(len(nombres))]))
		}
		ps = append(ps, pasoJSON{ID: g.id(), Orden: len(ps), Texto: texto})
	}
	if len(g.bases) > 0 && g.rng.Float64() < probReferencia {
		// Muy sesgado hacia la primera: la usan decenas de miles (ContarUsadaEn).
		b := g.bases[int(math.Pow(g.rng.Float64(), 3)*float64(len(g.bases)))]
		ps = append(ps, pasoJSON{ID: g.id(), Orden: len(ps),
			Texto: fmt.Sprintf("Preparar aparte la [[%s|%s]].", b.id, strings.ToLower(b.nombre))})
		g.referencias = append(g.referencias, [2]uuid.UUID{r.id, b.id})
	}
	r.pasos = mustJSON(ps)

	obs := []observacionJSON{}
	for range g.rng.IntN(3) {
		obs = append(obs, observacionJSON{ID: g.id(), Texto: observaciones[g.rng.IntN(len(observaciones))]})
	}
	r.observaciones = mustJSON(obs)

	vistosTags := map[string]bool{}
	for n := 1 + g.rng.IntN(5); len(r.tags) < n; {
		t := g.elegirTag()
		if !vistosTags[t] {
			vistosTags[t] = true
			r.tags = append(r.tags, t)
		}
	}

	r.creada = g.ahora.Add(-time.Duration(g.rng.Int64N(int64(antiguedadMax))))
	r.actualizada = r.creada.Add(time.Duration(g.rng.Int64N(int64(60 * 24 * time.Hour))))
	if r.actualizada.After(g.ahora) {
		r.actualizada = g.ahora
	}
	if g.rng.Float64() < probBorrada {
		e := r.actualizada
		r.eliminada = &e
	}
	return r
}

// cantidad dentro del rango del ingrediente, redondeada como la cargaría alguien.
func cantidad(rng *rand.Rand, ing ingrediente) float64 {
	v := ing.min + rng.Float64()*(ing.max-ing.min)
	switch ing.unidad {
	case "g", "ml":
		return math.Max(25, math.Round(v/25)*25)
	case "taza", "cucharada", "cucharadita":
		return math.Max(0.5, math.Round(v*2)/2)
	default:
		return math.Max(1, math.Round(v))
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // solo tipos propios: no puede fallar
	}
	return b
}
