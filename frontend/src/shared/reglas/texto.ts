/**
 * Largo en code points, igual que `utf8.RuneCountInString` en Go: así front y
 * back cuentan lo mismo ("ñ" vale 1, no 2 como con `.length` en algunos casos).
 */
export function largoEnCaracteres(s: string): number {
  // El iterador de strings recorre code points (no unidades UTF-16 ni grafemas).
  return Array.from(s).length;
}

/**
 * Clase de los espacios de `unicode.IsSpace` de Go (y de `strings.TrimSpace`), para
 * usar dentro de una RegExp con la bandera `u`. El `\s` de JS difiere: incluye U+FEFF
 * y no incluye U+0085. La usan las reglas duplicadas con Go (referencias, tags).
 */
export const ESPACIO_GO =
  "[\\t\\n\\v\\f\\r \\u0085\\u00A0\\u1680\\u2000-\\u200A\\u2028\\u2029\\u202F\\u205F\\u3000]";

const BORDES_GO = new RegExp(`^${ESPACIO_GO}+|${ESPACIO_GO}+$`, "gu");

/** Recorta como `strings.TrimSpace` de Go. */
export function recortarComoGo(s: string): string {
  return s.replace(BORDES_GO, "");
}
