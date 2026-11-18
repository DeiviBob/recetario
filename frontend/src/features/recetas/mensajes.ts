import { ErrorDeApi } from "../../api/cliente";
import { CANTIDAD_MAX } from "../../shared/reglas/cantidad";
import { PORCIONES_MAX } from "../../shared/reglas/escalado";
import { REFERENCIAS_MAX } from "../../shared/reglas/referencias";
import { SECCIONES_MAX } from "../../shared/reglas/secciones";
import { TAG_LARGO_MAX, TAGS_MAX } from "../../shared/reglas/tags";

/** Tope de recetas vigentes por usuario (ARQUITECTURA §5): el backend responde `demasiadas_recetas`. */
export const RECETAS_POR_USUARIO_MAX = 5000;

// Mensajes por `codigo` estable del backend (nunca por el texto del error).
const MENSAJES: Record<string, string> = {
  nombre_vacio: "Escribí un nombre.",
  texto_vacio: "Escribí el texto o quitá esta fila.",
  muy_largo: "Es demasiado largo.",
  demasiados_elementos: "Hay demasiados elementos en esta lista.",
  porciones_invalidas: `Las porciones tienen que ser un número entero de 1 a ${String(PORCIONES_MAX)}.`,
  cantidad_invalida: `Escribí un número mayor que 0 (hasta ${CANTIDAD_MAX.toLocaleString("es-AR")}), como 2, 1,5, ½ o un rango (60-70). Si es "a gusto", dejalo vacío y ponelo en la nota.`,
  rango_invalido: "En un rango, el máximo tiene que ser mayor que el mínimo (ej.: 60-70).",
  demasiadas_secciones: `Podés poner hasta ${String(SECCIONES_MAX)} secciones distintas en cada lista.`,
  id_repetido: "Hay un elemento repetido. Recargá la página.",
  foto_invalida: "Esta foto no se puede usar. Quitala y subila de nuevo.",
  formato_no_soportado: "La foto tiene que ser JPEG, PNG o WebP.",
  archivo_muy_grande: "La foto pesa más de 10 MB.",
  imagen_invalida: "No pudimos leer la imagen. Probá con otra.",
  imagen_muy_grande: "La imagen es demasiado grande (hasta 50 megapíxeles).",
  demasiados_intentos: "Subiste muchas fotos seguidas. Esperá un rato y probá de nuevo.",
  tag_muy_largo: `Cada tag puede tener hasta ${String(TAG_LARGO_MAX)} caracteres.`,
  demasiados_tags: `Podés poner hasta ${String(TAGS_MAX)} tags.`,
  visibilidad_invalida: "No pudimos cambiar la visibilidad.",
  no_encontrado: "Esta receta no existe o no está disponible.",
  sin_permiso: "Esta receta no es tuya.",
  conflicto_version: "Otro dispositivo guardó cambios en esta receta.",
  no_autenticado: "Tu sesión venció. Ingresá de nuevo.",
  origen_no_permitido: "No pudimos procesar la solicitud. Recargá la página.",
  referencia_invalida: "Usa una receta que no existe o que no podés ver. Quitala o elegí otra con [[.",
  referencia_propia: "Una receta no puede usarse a sí misma.",
  demasiadas_referencias: `Podés usar hasta ${String(REFERENCIAS_MAX)} recetas distintas.`,
  receta_en_uso: "Otras recetas usan esta receta.",
  demasiadas_recetas: `Llegaste al máximo de ${RECETAS_POR_USUARIO_MAX.toLocaleString("es-AR")} recetas. Borrá alguna para crear otra.`,
};

export const GENERICO = "No pudimos conectar con el servidor. Probá de nuevo en un rato.";

export function mensajeDe(codigo: string): string {
  return MENSAJES[codigo] ?? GENERICO;
}

export function mensajeDeError(error: unknown): string {
  return error instanceof ErrorDeApi ? mensajeDe(error.codigo) : GENERICO;
}

/** Como mensajeDeError, pero un 422 `validacion` muestra el código de su primer campo (ej. `demasiadas_recetas`). */
export function mensajeDeErrorOCampo(error: unknown): string {
  const campo = error instanceof ErrorDeApi ? error.errores[0] : undefined;
  return campo ? mensajeDe(campo.codigo) : mensajeDeError(error);
}

export function esNoEncontrada(error: unknown): boolean {
  return error instanceof ErrorDeApi && error.status === 404;
}
