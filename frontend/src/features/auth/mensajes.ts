import { ErrorDeApi } from "../../api/cliente";
import { NICK_LARGO_MAX, NICK_LARGO_MIN } from "../../shared/reglas/nick";
import { CONTRASENA_LARGO_MAX, CONTRASENA_LARGO_MIN } from "./contrasena";

// Mensajes por `codigo` estable del backend (nunca por el texto del error).
const MENSAJES: Record<string, string> = {
  nick_corto: `El nick tiene que tener al menos ${String(NICK_LARGO_MIN)} caracteres.`,
  nick_largo: `El nick puede tener hasta ${String(NICK_LARGO_MAX)} caracteres.`,
  nick_invalido: "Usá solo letras sin tildes, números y guion bajo (_).",
  nick_reservado: "Ese nick está reservado. Elegí otro.",
  nick_tomado: "Ese nick ya está en uso. Elegí otro.",
  contrasena_corta: `La contraseña tiene que tener al menos ${String(CONTRASENA_LARGO_MIN)} caracteres.`,
  contrasena_larga: `La contraseña puede tener hasta ${String(CONTRASENA_LARGO_MAX)} caracteres.`,
  credenciales_invalidas: "Nick o contraseña incorrectos.",
  demasiados_intentos: "Hiciste demasiados intentos. Esperá un rato y probá de nuevo.",
  origen_no_permitido: "No pudimos procesar la solicitud. Recargá la página.",
};

const GENERICO = "No pudimos conectar con el servidor. Probá de nuevo en un rato.";

export function mensajeDe(codigo: string): string {
  return MENSAJES[codigo] ?? GENERICO;
}

export type ErroresFormulario = Partial<Record<"nick" | "contrasena" | "general", string>>;

/** Reparte un error de la API entre los campos del formulario. */
export function erroresDe(error: unknown): ErroresFormulario {
  if (!(error instanceof ErrorDeApi)) return { general: GENERICO };
  if (error.errores.length > 0) {
    const r: ErroresFormulario = {};
    for (const e of error.errores) {
      if (e.campo === "nick" || e.campo === "contrasena") r[e.campo] = mensajeDe(e.codigo);
      else r.general = mensajeDe(e.codigo);
    }
    return r;
  }
  if (error.codigo === "nick_tomado") return { nick: mensajeDe(error.codigo) };
  return { general: mensajeDe(error.codigo) };
}
