// 409 `receta_en_uso` (R7): el detalle que manda el backend, validado.
import { ErrorDeApi, type RecetaEnlace } from "../../api/cliente";

/** `detalle` del 409 `receta_en_uso` (R7). */
export interface DetalleEnUso {
  usadaEn: RecetaEnlace[];
  visibles: number;
  ocultas: number;
  /** El backend cuenta hasta 1000: true = alguna de las cuentas llegó al tope. */
  masDe: boolean;
}

/** Hasta cuánto cuenta el backend las recetas que la usan (detalle.masDe). */
export const TOPE_EN_USO = 1000;

function esEnlace(v: unknown): v is RecetaEnlace {
  return typeof v === "object" && v !== null && typeof (v as RecetaEnlace).id === "string" &&
    typeof (v as RecetaEnlace).nombre === "string";
}

/** Si el error es un 409 `receta_en_uso`, su detalle validado; si no, null. */
export function detalleEnUso(error: unknown): DetalleEnUso | null {
  if (!(error instanceof ErrorDeApi) || error.codigo !== "receta_en_uso") return null;
  const { usadaEn, visibles, ocultas, masDe } = error.detalle;
  return {
    usadaEn: Array.isArray(usadaEn) ? usadaEn.filter(esEnlace) : [],
    visibles: typeof visibles === "number" ? visibles : 0,
    ocultas: typeof ocultas === "number" ? ocultas : 0,
    masDe: masDe === true,
  };
}
