// Escalado de porciones y cantidadMostrada (spec §5, ARQUITECTURA §5.1). Misma
// lógica que backend/internal/recetas/dominio_escalado.go; ambas pasan
// testdata/compartido/escalado.json. El detalle la usa para que −/+ sea instantáneo.
import { claveUnidad, datosUnidad, tipoDeUnidad } from "./unidades";

export const PORCIONES_MAX = 1000;

export interface EntradaEscalado {
  cantidad: number | null;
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

function mostrarMetrica(v: number, unidad: string, sinEscalar: boolean): string {
  if (sinEscalar) return `${decimal(conMinimo(redondear(v, 2), 2))} ${unidad}`;
  const [chica, grande] = unidad === "ml" || unidad === "l" ? ["ml", "l"] : ["g", "kg"];
  let enChica = unidad === grande ? v * 1000 : v;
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
    if (r < 1000) return `${decimal(conMinimo(r, precision))} ${chica}`;
    enChica = r; // 998 g → 1000 → 1 kg
  }
  const enGrande = enChica / 1000;
  return `${decimal(redondear(enGrande, enGrande < 10 ? 2 : 1))} ${grande}`;
}

function mostrarFraccion(v: number, unidad: string | null): string {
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

  let numero: string;
  if (entero > 0 && frac.texto !== "") numero = `${String(entero)} ${frac.texto}`;
  else if (entero > 0) numero = String(entero);
  else numero = frac.texto;

  const clave = unidad === null ? "" : claveUnidad(unidad);
  if (clave === "" || clave === "unidad") return numero; // "3" y no "3 unidades"
  const plural = datosUnidad(clave)?.plural ?? "";
  return `${numero} ${entero + frac.valor > 1 && plural !== "" ? plural : clave}`;
}

function mostrarOtra(v: number, unidad: string, sinEscalar: boolean): string {
  if (sinEscalar) return `${decimal(conMinimo(redondear(v, 2), 2))} ${unidad}`;
  if (v < 10) return `${decimal(conMinimo(redondear(v, 1), 1))} ${unidad}`;
  return `${decimal(redondear(v, 0))} ${unidad}`;
}

/** Texto de una cantidad para porcionesElegidas. Sin cantidad → `null`. */
export function cantidadMostrada(e: EntradaEscalado): ResultadoEscalado {
  if (!porcionesValidas(e.porcionesBase) || !porcionesValidas(e.porcionesElegidas)) {
    return { ok: false, error: "porciones_invalidas" };
  }
  if (e.cantidad === null) return { ok: true, texto: null };
  const v = escalar(e.cantidad, e.porcionesBase, e.porcionesElegidas);
  const sinEscalar = e.porcionesBase === e.porcionesElegidas;
  const tipo = tipoDeUnidad(e.unidad);
  let texto: string;
  if (tipo === "metrica") texto = mostrarMetrica(v, claveUnidad(e.unidad ?? ""), sinEscalar);
  else if (tipo === "otra") texto = mostrarOtra(v, (e.unidad ?? "").trim(), sinEscalar);
  else texto = mostrarFraccion(v, e.unidad);
  return { ok: true, texto };
}
