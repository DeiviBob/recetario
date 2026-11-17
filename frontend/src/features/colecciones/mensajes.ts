import { ErrorDeApi } from "../../api/cliente";
import { GENERICO } from "../recetas/mensajes";
import { COLECCIONES_MAX, DESCRIPCION_COLECCION_MAX, NOMBRE_COLECCION_MAX, RECETAS_POR_COLECCION_MAX } from "./api";

// Mensajes de colecciones por `codigo` (y campo, cuando el mismo código significa cosas distintas).
const MENSAJES: Record<string, string> = {
  nombre_vacio: "Escribí un nombre.",
  no_encontrado: "Esta colección no existe o no está disponible.",
  sin_permiso: "Esta colección no es tuya.",
  conflicto_version: "Otro dispositivo guardó cambios en esta colección.",
  no_autenticado: "Tu sesión venció. Ingresá de nuevo.",
  receta_invalida: "Esta receta ya no está disponible.",
  visibilidad_invalida: "No pudimos cambiar la visibilidad.",
  origen_no_permitido: "No pudimos procesar la solicitud. Recargá la página.",
};

const POR_CAMPO: Record<string, string> = {
  "nombre:muy_largo": `El nombre puede tener hasta ${String(NOMBRE_COLECCION_MAX)} caracteres.`,
  "descripcion:muy_largo": `La descripción puede tener hasta ${String(DESCRIPCION_COLECCION_MAX)} caracteres.`,
  "recetas:demasiados_elementos": `Una colección puede tener hasta ${String(RECETAS_POR_COLECCION_MAX)} recetas.`,
  "colecciones:demasiados_elementos": `Podés tener hasta ${String(COLECCIONES_MAX)} colecciones.`,
};

export function mensajeDeColeccion(error: unknown): string {
  if (!(error instanceof ErrorDeApi)) return GENERICO;
  const campo = error.errores[0];
  if (campo) return POR_CAMPO[`${campo.campo}:${campo.codigo}`] ?? MENSAJES[campo.codigo] ?? GENERICO;
  return MENSAJES[error.codigo] ?? GENERICO;
}
