// Referencias a otras recetas: `[[<uuid>|<texto>]]` (spec §2, ARQUITECTURA §5).
// Misma regla que backend/internal/recetas/dominio_referencias.go; ambas pasan
// testdata/compartido/referencias.json.
import { largoEnCaracteres } from "./texto";

/** Largo máximo del texto visible (en caracteres, ya recortado). */
export const REF_TEXTO_MAX = 100;
/** Recetas distintas que puede usar una receta. */
export const REFERENCIAS_MAX = 50;

export type Segmento = { texto: string } | { ref: string; texto: string };

export interface Parseo {
  segmentos: Segmento[];
  /** Ids sin repetir, en orden de aparición, en minúsculas. */
  ids: string[];
}

const UUID = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}";
const UUID_NULO = "00000000-0000-0000-0000-000000000000";

// Los mismos espacios que `unicode.IsSpace` de Go (`strings.TrimSpace`). El `\s`
// de JS difiere: incluye U+FEFF y no incluye U+0085.
const ESPACIO = "[\\t\\n\\v\\f\\r \\u0085\\u00A0\\u1680\\u2000-\\u200A\\u2028\\u2029\\u202F\\u205F\\u3000]";
const BORDES = new RegExp(`^${ESPACIO}+|${ESPACIO}+$`, "gu");

function recortar(s: string): string {
  return s.replace(BORDES, "");
}

export function parsearReferencias(texto: string): Parseo {
  const patron = new RegExp(`\\[\\[(${UUID})\\|([^\\[\\]|]*)\\]\\]`, "g");
  const segmentos: Segmento[] = [];
  const ids: string[] = [];
  const comun = (s: string) => {
    if (s === "") return;
    const ultimo = segmentos[segmentos.length - 1];
    if (ultimo && !("ref" in ultimo)) {
      ultimo.texto += s;
      return;
    }
    segmentos.push({ texto: s });
  };
  let desde = 0;
  for (const m of texto.matchAll(patron)) {
    const id = (m[1] ?? "").toLowerCase();
    const visible = recortar(m[2] ?? "");
    if (visible === "" || largoEnCaracteres(visible) > REF_TEXTO_MAX || id === UUID_NULO) continue;
    comun(texto.slice(desde, m.index));
    segmentos.push({ ref: id, texto: visible });
    if (!ids.includes(id)) ids.push(id);
    desde = m.index + m[0].length;
  }
  comun(texto.slice(desde));
  if (segmentos.length === 0) segmentos.push({ texto });
  return { segmentos, ids };
}

/**
 * Arma `[[id|nombre]]` para insertar desde el autocompletado. Quita `| [ ]` y
 * recorta el nombre para que la referencia siempre se pueda volver a leer.
 */
export function armarReferencia(id: string, nombre: string): string {
  const limpio = Array.from(nombre.replace(/[|[\]]/g, "").replace(/\s+/g, " ").trim())
    .slice(0, REF_TEXTO_MAX)
    .join("")
    .trim();
  return `[[${id}|${limpio === "" ? "receta" : limpio}]]`;
}
