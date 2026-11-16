// Unidades conocidas (ARQUITECTURA §5.1). Misma tabla que
// backend/internal/recetas/dominio_escalado.go.

export type TipoUnidad = "metrica" | "cocina" | "conteo" | "otra";

interface DatosUnidad {
  tipo: TipoUnidad;
  /** Plural; "" = no se pluraliza. */
  plural: string;
}

const UNIDADES: Readonly<Record<string, DatosUnidad>> = {
  g: { tipo: "metrica", plural: "" },
  kg: { tipo: "metrica", plural: "" },
  ml: { tipo: "metrica", plural: "" },
  l: { tipo: "metrica", plural: "" },
  taza: { tipo: "cocina", plural: "tazas" },
  cucharada: { tipo: "cocina", plural: "cucharadas" },
  cucharadita: { tipo: "cocina", plural: "cucharaditas" },
  pizca: { tipo: "cocina", plural: "pizcas" },
  unidad: { tipo: "conteo", plural: "" },
  diente: { tipo: "conteo", plural: "dientes" },
  hoja: { tipo: "conteo", plural: "hojas" },
  rama: { tipo: "conteo", plural: "ramas" },
  rodaja: { tipo: "conteo", plural: "rodajas" },
  lata: { tipo: "conteo", plural: "latas" },
  paquete: { tipo: "conteo", plural: "paquetes" },
  sobre: { tipo: "conteo", plural: "sobres" },
  atado: { tipo: "conteo", plural: "atados" },
  puñado: { tipo: "conteo", plural: "puñados" },
};

/** En el orden en que se ofrecen en el editor. */
export const UNIDADES_CONOCIDAS = [
  "g",
  "kg",
  "ml",
  "l",
  "taza",
  "cucharada",
  "cucharadita",
  "pizca",
  "unidad",
  "diente",
  "hoja",
  "rama",
  "rodaja",
  "lata",
  "paquete",
  "sobre",
  "atado",
  "puñado",
] as const;

export function claveUnidad(unidad: string): string {
  return unidad.normalize("NFC").trim().toLowerCase();
}

/** Datos de una unidad conocida, o undefined si es "otra". */
export function datosUnidad(unidad: string): DatosUnidad | undefined {
  return Object.hasOwn(UNIDADES, claveUnidad(unidad)) ? UNIDADES[claveUnidad(unidad)] : undefined;
}

/** null o vacía cuenta como conteo sin texto ("3" huevos). */
export function tipoDeUnidad(unidad: string | null): TipoUnidad {
  if (unidad === null || unidad.trim() === "") return "conteo";
  return datosUnidad(unidad)?.tipo ?? "otra";
}

/** Si la unidad coincide con un código conocido, devuelve el código; si no, null ("otra"). */
export function unidadConocida(unidad: string | null): string | null {
  if (unidad === null) return null;
  return datosUnidad(unidad) ? claveUnidad(unidad) : null;
}
