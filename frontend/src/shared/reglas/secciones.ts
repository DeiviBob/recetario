// Secciones dentro de ingredientes y pasos (Fase 10, ARQUITECTURA §13.39). Solo
// TS: el back no agrupa, guarda `seccion` por ítem y valida largo y cantidad.

/** Largo máximo del título de una sección. Igual que `SeccionLargoMax` de Go. */
export const SECCION_LARGO_MAX = 100;
/** Máximo de títulos distintos por lista. Igual que `SeccionesMax` de Go. */
export const SECCIONES_MAX = 20;

export interface Grupo<T> {
  seccion: string | null;
  items: T[];
  /** Posición (desde 0) del primer ítem en la lista: para numerar de corrido. */
  inicio: number;
}

/**
 * Los ítems seguidos con la misma `seccion` (comparación exacta) forman un grupo;
 * el mismo título en dos tramos separados son dos grupos. Se respeta el orden.
 */
export function agruparPorSeccion<T extends { seccion?: string | null }>(items: readonly T[]): Grupo<T>[] {
  const grupos: Grupo<T>[] = [];
  items.forEach((item, i) => {
    const seccion = item.seccion ?? null;
    const ultimo = grupos.at(-1);
    if (ultimo?.seccion === seccion) ultimo.items.push(item);
    else grupos.push({ seccion, items: [item], inicio: i });
  });
  return grupos;
}

/** Cantidad de títulos distintos (sin contar los vacíos). */
export function contarSecciones(secciones: readonly (string | null)[]): number {
  return new Set(secciones.filter((s): s is string => s !== null && s !== "")).size;
}
