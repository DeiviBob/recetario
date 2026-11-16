// Autocompletado de `[[`: qué se está buscando según la posición del cursor.

/** Lo escrito después de `[[` (hasta el cursor) que abre el buscador. */
const ABRE = /\[\[([^[\]|\n]{0,50})$/;

export interface Consulta {
  q: string;
  /** Posición del `[[` en el texto. */
  inicio: number;
}

/** Si el cursor está justo después de `[[algo`, la búsqueda a mostrar. */
export function consultaEn(texto: string, cursor: number): Consulta | null {
  const m = ABRE.exec(texto.slice(0, cursor));
  if (!m) return null;
  return { q: m[1] ?? "", inicio: cursor - m[0].length };
}
