import { ErrorDeApi } from "../../api/cliente";
import { mensajeDe } from "../recetas/mensajes";

// Mensajes de la búsqueda por `codigo`; lo demás, como en recetas.
const MENSAJES: Record<string, string> = {
  busqueda_invalida: "Escribí al menos 2 letras o números.",
  pagina_invalida: "Esa página no existe. Se muestran hasta 10 páginas.",
  demasiados_intentos: "Hiciste muchas búsquedas seguidas. Esperá un minuto y probá de nuevo.",
  tiempo_agotado: "La búsqueda tardó demasiado. Probá con otras palabras.",
};

export function mensajeDeBusqueda(error: unknown): string {
  if (error instanceof ErrorDeApi) return MENSAJES[error.codigo] ?? mensajeDe(error.codigo);
  return mensajeDe("");
}
