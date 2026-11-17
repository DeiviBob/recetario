package recetas

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Referencias a otras recetas (spec §2, ARQUITECTURA §5): `[[<uuid>|<texto>]]`
// dentro de pasos, notas de ingredientes y observaciones. Casos en
// testdata/compartido/referencias.json (el front tiene la misma regla en
// shared/reglas/referencias.ts).

// Límites de referencias.
const (
	// RefTextoMax es el largo máximo (en caracteres, ya recortado) del texto visible.
	RefTextoMax = 100
	// ReferenciasMax es el máximo de recetas distintas que una receta puede usar
	// (el spec no fija uno; acota el recorrido de ciclos, ARQUITECTURA §14).
	ReferenciasMax = 50
)

// Errores de referencias (→ 422 en el campo del texto).
var (
	ErrReferenciaInvalida    = nuevoError("referencia_invalida")
	ErrReferenciaPropia      = nuevoError("referencia_propia")
	ErrDemasiadasReferencias = nuevoError("demasiadas_referencias")
)

// patronRef: el texto no puede tener `|`, `[` ni `]`; el largo y el recorte se validan aparte.
var patronRef = regexp.MustCompile(
	`\[\[([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})\|([^\[\]|]*)\]\]`)

// Segmento es un pedazo de texto: común (Ref = uuid.Nil) o una referencia con su texto visible.
type Segmento struct {
	Ref   uuid.UUID
	Texto string
}

// ParsearReferencias separa el texto en segmentos y devuelve los ids referenciados
// sin repetir, en orden de aparición. Lo que no cumple el patrón queda como texto común.
func ParsearReferencias(texto string) ([]Segmento, []uuid.UUID) {
	var segs []Segmento
	ids := []uuid.UUID{}
	comun := func(s string) {
		if s == "" {
			return
		}
		if n := len(segs); n > 0 && segs[n-1].Ref == uuid.Nil {
			segs[n-1].Texto += s
			return
		}
		segs = append(segs, Segmento{Texto: s})
	}
	desde := 0
	for _, m := range patronRef.FindAllStringSubmatchIndex(texto, -1) {
		visible := strings.TrimSpace(texto[m[4]:m[5]])
		if visible == "" || utf8.RuneCountInString(visible) > RefTextoMax {
			continue // queda como texto común (se agrega con lo que sigue)
		}
		id, err := uuid.Parse(texto[m[2]:m[3]])
		if err != nil || id == uuid.Nil {
			continue // el uuid nulo nunca es una receta: texto común
		}
		comun(texto[desde:m[0]])
		segs = append(segs, Segmento{Ref: id, Texto: visible})
		if !contiene(ids, id) {
			ids = append(ids, id)
		}
		desde = m[1]
	}
	comun(texto[desde:])
	if segs == nil {
		segs = []Segmento{{Texto: texto}}
	}
	return segs, ids
}

func contiene(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// RefEnCampo es la primera aparición de una receta referenciada y el campo donde está.
type RefEnCampo struct {
	ID    uuid.UUID
	Campo string
}

// ReferenciasDe junta las referencias del contenido sin repetir, en orden:
// notas de ingredientes, pasos, observaciones (spec §2: el derivado `referencias`).
func ReferenciasDe(c Contenido) []RefEnCampo {
	var out []RefEnCampo
	vistos := map[uuid.UUID]bool{}
	agregar := func(campo, texto string) {
		_, ids := ParsearReferencias(texto)
		for _, id := range ids {
			if !vistos[id] {
				vistos[id] = true
				out = append(out, RefEnCampo{ID: id, Campo: campo})
			}
		}
	}
	for i, ing := range c.Ingredientes {
		if ing.Nota != nil {
			agregar(fmt.Sprintf("ingredientes[%d].nota", i), *ing.Nota)
		}
	}
	for i, p := range c.Pasos {
		agregar(fmt.Sprintf("pasos[%d].texto", i), p.Texto)
	}
	for i, o := range c.Observaciones {
		agregar(fmt.Sprintf("observaciones[%d].texto", i), o.Texto)
	}
	return out
}

// IDsDe devuelve solo los ids, en el mismo orden.
func IDsDe(refs []RefEnCampo) []uuid.UUID {
	ids := make([]uuid.UUID, len(refs))
	for i, r := range refs {
		ids[i] = r.ID
	}
	return ids
}

// ValidarReferencias aplica las reglas que no necesitan la base: R5 (no se
// referencia a sí misma; propia = uuid.Nil al crear) y el tope de ReferenciasMax.
// La visibilidad de cada id (R4) la verifica el servicio.
func ValidarReferencias(refs []RefEnCampo, propia uuid.UUID) error {
	var v ErrorValidacion
	if len(refs) > ReferenciasMax {
		v.agregar("referencias", ErrDemasiadasReferencias)
	}
	for _, r := range refs {
		if propia != uuid.Nil && r.ID == propia {
			v.agregarRef(r.Campo, ErrReferenciaPropia, r.ID)
		}
	}
	if len(v.Campos) > 0 {
		return &v
	}
	return nil
}

// ResumenRef es una receta referenciada o que referencia: id y nombre.
type ResumenRef struct {
	ID     uuid.UUID
	Nombre string
}

// ReferenciaResuelta es cómo ve quien mira una receta referenciada (R8): si no la
// puede ver, solo Disponible = false, sin nombre.
type ReferenciaResuelta struct {
	Disponible bool
	Nombre     string
}

// AvisoCicloReferencias es el código del aviso de R6.
const AvisoCicloReferencias = "ciclo_referencias"

// Aviso acompaña un guardado exitoso (no se guarda). Recetas es el camino del
// ciclo con las que el autor puede ver; Ocultas cuenta las demás.
type Aviso struct {
	Codigo  string
	Recetas []ResumenRef
	Ocultas int
}

// AvisoDeCiclo arma el aviso R6 a partir del camino (empieza y termina en la
// receta guardada) y de las recetas del camino que el autor puede ver.
func AvisoDeCiclo(ruta []uuid.UUID, visibles map[uuid.UUID]string) Aviso {
	a := Aviso{Codigo: AvisoCicloReferencias, Recetas: []ResumenRef{}}
	for _, id := range ruta {
		if nombre, ok := visibles[id]; ok {
			a.Recetas = append(a.Recetas, ResumenRef{ID: id, Nombre: nombre})
		} else {
			a.Ocultas++
		}
	}
	return a
}

// ErrRecetaEnUso indica que otras recetas la usan y falta la confirmación (R7 → 409).
var ErrRecetaEnUso = nuevoError("receta_en_uso")

// UsadaEnMax es cuántas recetas que la usan se listan en el 409 receta_en_uso.
const UsadaEnMax = 20

// UsadaEnTope es hasta cuánto se cuentan las visibles y las ocultas del 409: con
// 90k referencias, contarlas todas tardaba 120 ms (Fase 5). Lo que importa es que
// se usa mucho, no el número exacto: más allá, MasDe.
const UsadaEnTope = 1000

// RecetaEnUso es ErrRecetaEnUso con las recetas que la usan: hasta UsadaEnMax de
// las que el dueño puede ver, el total de visibles y cuántas no ve.
type RecetaEnUso struct {
	UsadaEn  []ResumenRef
	Visibles int
	Ocultas  int
	// MasDe: Visibles u Ocultas llegó a UsadaEnTope y en realidad son más.
	MasDe bool
}

func (e *RecetaEnUso) Error() string { return ErrRecetaEnUso.Error() }

// Unwrap permite errors.Is(err, ErrRecetaEnUso) y Codigo(err).
func (e *RecetaEnUso) Unwrap() error { return ErrRecetaEnUso }

// QuitarReferencias devuelve una copia de c en la que cada referencia a un id de
// quitar se reemplaza por su texto visible (recortado, como lo muestra el front).
// Lo usa la copia de una receta: quien copia no puede referenciar recetas que no ve,
// y el texto ya lo veía como "bechamel (receta no disponible)" (ARQUITECTURA §13.33).
// Lo demás (referencias que quedan y texto común) queda exactamente igual.
func QuitarReferencias(c Contenido, quitar map[uuid.UUID]bool) Contenido {
	out := c
	out.Ingredientes = slices.Clone(c.Ingredientes)
	for i, ing := range out.Ingredientes {
		if ing.Nota != nil {
			nota := quitarEnTexto(*ing.Nota, quitar)
			out.Ingredientes[i].Nota = &nota
		}
	}
	out.Pasos = slices.Clone(c.Pasos)
	for i := range out.Pasos {
		out.Pasos[i].Texto = quitarEnTexto(out.Pasos[i].Texto, quitar)
	}
	out.Observaciones = slices.Clone(c.Observaciones)
	for i := range out.Observaciones {
		out.Observaciones[i].Texto = quitarEnTexto(out.Observaciones[i].Texto, quitar)
	}
	return out
}

// quitarEnTexto cambia cada referencia a un id de quitar por su texto visible.
func quitarEnTexto(texto string, quitar map[uuid.UUID]bool) string {
	if len(quitar) == 0 {
		return texto
	}
	return reemplazarRefs(texto, func(id uuid.UUID, visible, _ string) (string, bool) {
		return visible, quitar[id]
	})
}

// reemplazarRefs aplica las mismas condiciones que ParsearReferencias: solo cambia lo
// que el parser reconoce como referencia. f recibe el id, el texto visible recortado y
// el texto tal cual, y devuelve el reemplazo de toda la referencia (o false para dejarla).
func reemplazarRefs(texto string, f func(id uuid.UUID, visible, crudo string) (string, bool)) string {
	var b strings.Builder
	desde := 0
	for _, m := range patronRef.FindAllStringSubmatchIndex(texto, -1) {
		crudo := texto[m[4]:m[5]]
		visible := strings.TrimSpace(crudo)
		if visible == "" || utf8.RuneCountInString(visible) > RefTextoMax {
			continue
		}
		id, err := uuid.Parse(texto[m[2]:m[3]])
		if err != nil || id == uuid.Nil {
			continue
		}
		nuevo, ok := f(id, visible, crudo)
		if !ok {
			continue
		}
		b.WriteString(texto[desde:m[0]])
		b.WriteString(nuevo)
		desde = m[1]
	}
	b.WriteString(texto[desde:])
	return b.String()
}

// IDOculta es el id que reemplaza a la n-ésima (desde 1) referencia oculta en una
// respuesta: 00000000-0000-0000-0000-00000000000n. No es un UUIDv7 (versión 0), nunca
// es una receta y no dice nada de la oculta (§13.37).
func IDOculta(n int) uuid.UUID {
	var id uuid.UUID
	for i := 15; i >= 10 && n > 0; i-- {
		id[i] = byte(n)
		n >>= 8
	}
	return id
}

// OcultarReferencias devuelve una copia de c en la que cada referencia a un id de
// ocultas pasa a apuntar a IDOculta(n), numeradas en el orden de refs (que es el de
// aparición), con el texto del autor intacto. Devuelve también refs con los mismos
// reemplazos y el mapa id real → id oculto. Lo usa la lectura para quien no es el autor:
// el front sigue mostrando "bechamel (receta no disponible)" y la respuesta no lleva el
// id de una receta que quien mira no ve (R8, §13.37).
func OcultarReferencias(c Contenido, refs []uuid.UUID, ocultas map[uuid.UUID]bool) (Contenido, []uuid.UUID, map[uuid.UUID]uuid.UUID) {
	mapa := map[uuid.UUID]uuid.UUID{}
	nuevas := make([]uuid.UUID, len(refs))
	for i, id := range refs {
		nuevas[i] = id
		if ocultas[id] {
			if _, ya := mapa[id]; !ya {
				mapa[id] = IDOculta(len(mapa) + 1)
			}
			nuevas[i] = mapa[id]
		}
	}
	if len(mapa) == 0 {
		return c, nuevas, mapa
	}
	cambiar := func(texto string) string {
		return reemplazarRefs(texto, func(id uuid.UUID, _, crudo string) (string, bool) {
			o, ok := mapa[id]
			return "[[" + o.String() + "|" + crudo + "]]", ok
		})
	}
	out := c
	out.Ingredientes = slices.Clone(c.Ingredientes)
	for i, ing := range out.Ingredientes {
		if ing.Nota != nil {
			nota := cambiar(*ing.Nota)
			out.Ingredientes[i].Nota = &nota
		}
	}
	out.Pasos = slices.Clone(c.Pasos)
	for i := range out.Pasos {
		out.Pasos[i].Texto = cambiar(out.Pasos[i].Texto)
	}
	out.Observaciones = slices.Clone(c.Observaciones)
	for i := range out.Observaciones {
		out.Observaciones[i].Texto = cambiar(out.Observaciones[i].Texto)
	}
	return out, nuevas, mapa
}
