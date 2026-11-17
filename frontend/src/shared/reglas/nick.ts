// Validación y normalización del nick (ARQUITECTURA §4). Misma regla que
// backend/internal/usuarios/dominio.go; ambas pasan testdata/compartido/nick.json.

import { largoEnCaracteres } from "./texto";

export const NICK_LARGO_MIN = 3;
export const NICK_LARGO_MAX = 30;

// "recetario" es la cuenta de sistema: existe y puede ingresar, pero no se registra
// (ARQUITECTURA §13.38). Esta regla solo se usa en el registro.
const RESERVADOS = new Set(["anonimo", "admin", "soporte", "api", "yo", "recetario"]);
const PATRON = /^[a-z0-9_]+$/;

export type ErrorNick = "nick_corto" | "nick_largo" | "nick_invalido" | "nick_reservado";

export type ResultadoNick = { ok: true; nick: string } | { ok: false; error: ErrorNick };

export function normalizarNick(entrada: string): ResultadoNick {
  let s = entrada.trim();
  if (s.startsWith("@")) s = s.slice(1);
  s = s.toLowerCase();
  const largo = largoEnCaracteres(s);
  if (largo < NICK_LARGO_MIN) return { ok: false, error: "nick_corto" };
  if (largo > NICK_LARGO_MAX) return { ok: false, error: "nick_largo" };
  if (!PATRON.test(s)) return { ok: false, error: "nick_invalido" };
  if (RESERVADOS.has(s)) return { ok: false, error: "nick_reservado" };
  return { ok: true, nick: s };
}

/** El nick como se ve en la app. */
export function mostrarNick(nick: string): string {
  return `@${nick}`;
}
