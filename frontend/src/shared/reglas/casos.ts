// Lector de los casos compartidos con Go (testdata/compartido/*.json).
// Solo para tests: usa node:fs, nunca lo importes desde código de la app.
import { existsSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";

export const DIR_RELATIVO = "testdata/compartido";

export type Caso<E, S> =
  | { nombre: string; entrada: E; tipo: "esperado"; esperado: S | null }
  | { nombre: string; entrada: E; tipo: "error"; error: string };

export interface ArchivoDeCasos<E, S> {
  regla: string;
  fuente: string;
  casos: Caso<E, S>[];
  /** Campos propios de cada regla (ej. `tolerancia`, `formaBusqueda`). */
  extras: Record<string, unknown>;
}

/** Busca testdata/compartido subiendo desde `desde` (por defecto, el cwd). */
export function dirCasos(desde: string = process.cwd()): string {
  let dir = desde;
  for (;;) {
    const candidato = join(dir, DIR_RELATIVO);
    if (existsSync(candidato)) return candidato;
    const padre = dirname(dir);
    if (padre === dir) throw new Error(`No se encontró ${DIR_RELATIVO}`);
    dir = padre;
  }
}

function esObjeto(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

/**
 * Lee un archivo de casos y valida su forma. Los tipos E y S los fija quien
 * llama; la validación de esos valores es responsabilidad del test.
 */
export function cargarCasos<E, S>(nombre: string): ArchivoDeCasos<E, S> {
  const crudo: unknown = JSON.parse(readFileSync(join(dirCasos(), nombre), "utf8"));
  if (!esObjeto(crudo)) throw new Error(`${nombre}: no es un objeto`);
  const { regla, fuente, casos, ...extras } = crudo;
  if (typeof regla !== "string" || typeof fuente !== "string" || !Array.isArray(casos)) {
    throw new Error(`${nombre}: faltan regla, fuente o casos`);
  }
  return {
    regla,
    fuente,
    extras,
    casos: casos.map((c: unknown, i): Caso<E, S> => {
      if (!esObjeto(c) || typeof c.nombre !== "string" || !("entrada" in c)) {
        throw new Error(`${nombre}: caso ${String(i)} mal formado`);
      }
      const tieneEsperado = "esperado" in c;
      const tieneError = "error" in c;
      if (tieneEsperado === tieneError) {
        throw new Error(`${nombre}: "${c.nombre}" debe tener exactamente uno de esperado/error`);
      }
      const entrada = c.entrada as E;
      if (tieneError) {
        if (typeof c.error !== "string") throw new Error(`${nombre}: "${c.nombre}" error no es texto`);
        return { nombre: c.nombre, entrada, tipo: "error", error: c.error };
      }
      return { nombre: c.nombre, entrada, tipo: "esperado", esperado: c.esperado as S | null };
    }),
  };
}
