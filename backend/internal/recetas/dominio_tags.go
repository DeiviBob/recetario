package recetas

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Límites de tags (spec §3, R10).
const (
	TagsMax       = 20
	TagLargoMax   = 30
	prefijoTag    = '#'
	separadorTag  = '-'
	reemplazoTag1 = '_'
)

// NormalizarTag aplica las reglas de ARQUITECTURA §5 a un tag: NFC, recortar,
// quitar los '#' del inicio, minúsculas, espacios y '_' → '-', quitar lo que
// no sea letra, dígito o '-', colapsar '-' y recortarlos en los extremos.
// Puede devolver "" (el tag se ignora). No valida el largo.
func NormalizarTag(entrada string) string {
	s := strings.TrimSpace(norm.NFC.String(entrada))
	s = strings.TrimLeft(s, string(prefijoTag))
	s = strings.ToLower(s)

	var b strings.Builder
	guionPendiente := false
	for _, r := range s {
		switch {
		case unicode.IsSpace(r) || r == reemplazoTag1 || r == separadorTag:
			guionPendiente = true
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if guionPendiente && b.Len() > 0 {
				b.WriteRune(separadorTag)
			}
			guionPendiente = false
			b.WriteRune(r)
		}
		// Cualquier otro carácter se descarta sin cortar la palabra ("¿tomate?" → "tomate").
	}
	return b.String()
}

// FormaBusquedaTag es la forma sin tildes y en minúsculas de un tag: la que se
// usa para no repetir (limón = limon) y para buscar.
func FormaBusquedaTag(tag string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	s, _, err := transform.String(t, tag)
	if err != nil {
		// Las transformaciones de x/text sobre un string en memoria no fallan;
		// por las dudas se devuelve el tag tal cual.
		return strings.ToLower(tag)
	}
	return strings.ToLower(s)
}

// NormalizarTags normaliza la lista de tags de una receta (R10): ignora los
// vacíos, no repite (por la forma sin tildes; queda el primero) y mantiene el
// orden. Error si un tag pasa de TagLargoMax caracteres o hay más de TagsMax.
func NormalizarTags(entrada []string) ([]string, error) {
	tags := make([]string, 0, len(entrada))
	vistos := make(map[string]bool, len(entrada))
	for _, crudo := range entrada {
		tag := NormalizarTag(crudo)
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > TagLargoMax {
			return nil, ErrTagMuyLargo
		}
		forma := FormaBusquedaTag(tag)
		if vistos[forma] {
			continue
		}
		vistos[forma] = true
		tags = append(tags, tag)
	}
	if len(tags) > TagsMax {
		return nil, ErrDemasiadosTags
	}
	return tags, nil
}
