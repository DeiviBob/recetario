// Estado del formulario del editor y su traducción a/desde la API. Puro (sin
// React) para testearlo solo. Las cantidades se guardan como el texto que
// escribe el usuario ("½", "1,5") y se parsean al guardar (shared/reglas/cantidad).
import type { ErrorCampo, Receta, RecetaEntrada } from "../../../api/cliente";
import { FRACCIONES_UNICODE, parsearCantidad } from "../../../shared/reglas/cantidad";
import { porcionesValidas } from "../../../shared/reglas/escalado";
import { formaBusquedaTag, normalizarTag, normalizarTags } from "../../../shared/reglas/tags";

export interface FilaIngrediente {
  /** Clave local para `key` de React (estable mientras se edita). */
  clave: string;
  /** Id del servidor si el ingrediente ya existía. */
  id?: string;
  nombre: string;
  cantidad: string;
  /** Código de la lista, texto libre (si `otra`) o "" (sin unidad). */
  unidad: string;
  otra: boolean;
  nota: string;
}

export interface FilaTexto {
  clave: string;
  id?: string;
  texto: string;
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
  ingredientes: FilaIngrediente[];
  pasos: FilaTexto[];
  observaciones: FilaTexto[];
  /** En orden: la primera es la portada. */
  fotos: FilaFoto[];
  tags: string[];
  /** Lo que está escrito en el campo de tags y todavía no es un chip. */
  tagPendiente: string;
}

export type Lista = "ingredientes" | "pasos" | "observaciones" | "fotos";

/** Errores por campo: la clave es `campo` (nombre, porcionesBase, tags) o `<lista>:<clave>:<campo>`. */
export type Errores = Record<string, string>;

export const campoDeFila = (lista: Lista, clave: string, campo: string) => `${lista}:${clave}:${campo}`;

let secuencia = 0;
export function nuevaClave(): string {
  secuencia += 1;
  return `f${String(secuencia)}`;
}

export function filaIngredienteVacia(): FilaIngrediente {
  return { clave: nuevaClave(), nombre: "", cantidad: "", unidad: "", otra: false, nota: "" };
}

export function filaTextoVacia(): FilaTexto {
  return { clave: nuevaClave(), texto: "" };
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

const UNIDADES_LISTA = new Set([
  "g", "kg", "ml", "l", "taza", "cucharada", "cucharadita", "pizca", "unidad",
  "diente", "hoja", "rama", "rodaja", "lata", "paquete", "sobre", "atado", "puñado",
]);

export function borradorDesdeReceta(r: Receta): BorradorReceta {
  return {
    nombre: r.nombre,
    porciones: String(r.porcionesBase),
    ingredientes: r.ingredientes.map((i) => {
      const unidad = i.unidad ?? "";
      return {
        clave: nuevaClave(),
        id: i.id,
        nombre: i.nombre,
        cantidad: textoDeCantidad(i.cantidad),
        unidad,
        otra: unidad !== "" && !UNIDADES_LISTA.has(unidad),
        nota: i.nota ?? "",
      };
    }),
    pasos: r.pasos.map((p) => ({ clave: nuevaClave(), id: p.id, texto: p.texto })),
    observaciones: r.observaciones.map((o) => ({ clave: nuevaClave(), id: o.id, texto: o.texto })),
    fotos: r.fotos.map((f) => ({ clave: nuevaClave(), id: f.id, mediaId: f.mediaId, descripcion: f.descripcion ?? "" })),
    tags: r.tags,
    tagPendiente: "",
  };
}

/** Claves de las filas en el orden en que se mandaron (para ubicar los errores del 422). */
export type ClavesEnviadas = Record<Lista, string[]>;

export type ResultadoEntrada =
  | { ok: true; entrada: RecetaEntrada; claves: ClavesEnviadas }
  | { ok: false; errores: Errores };

const vacio = (s: string) => s.trim() === "";
const opcional = (s: string) => (vacio(s) ? null : s.trim());

/**
 * Valida y arma el cuerpo para POST/PUT. Las filas completamente vacías se
 * ignoran. El tag pendiente se suma a los tags.
 */
export function entradaDesdeBorrador(b: BorradorReceta): ResultadoEntrada {
  const errores: Errores = {};
  if (vacio(b.nombre)) errores.nombre = "nombre_vacio";
  const porciones = Number(b.porciones.trim());
  if (vacio(b.porciones) || !porcionesValidas(porciones)) errores.porcionesBase = "porciones_invalidas";

  const claves: ClavesEnviadas = { ingredientes: [], pasos: [], observaciones: [], fotos: [] };
  const ingredientes: RecetaEntrada["ingredientes"] = [];
  for (const f of b.ingredientes) {
    if (vacio(f.nombre) && vacio(f.cantidad) && vacio(f.nota)) continue;
    if (vacio(f.nombre)) errores[campoDeFila("ingredientes", f.clave, "nombre")] = "nombre_vacio";
    const cantidad = parsearCantidad(f.cantidad);
    if (!cantidad.ok) errores[campoDeFila("ingredientes", f.clave, "cantidad")] = cantidad.error;
    claves.ingredientes.push(f.clave);
    ingredientes.push({
      ...(f.id ? { id: f.id } : {}),
      nombre: f.nombre.trim(),
      cantidad: cantidad.ok ? cantidad.cantidad : null,
      unidad: opcional(f.unidad),
      nota: opcional(f.nota),
    });
  }

  const textos = (lista: "pasos" | "observaciones") =>
    b[lista]
      .filter((f) => !vacio(f.texto))
      .map((f) => {
        claves[lista].push(f.clave);
        return { ...(f.id ? { id: f.id } : {}), texto: f.texto.trim() };
      });
  const pasos = textos("pasos");
  const observaciones = textos("observaciones");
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
    const clave = lista && m?.[2] !== undefined ? claves[lista][Number(m[2])] : undefined;
    if (lista && clave && m?.[3]) r[campoDeFila(lista, clave, m[3])] = e.codigo;
    else if (["nombre", "porcionesBase", "tags", "fotos"].includes(e.campo)) r[e.campo] = e.codigo;
    else r.general = e.codigo;
  }
  return r;
}

export type Accion =
  | { tipo: "campo"; campo: "nombre" | "porciones"; valor: string }
  | { tipo: "ingrediente"; clave: string; cambios: Partial<Omit<FilaIngrediente, "clave" | "id">> }
  | { tipo: "texto"; lista: "pasos" | "observaciones"; clave: string; texto: string }
  | { tipo: "agregar"; lista: Exclude<Lista, "fotos"> }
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
      return { ...b, ingredientes: b.ingredientes.map((f) => (f.clave === a.clave ? { ...f, ...a.cambios } : f)) };
    case "texto":
      return { ...b, [a.lista]: b[a.lista].map((f) => (f.clave === a.clave ? { ...f, texto: a.texto } : f)) };
    case "agregar":
      if (a.lista === "ingredientes") return { ...b, ingredientes: [...b.ingredientes, filaIngredienteVacia()] };
      return { ...b, [a.lista]: [...b[a.lista], filaTextoVacia()] };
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
        default:
          return { ...b, [a.lista]: b[a.lista].filter((f) => f.clave !== a.clave) };
      }
    case "mover":
      switch (a.lista) {
        case "ingredientes":
          return { ...b, ingredientes: mover(b.ingredientes, a.clave, a.delta) };
        case "fotos":
          return { ...b, fotos: mover(b.fotos, a.clave, a.delta) };
        default:
          return { ...b, [a.lista]: mover(b[a.lista], a.clave, a.delta) };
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
