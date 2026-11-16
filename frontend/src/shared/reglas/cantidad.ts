// Parseo del campo cantidad (ARQUITECTURA §5.1). Misma lógica que
// backend/internal/recetas/dominio_cantidad.go; ambas pasan testdata/compartido/cantidad.json.

export const CANTIDAD_MAX = 1_000_000;

export type ResultadoCantidad = { ok: true; cantidad: number | null } | { ok: false; error: "cantidad_invalida" };

export const FRACCIONES_UNICODE: Readonly<Record<string, number>> = {
  "½": 1 / 2,
  "⅓": 1 / 3,
  "⅔": 2 / 3,
  "¼": 1 / 4,
  "¾": 3 / 4,
  "⅛": 1 / 8,
};

// `\s` de Go es [\t\n\f\r ]: se usa la misma clase para que acepten lo mismo.
const PATRON_MILES = /^(\d+)((?:\.\d{3})+)(?:,(\d+))?$/u;
const PATRON_DECIMAL = /^(\d+)(?:[.,](\d+))?$/u;
const PATRON_FRACCION = /^(?:(\d+)[\t\n\f\r ]+)?(\d+)\/(\d+)$/u;
const PATRON_UNICODE = /^(?:(\d+)[\t\n\f\r ]*)?([½⅓⅔¼¾⅛])$/u;

const INVALIDA = { ok: false, error: "cantidad_invalida" } as const;

/** R2: > 0, ≤ CANTIDAD_MAX y finito. */
export function cantidadValida(v: number): boolean {
  return Number.isFinite(v) && v > 0 && v <= CANTIDAD_MAX;
}

function numeroDe(s: string): number | null {
  const miles = PATRON_MILES.exec(s);
  if (miles?.[1] !== undefined && miles[2] !== undefined && /[1-9]/u.test(miles[1])) {
    const decimales = miles[3] === undefined ? "" : `.${miles[3]}`;
    return Number(miles[1] + miles[2].replaceAll(".", "") + decimales);
  }
  const decimal = PATRON_DECIMAL.exec(s);
  if (decimal?.[1] !== undefined) {
    return Number(decimal[2] === undefined ? decimal[1] : `${decimal[1]}.${decimal[2]}`);
  }
  const fraccion = PATRON_FRACCION.exec(s);
  if (fraccion?.[2] !== undefined && fraccion[3] !== undefined) {
    const den = Number(fraccion[3]);
    if (den === 0) return null;
    return (fraccion[1] === undefined ? 0 : Number(fraccion[1])) + Number(fraccion[2]) / den;
  }
  const unicode = PATRON_UNICODE.exec(s);
  if (unicode?.[2] !== undefined) {
    return (unicode[1] === undefined ? 0 : Number(unicode[1])) + (FRACCIONES_UNICODE[unicode[2]] ?? NaN);
  }
  return null;
}

/** Convierte lo que escribe el usuario. Vacío → sin cantidad (`null`). */
export function parsearCantidad(entrada: string): ResultadoCantidad {
  const s = entrada.trim();
  if (s === "") return { ok: true, cantidad: null };
  const v = numeroDe(s);
  if (v === null || !cantidadValida(v)) return INVALIDA;
  return { ok: true, cantidad: v };
}
