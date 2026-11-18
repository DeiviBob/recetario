// Escalado de porciones y cantidadMostrada (spec §5, ARQUITECTURA §5.1). Misma
// lógica que backend/internal/recetas/dominio_escalado.go; ambas pasan
// testdata/compartido/escalado.json. El detalle la usa para que −/+ sea instantáneo.
import { claveUnidad, datosUnidad, tipoDeUnidad } from "./unidades";

export const PORCIONES_MAX = 1000;

export interface EntradaEscalado {
  cantidad: number | null;
  /** Máximo de un rango (Fase 10); ausente o `null` = cantidad sola. */
  cantidadMax?: number | null;
  unidad: string | null;
  porcionesBase: number;
  porcionesElegidas: number;
}

export type ResultadoEscalado = { ok: true; texto: string | null } | { ok: false; error: "porciones_invalidas" };

/** Compensa errores de punto flotante en "mitad hacia arriba". Igual que en Go. */
const EPSILON = 1e-9;

const FRACCIONES: readonly { valor: number; texto: string }[] = [
  { valor: 0, texto: "" },
  { valor: 1 / 8, texto: "⅛" },
  { valor: 1 / 4, texto: "¼" },
  { valor: 1 / 3, texto: "⅓" },
  { valor: 1 / 2, texto: "½" },
  { valor: 2 / 3, texto: "⅔" },
  { valor: 3 / 4, texto: "¾" },
  { valor: 1, texto: "" },
];

export function porcionesValidas(n: number): boolean {
  return Number.isInteger(n) && n >= 1 && n <= PORCIONES_MAX;
}

/** cantidad × porcionesElegidas / porcionesBase, sin redondear. */
export function escalar(cantidad: number, porcionesBase: number, porcionesElegidas: number): number {
  return (cantidad * porcionesElegidas) / porcionesBase;
}

function redondear(v: number, decimales: number): number {
  const p = 10 ** decimales;
  return Math.floor(v * p + 0.5 + EPSILON) / p;
}

function conMinimo(v: number, decimales: number): number {
  return v > 0 ? v : 10 ** -decimales;
}

/** Coma decimal, sin ceros sobrantes ni separador de miles. */
function decimal(v: number): string {
  return v
    .toFixed(2)
    .replace(/0+$/u, "")
    .replace(/\.$/u, "")
    .replace(".", ",");
}

/** Va entre los extremos de un rango ("60–70 ml"): guion corto, sin espacios. */
export const SEPARADOR_RANGO = "–";

/** "a–b unidad", o "a unidad" si los dos números quedaron iguales. */
function unir(a: string, b: string, unidad: string): string {
  const numero = a === b ? a : `${a}${SEPARADOR_RANGO}${b}`;
  return unidad === "" ? numero : `${numero} ${unidad}`;
}

/** kg/l: < 10 → hasta 2 decimales; si no, hasta 1. */
const precisionGrande = (v: number) => (v < 10 ? 2 : 1);

/** Redondea un valor en la unidad chica (g, ml) y elige la unidad en que se muestra (998 g → 1 kg). */
function redondearMetrica(enChicaEntrada: number, chica: string, grande: string): [number, string] {
  let enChica = enChicaEntrada;
  if (enChica < 1000) {
    let r: number;
    let precision = 0;
    if (enChica < 10) {
      precision = 1;
      r = redondear(enChica, 1);
    } else if (enChica < 100) {
      r = redondear(enChica, 0);
    } else {
      r = Math.floor(enChica / 5 + 0.5 + EPSILON) * 5;
    }
    if (r < 1000) return [conMinimo(r, precision), chica];
    enChica = r;
  }
  const enGrande = enChica / 1000;
  return [redondear(enGrande, precisionGrande(enGrande)), grande];
}

function mostrarMetrica(vMin: number, vMax: number, unidad: string, sinEscalar: boolean): string {
  if (sinEscalar) {
    return unir(decimal(conMinimo(redondear(vMin, 2), 2)), decimal(conMinimo(redondear(vMax, 2), 2)), unidad);
  }
  const [chica, grande] = unidad === "ml" || unidad === "l" ? ["ml", "l"] : ["g", "kg"];
  const factor = unidad === grande ? 1000 : 1;
  const minChica = vMin * factor;
  const [maxNum, maxUnidad] = redondearMetrica(vMax * factor, chica, grande);
  if (maxUnidad === chica) return unir(decimal(redondearMetrica(minChica, chica, grande)[0]), decimal(maxNum), chica);
  // La unidad la decide el máximo. Si en esa unidad el mínimo redondea a 0 o al
  // mínimo de la precisión, cada extremo va en la suya ("4 g–4 kg", §13.40).
  const enGrande = minChica / 1000;
  const precision = precisionGrande(enGrande);
  const r = redondear(enGrande, precision);
  if (r <= 10 ** -precision + EPSILON) {
    const [minNum, minUnidad] = redondearMetrica(minChica, chica, grande);
    return `${decimal(minNum)} ${minUnidad}${SEPARADOR_RANGO}${decimal(maxNum)} ${grande}`;
  }
  return unir(decimal(r), decimal(maxNum), grande);
}

/** Parte entera + fracción de cocina: el texto y el valor redondeado. */
function numeroFraccion(v: number): [string, number] {
  let entero = Math.floor(v);
  const resto = v - entero;
  let elegida = 0;
  FRACCIONES.forEach((f, i) => {
    // Con empate gana la mayor ("mitad hacia arriba").
    const actual = FRACCIONES[elegida]?.valor ?? 0;
    if (Math.abs(resto - f.valor) <= Math.abs(resto - actual) + EPSILON) elegida = i;
  });
  let frac = FRACCIONES[elegida] ?? { valor: 0, texto: "" };
  if (frac.valor === 1) {
    entero += 1;
    frac = { valor: 0, texto: "" };
  }
  if (entero === 0 && frac.valor === 0) frac = { valor: 1 / 8, texto: "⅛" }; // mínimo ⅛

  if (entero > 0 && frac.texto !== "") return [`${String(entero)} ${frac.texto}`, entero + frac.valor];
  if (entero > 0) return [String(entero), entero];
  return [frac.texto, frac.valor];
}

function mostrarFraccion(vMin: number, vMax: number, unidad: string | null): string {
  const [a] = numeroFraccion(vMin);
  const [b, valor] = numeroFraccion(vMax);
  let clave = unidad === null ? "" : claveUnidad(unidad);
  if (clave === "unidad") clave = ""; // "3" y no "3 unidades"
  const plural = datosUnidad(clave)?.plural ?? "";
  // Plural según el máximo ya redondeado.
  return unir(a, b, clave !== "" && valor > 1 && plural !== "" ? plural : clave);
}

function numeroOtra(v: number, sinEscalar: boolean): string {
  if (sinEscalar) return decimal(conMinimo(redondear(v, 2), 2));
  if (v < 10) return decimal(conMinimo(redondear(v, 1), 1));
  return decimal(redondear(v, 0));
}

/**
 * Texto de una cantidad (o de un rango, con `cantidadMax`) para porcionesElegidas.
 * Sin cantidad → `null`. Una cantidad sola es el rango [cantidad, cantidad].
 */
export function cantidadMostrada(e: EntradaEscalado): ResultadoEscalado {
  if (!porcionesValidas(e.porcionesBase) || !porcionesValidas(e.porcionesElegidas)) {
    return { ok: false, error: "porciones_invalidas" };
  }
  if (e.cantidad === null) return { ok: true, texto: null };
  const vMin = escalar(e.cantidad, e.porcionesBase, e.porcionesElegidas);
  const max = e.cantidadMax ?? null;
  const vMax = max === null ? vMin : escalar(max, e.porcionesBase, e.porcionesElegidas);
  const sinEscalar = e.porcionesBase === e.porcionesElegidas;
  const tipo = tipoDeUnidad(e.unidad);
  let texto: string;
  if (tipo === "metrica") texto = mostrarMetrica(vMin, vMax, claveUnidad(e.unidad ?? ""), sinEscalar);
  else if (tipo === "otra") {
    texto = unir(numeroOtra(vMin, sinEscalar), numeroOtra(vMax, sinEscalar), (e.unidad ?? "").trim());
  } else texto = mostrarFraccion(vMin, vMax, e.unidad);
  return { ok: true, texto };
}
