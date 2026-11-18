// Estado del formulario del editor y su traducción a/desde la API. Puro (sin
// React) para testearlo solo. Las cantidades se guardan como el texto que
// escribe el usuario ("½", "1,5", "60-70") y se parsean al guardar (shared/reglas/cantidad).
// Las secciones (Fase 10) son filas de título intercaladas en ingredientes y pasos:
// cada ítem pertenece al título de arriba. Al guardar se convierten en `seccion` por ítem.
import type { ErrorCampo, Receta, RecetaEntrada } from "../../../api/cliente";
import { FRACCIONES_UNICODE, parsearCantidad } from "../../../shared/reglas/cantidad";
import { porcionesValidas } from "../../../shared/reglas/escalado";
import { contarSecciones, SECCION_LARGO_MAX, SECCIONES_MAX } from "../../../shared/reglas/secciones";
import { formaBusquedaTag, normalizarTag, normalizarTags } from "../../../shared/reglas/tags";

export interface FilaIngrediente {
  tipo: "ingrediente";
  /** Clave local para `key` de React (estable mientras se edita). */
  clave: string;
  /** Id del servidor si el ingrediente ya existía. */
  id?: string;
  nombre: string;
  /** Lo escrito: "2", "½", o un rango "60-70". */
  cantidad: string;
  /** Código de la lista, texto libre (si `otra`) o "" (sin unidad). */
  unidad: string;
  otra: boolean;
  nota: string;
}

export interface FilaTexto {
  tipo: "texto";
  clave: string;
  id?: string;
  texto: string;
}

/** Título de sección: los ítems de abajo (hasta el próximo título) son de esta sección. Vacío = sin sección. */
export interface FilaSeccion {
  tipo: "seccion";
  clave: string;
  titulo: string;
}

export type FilaDeIngredientes = FilaIngrediente | FilaSeccion;
export type FilaDePasos = FilaTexto | FilaSeccion;

/** Listas que pueden tener secciones. */
export type ListaConSecciones = "ingredientes" | "pasos";

export const esSeccion = (f: { tipo: string }): f is FilaSeccion => f.tipo === "seccion";

/**
 * Número de cada fila para las etiquetas: los ítems se numeran de corrido sin
 * contar los títulos ("paso 3"), y los títulos aparte ("sección 2").
 */
export function numerarFilas(filas: readonly { tipo: string }[]): number[] {
  let items = 0;
  let titulos = 0;
  return filas.map((f) => (esSeccion(f) ? ++titulos : ++items));
}

export interface FilaFoto {
  clave: string;
  id?: string;
  /** Foto ya subida (POST /media). */
  mediaId: string;
  descripcion: string;
}

/** Máximo de fotos por receta (R9). */
export const FOTOS_MAX = 10;

export interface BorradorReceta {
  nombre: string;
  porciones: string;
  ingredientes: FilaDeIngredientes[];
  pasos: FilaDePasos[];
  observaciones: FilaTexto[];
  /** En orden: la primera es la portada. */
  fotos: FilaFoto[];
  tags: string[];
  /** Lo que está escrito en el campo de tags y todavía no es un chip. */
  tagPendiente: string;
}

export type Lista = "ingredientes" | "pasos" | "observaciones" | "fotos";

/**
 * Errores por campo: la clave es `campo` (nombre, porcionesBase, tags, fotos, ingredientes, pasos)
 * o `<lista>:<clave>:<campo>` (el título de una sección es `<lista>:<clave>:titulo`).
 */
export type Errores = Record<string, string>;

export const campoDeFila = (lista: Lista, clave: string, campo: string) => `${lista}:${clave}:${campo}`;

let secuencia = 0;
export function nuevaClave(): string {
  secuencia += 1;
  return `f${String(secuencia)}`;
}

export function filaIngredienteVacia(): FilaIngrediente {
  return { tipo: "ingrediente", clave: nuevaClave(), nombre: "", cantidad: "", unidad: "", otra: false, nota: "" };
}

export function filaTextoVacia(): FilaTexto {
  return { tipo: "texto", clave: nuevaClave(), texto: "" };
}

export function borradorVacio(): BorradorReceta {
  return {
    nombre: "",
    porciones: "4",
    ingredientes: [filaIngredienteVacia()],
    pasos: [filaTextoVacia()],
    observaciones: [],
    fotos: [],
    tags: [],
    tagPendiente: "",
  };
}

const GLIFOS = Object.entries(FRACCIONES_UNICODE);

/** Número → texto editable: usa ½ ⅓ … si la parte decimal es una de esas fracciones; si no, coma decimal. */
export function textoDeCantidad(cantidad: number | null): string {
  if (cantidad === null) return "";
  const entero = Math.floor(cantidad);
  const resto = cantidad - entero;
  const glifo = GLIFOS.find(([, v]) => Math.abs(v - resto) < 1e-9)?.[0];
  if (glifo !== undefined) return entero > 0 ? `${String(entero)} ${glifo}` : glifo;
  return String(cantidad).replace(".", ",");
}

/** Cantidad o rango → texto editable ("60-70", "½-1"). */
export function textoDeRango(cantidad: number | null, cantidadMax: number | null): string {
  const minimo = textoDeCantidad(cantidad);
  return cantidadMax === null || minimo === "" ? minimo : `${minimo}-${textoDeCantidad(cantidadMax)}`;
}

/** Intercala un título cada vez que cambia la sección entre ítems seguidos (volver a `null` → título vacío). */
function conSecciones<T extends { seccion: string | null }, F>(items: readonly T[], fila: (item: T) => F): (F | FilaSeccion)[] {
  const filas: (F | FilaSeccion)[] = [];
  let actual: string | null = null;
  for (const item of items) {
    if (item.seccion !== actual) {
      filas.push({ tipo: "seccion", clave: nuevaClave(), titulo: item.seccion ?? "" });
      actual = item.seccion;
    }
    filas.push(fila(item));
  }
  return filas;
}

const UNIDADES_LISTA = new Set([
  "g", "kg", "ml", "l", "taza", "cucharada", "cucharadita", "pizca", "unidad",
  "diente", "hoja", "rama", "rodaja", "lata", "paquete", "sobre", "atado", "puñado",
]);

export function borradorDesdeReceta(r: Receta): BorradorReceta {
  return {
    nombre: r.nombre,
    porciones: String(r.porcionesBase),
    ingredientes: conSecciones(r.ingredientes, (i): FilaIngrediente => {
      const unidad = i.unidad ?? "";
      return {
        tipo: "ingrediente",
        clave: nuevaClave(),
        id: i.id,
        nombre: i.nombre,
        cantidad: textoDeRango(i.cantidad, i.cantidadMax),
        unidad,
        otra: unidad !== "" && !UNIDADES_LISTA.has(unidad),
        nota: i.nota ?? "",
      };
    }),
    pasos: conSecciones(r.pasos, (p): FilaTexto => ({ tipo: "texto", clave: nuevaClave(), id: p.id, texto: p.texto })),
    observaciones: r.observaciones.map((o) => ({ tipo: "texto", clave: nuevaClave(), id: o.id, texto: o.texto })),
    fotos: r.fotos.map((f) => ({ clave: nuevaClave(), id: f.id, mediaId: f.mediaId, descripcion: f.descripcion ?? "" })),
    tags: r.tags,
    tagPendiente: "",
  };
}

/**
 * Claves de las filas en el orden en que se mandaron (para ubicar los errores del 422).
 * `seccionDe` tiene, por ítem enviado, la clave del título de su sección.
 */
export type ClavesEnviadas = Record<Lista, string[]> & {
  seccionDe: Record<ListaConSecciones, (string | undefined)[]>;
};

export type ResultadoEntrada =
  | { ok: true; entrada: RecetaEntrada; claves: ClavesEnviadas }
  | { ok: false; errores: Errores };

const vacio = (s: string) => s.trim() === "";
const opcional = (s: string) => (vacio(s) ? null : s.trim());
/** Largo en caracteres como lo cuenta Go (runas, después de NFC). */
const largo = (s: string) => Array.from(s.normalize("NFC")).length;

/**
 * Recorre una lista con secciones: llama a `item` con el título vigente de cada ítem
 * (o `null`) y valida los títulos (largo y cantidad de distintos con ítems).
 */
function recorrerSecciones<F extends { tipo: string; clave: string }>(
  lista: ListaConSecciones,
  filas: readonly (F | FilaSeccion)[],
  errores: Errores,
  item: (fila: F, seccion: string | null, claveTitulo: string | undefined) => void,
): void {
  let seccion: string | null = null;
  let claveTitulo: string | undefined;
  for (const f of filas) {
    if (esSeccion(f)) {
      seccion = opcional(f.titulo);
      claveTitulo = f.clave;
      if (seccion !== null && largo(seccion) > SECCION_LARGO_MAX) errores[campoDeFila(lista, f.clave, "titulo")] = "muy_largo";
      continue;
    }
    item(f, seccion, claveTitulo);
  }
}

/**
 * Valida y arma el cuerpo para POST/PUT. Las filas completamente vacías se
 * ignoran. El tag pendiente se suma a los tags.
 */
export function entradaDesdeBorrador(b: BorradorReceta): ResultadoEntrada {
  const errores: Errores = {};
  if (vacio(b.nombre)) errores.nombre = "nombre_vacio";
  const porciones = Number(b.porciones.trim());
  if (vacio(b.porciones) || !porcionesValidas(porciones)) errores.porcionesBase = "porciones_invalidas";

  const claves: ClavesEnviadas = {
    ingredientes: [], pasos: [], observaciones: [], fotos: [],
    seccionDe: { ingredientes: [], pasos: [] },
  };
  const ingredientes: RecetaEntrada["ingredientes"] = [];
  recorrerSecciones<FilaIngrediente>("ingredientes", b.ingredientes, errores, (f, seccion, claveTitulo) => {
    if (vacio(f.nombre) && vacio(f.cantidad) && vacio(f.nota)) return;
    if (vacio(f.nombre)) errores[campoDeFila("ingredientes", f.clave, "nombre")] = "nombre_vacio";
    const cantidad = parsearCantidad(f.cantidad);
    if (!cantidad.ok) errores[campoDeFila("ingredientes", f.clave, "cantidad")] = cantidad.error;
    claves.ingredientes.push(f.clave);
    claves.seccionDe.ingredientes.push(claveTitulo);
    ingredientes.push({
      ...(f.id ? { id: f.id } : {}),
      nombre: f.nombre.trim(),
      cantidad: cantidad.ok ? cantidad.cantidad : null,
      cantidadMax: cantidad.ok ? cantidad.cantidadMax : null,
      unidad: opcional(f.unidad),
      nota: opcional(f.nota),
      seccion,
    });
  });

  const pasos: RecetaEntrada["pasos"] = [];
  recorrerSecciones<FilaTexto>("pasos", b.pasos, errores, (f, seccion, claveTitulo) => {
    if (vacio(f.texto)) return;
    claves.pasos.push(f.clave);
    claves.seccionDe.pasos.push(claveTitulo);
    pasos.push({ ...(f.id ? { id: f.id } : {}), texto: f.texto.trim(), seccion });
  });
  for (const [lista, items] of [["ingredientes", ingredientes], ["pasos", pasos]] as const) {
    const titulos = items.map((i) => (i.seccion ?? null)?.normalize("NFC") ?? null);
    if (contarSecciones(titulos) > SECCIONES_MAX) errores[lista] = "demasiadas_secciones";
  }

  const observaciones = b.observaciones
    .filter((f) => !vacio(f.texto))
    .map((f) => {
      claves.observaciones.push(f.clave);
      return { ...(f.id ? { id: f.id } : {}), texto: f.texto.trim() };
    });
  const fotos = b.fotos.map((f) => {
    claves.fotos.push(f.clave);
    return { ...(f.id ? { id: f.id } : {}), mediaId: f.mediaId, descripcion: opcional(f.descripcion) };
  });

  const tags = normalizarTags([...b.tags, b.tagPendiente]);
  if (!tags.ok) errores.tags = tags.error;

  if (Object.keys(errores).length > 0) return { ok: false, errores };
  return {
    ok: true,
    claves,
    entrada: {
      nombre: b.nombre.trim(),
      porcionesBase: porciones,
      ingredientes,
      pasos,
      observaciones,
      fotos,
      tags: tags.ok ? tags.tags : [],
    },
  };
}

const RUTA_FILA = /^(ingredientes|pasos|observaciones|fotos)\[(\d+)\]\.(\w+)$/u;

/** Ubica los errores del 422 del servidor en las filas que se mandaron. */
export function erroresDelServidor(errores: readonly ErrorCampo[], claves: ClavesEnviadas): Errores {
  const r: Errores = {};
  for (const e of errores) {
    const m = RUTA_FILA.exec(e.campo);
    const lista = m?.[1] as Lista | undefined;
    const indice = Number(m?.[2]);
    let clave = lista && m?.[2] !== undefined ? claves[lista][indice] : undefined;
    let campo = m?.[3];
    if ((lista === "ingredientes" || lista === "pasos") && campo === "seccion") {
      // El título no se manda: el error va en la fila de título de ese ítem.
      clave = claves.seccionDe[lista][indice];
      campo = "titulo";
    } else if (campo === "cantidadMax") {
      campo = "cantidad"; // el rango se escribe en el mismo campo
    }
    if (lista && clave && campo) r[campoDeFila(lista, clave, campo)] = e.codigo;
    else if (["nombre", "porcionesBase", "tags", "fotos", "ingredientes", "pasos"].includes(e.campo)) r[e.campo] = e.codigo;
    else r.general = e.codigo;
  }
  return r;
}

export type Accion =
  | { tipo: "campo"; campo: "nombre" | "porciones"; valor: string }
  | { tipo: "ingrediente"; clave: string; cambios: Partial<Omit<FilaIngrediente, "tipo" | "clave" | "id">> }
  | { tipo: "texto"; lista: "pasos" | "observaciones"; clave: string; texto: string }
  | { tipo: "agregar"; lista: Exclude<Lista, "fotos"> }
  /** Agrega al final un título (con esa clave, para enfocarlo) y un ítem vacío debajo. */
  | { tipo: "agregarSeccion"; lista: ListaConSecciones; clave: string }
  | { tipo: "tituloSeccion"; lista: ListaConSecciones; clave: string; titulo: string }
  | { tipo: "agregarFoto"; mediaId: string }
  | { tipo: "descripcionFoto"; clave: string; descripcion: string }
  | { tipo: "quitar"; lista: Lista; clave: string }
  | { tipo: "mover"; lista: Lista; clave: string; delta: -1 | 1 }
  | { tipo: "tagPendiente"; valor: string }
  | { tipo: "agregarTag"; texto: string }
  | { tipo: "quitarTag"; tag: string }
  | { tipo: "reiniciar"; borrador: BorradorReceta };

function mover<T extends { clave: string }>(filas: T[], clave: string, delta: number): T[] {
  const i = filas.findIndex((f) => f.clave === clave);
  const j = i + delta;
  if (i < 0 || j < 0 || j >= filas.length) return filas;
  const copia = [...filas];
  const [fila] = copia.splice(i, 1);
  if (fila) copia.splice(j, 0, fila);
  return copia;
}

/** Agrega los tags escritos (separados por coma) sin repetir, normalizados como se van a guardar. */
export function agregarTags(actuales: readonly string[], texto: string): string[] {
  const tags = [...actuales];
  const formas = new Set(tags.map(formaBusquedaTag));
  for (const parte of texto.split(",")) {
    const tag = normalizarTag(parte);
    if (tag === "" || formas.has(formaBusquedaTag(tag))) continue;
    formas.add(formaBusquedaTag(tag));
    tags.push(tag);
  }
  return tags;
}

export function reducerBorrador(b: BorradorReceta, a: Accion): BorradorReceta {
  switch (a.tipo) {
    case "campo":
      return { ...b, [a.campo]: a.valor };
    case "ingrediente":
      return {
        ...b,
        ingredientes: b.ingredientes.map((f) => (f.clave === a.clave && !esSeccion(f) ? { ...f, ...a.cambios } : f)),
      };
    case "texto":
      if (a.lista === "pasos") {
        return { ...b, pasos: b.pasos.map((f) => (f.clave === a.clave && !esSeccion(f) ? { ...f, texto: a.texto } : f)) };
      }
      return { ...b, observaciones: b.observaciones.map((f) => (f.clave === a.clave ? { ...f, texto: a.texto } : f)) };
    case "agregar":
      if (a.lista === "ingredientes") return { ...b, ingredientes: [...b.ingredientes, filaIngredienteVacia()] };
      if (a.lista === "pasos") return { ...b, pasos: [...b.pasos, filaTextoVacia()] };
      return { ...b, observaciones: [...b.observaciones, filaTextoVacia()] };
    case "agregarSeccion": {
      const titulo: FilaSeccion = { tipo: "seccion", clave: a.clave, titulo: "" };
      if (a.lista === "ingredientes") return { ...b, ingredientes: [...b.ingredientes, titulo, filaIngredienteVacia()] };
      return { ...b, pasos: [...b.pasos, titulo, filaTextoVacia()] };
    }
    case "tituloSeccion": {
      const renombrar = <F extends { tipo: string; clave: string }>(f: F | FilaSeccion) =>
        f.clave === a.clave && esSeccion(f) ? { ...f, titulo: a.titulo } : f;
      if (a.lista === "ingredientes") return { ...b, ingredientes: b.ingredientes.map(renombrar) };
      return { ...b, pasos: b.pasos.map(renombrar) };
    }
    case "agregarFoto":
      if (b.fotos.length >= FOTOS_MAX) return b;
      return { ...b, fotos: [...b.fotos, { clave: nuevaClave(), mediaId: a.mediaId, descripcion: "" }] };
    case "descripcionFoto":
      return { ...b, fotos: b.fotos.map((f) => (f.clave === a.clave ? { ...f, descripcion: a.descripcion } : f)) };
    case "quitar":
      switch (a.lista) {
        case "ingredientes":
          return { ...b, ingredientes: b.ingredientes.filter((f) => f.clave !== a.clave) };
        case "fotos":
          return { ...b, fotos: b.fotos.filter((f) => f.clave !== a.clave) };
        case "pasos":
          return { ...b, pasos: b.pasos.filter((f) => f.clave !== a.clave) };
        default:
          return { ...b, observaciones: b.observaciones.filter((f) => f.clave !== a.clave) };
      }
    case "mover":
      switch (a.lista) {
        case "ingredientes":
          return { ...b, ingredientes: mover(b.ingredientes, a.clave, a.delta) };
        case "fotos":
          return { ...b, fotos: mover(b.fotos, a.clave, a.delta) };
        case "pasos":
          return { ...b, pasos: mover(b.pasos, a.clave, a.delta) };
        default:
          return { ...b, observaciones: mover(b.observaciones, a.clave, a.delta) };
      }
    case "tagPendiente":
      return { ...b, tagPendiente: a.valor };
    case "agregarTag":
      return { ...b, tags: agregarTags(b.tags, a.texto), tagPendiente: "" };
    case "quitarTag":
      return { ...b, tags: b.tags.filter((t) => t !== a.tag) };
    case "reiniciar":
      return a.borrador;
  }
}

/** Hay cambios sin guardar respecto de lo último guardado o cargado. */
export function estaSucio(actual: BorradorReceta, guardado: BorradorReceta): boolean {
  return JSON.stringify(actual) !== JSON.stringify(guardado);
}
