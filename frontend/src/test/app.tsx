// Helpers de tests de pantallas: renderiza las rutas reales de la app en
// memoria y responde la API con un fetch falso por "MÉTODO /ruta".
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { vi } from "vitest";

import { rutas } from "../app/router";

export interface RespuestaFalsa {
  status: number;
  cuerpo?: unknown;
}

export type Respuestas = Record<
  string,
  RespuestaFalsa | ((req: Request) => RespuestaFalsa | Promise<RespuestaFalsa>)
>;

export interface Llamada {
  clave: string;
  cuerpo: unknown;
}

/** Reemplaza fetch. Las claves son "GET /auth/yo", "POST /auth/ingreso", etc. */
export function apiFalsa(respuestas: Respuestas) {
  const llamadas: Llamada[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation(async (entrada) => {
    const req = entrada instanceof Request ? entrada : new Request(entrada);
    const ruta = new URL(req.url).pathname.replace(/^\/api\/v1/, "");
    const clave = `${req.method} ${ruta}`;
    const texto = await req.text();
    llamadas.push({ clave, cuerpo: texto ? (JSON.parse(texto) as unknown) : undefined });
    const r = respuestas[clave];
    if (r === undefined) throw new Error(`fetch no esperado: ${clave}`);
    const { status, cuerpo } = typeof r === "function" ? await r(req) : r;
    const esProblema = status >= 400;
    return new Response(cuerpo === undefined ? null : JSON.stringify(cuerpo), {
      status,
      headers: { "Content-Type": esProblema ? "application/problem+json" : "application/json" },
    });
  });
  return llamadas;
}

export function problema(status: number, codigo: string, errores?: { campo: string; codigo: string }[]) {
  return { status, cuerpo: { type: "about:blank", title: codigo, status, codigo, errores } };
}

export const SIN_SESION = problema(401, "no_autenticado");

export function renderizarApp(ruta: string) {
  const cliente = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  const router = createMemoryRouter(rutas, { initialEntries: [ruta] });
  render(
    <QueryClientProvider client={cliente}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { router, cliente };
}
