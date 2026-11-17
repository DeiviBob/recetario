import { ErrorDeApi } from "../../api/cliente";

/** Si no se pudo (503 tiempo_agotado, error de red, 500): no cambió nada, se puede reintentar. */
export const NO_SE_PUDO = "No pudimos eliminar tu cuenta, probá de nuevo.";

const MENSAJES: Record<string, string> = {
  contrasena_incorrecta: "La contraseña no es correcta.",
  cuenta_sistema: "Esta es una cuenta oficial: no se puede eliminar.",
  demasiados_intentos: "Hiciste muchos intentos. Esperá un rato y probá de nuevo.",
  no_autenticado: "Tu sesión venció. Ingresá de nuevo.",
  origen_no_permitido: "No pudimos procesar la solicitud. Recargá la página.",
};

export function mensajeDeCuenta(error: unknown): string {
  return error instanceof ErrorDeApi ? (MENSAJES[error.codigo] ?? NO_SE_PUDO) : NO_SE_PUDO;
}

export function esContrasenaIncorrecta(error: unknown): boolean {
  return error instanceof ErrorDeApi && error.codigo === "contrasena_incorrecta";
}
