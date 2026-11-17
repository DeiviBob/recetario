// Tags de una receta (spec §3, ARQUITECTURA §5). Misma lógica que
// backend/internal/recetas/dominio_tags.go; ambas pasan testdata/compartido/tags.json.
import { ESPACIO_GO, largoEnCaracteres, recortarComoGo } from "./texto";

export const TAGS_MAX = 20;
export const TAG_LARGO_MAX = 30;

export type ErrorTags = "tag_muy_largo" | "demasiados_tags";
export type ResultadoTags = { ok: true; tags: string[] } | { ok: false; error: ErrorTags };

// Separadores: los espacios de `unicode.IsSpace` de Go (no `\s`: difiere en U+FEFF y U+0085), `_` y `-`.
const ES_SEPARADOR = new RegExp(`^(?:${ESPACIO_GO}|[_-])$`, "u");
const ES_LETRA_O_DIGITO = /^[\p{L}\p{Nd}]$/u;

/**
 * Normaliza un tag: NFC, recortar, quitar los `#` del inicio, minúsculas,
 * espacios y `_` → `-`, quitar lo que no sea letra, dígito o `-`, colapsar y
 * recortar guiones. Puede devolver "" (el tag se ignora). No valida el largo.
 */
export function normalizarTag(entrada: string): string {
  const s = recortarComoGo(entrada.normalize("NFC")).replace(/^#+/u, "").toLowerCase();
  let salida = "";
  let guionPendiente = false;
  for (const c of s) {
    if (ES_SEPARADOR.test(c)) {
      guionPendiente = true;
    } else if (ES_LETRA_O_DIGITO.test(c)) {
      if (guionPendiente && salida !== "") salida += "-";
      guionPendiente = false;
      salida += c;
    }
    // Cualquier otro carácter se descarta sin cortar la palabra.
  }
  return salida;
}

/** Forma sin tildes y en minúsculas: para no repetir (limón = limon) y para buscar. */
export function formaBusquedaTag(tag: string): string {
  return tag.normalize("NFD").replace(/\p{Mn}/gu, "").normalize("NFC").toLowerCase();
}

/** Normaliza la lista: ignora vacíos, no repite (queda el primero), mantiene el orden. */
export function normalizarTags(entrada: readonly string[]): ResultadoTags {
  const tags: string[] = [];
  const vistos = new Set<string>();
  for (const crudo of entrada) {
    const tag = normalizarTag(crudo);
    if (tag === "") continue;
    if (largoEnCaracteres(tag) > TAG_LARGO_MAX) return { ok: false, error: "tag_muy_largo" };
    const forma = formaBusquedaTag(tag);
    if (vistos.has(forma)) continue;
    vistos.add(forma);
    tags.push(tag);
  }
  if (tags.length > TAGS_MAX) return { ok: false, error: "demasiados_tags" };
  return { ok: true, tags };
}

/** Un tag se muestra siempre con `#` delante. */
export function mostrarTag(tag: string): string {
  return `#${tag}`;
}
