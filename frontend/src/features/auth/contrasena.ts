// Política de contraseña (ARQUITECTURA §4). El backend es quien decide; acá
// solo se valida antes de enviar para dar el aviso enseguida.

import { largoEnCaracteres } from "../../shared/reglas/texto";

export const CONTRASENA_LARGO_MIN = 8;
export const CONTRASENA_LARGO_MAX = 128;

export type ErrorContrasena = "contrasena_corta" | "contrasena_larga";

/** Cuenta caracteres después de NFC, igual que el backend. */
export function validarContrasena(contrasena: string): ErrorContrasena | null {
  const largo = largoEnCaracteres(contrasena.normalize("NFC"));
  if (largo < CONTRASENA_LARGO_MIN) return "contrasena_corta";
  if (largo > CONTRASENA_LARGO_MAX) return "contrasena_larga";
  return null;
}
