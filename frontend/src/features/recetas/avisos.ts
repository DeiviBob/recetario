import type { Aviso } from "../../api/cliente";

function esAviso(v: unknown): v is Aviso {
  if (typeof v !== "object" || v === null) return false;
  const a = v as Record<string, unknown>;
  return a.codigo === "ciclo_referencias" && Array.isArray(a.recetas) && typeof a.ocultas === "number";
}

/** Los avisos que el editor pasa al detalle en el state de la navegación (R6). */
export function avisosDelEstado(estado: unknown): Aviso[] {
  if (typeof estado !== "object" || estado === null || !("avisos" in estado)) return [];
  const { avisos } = estado;
  return Array.isArray(avisos) ? avisos.filter(esAviso) : [];
}
