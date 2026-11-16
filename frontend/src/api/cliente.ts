import createClient from "openapi-fetch";

import type { components, paths } from "./schema.gen";

/** Cliente tipado de la API. Los tipos salen de api/openapi.yaml (`make gen`). */
export const api = createClient<paths>({
  // URL absoluta: el Request de Node (tests) no acepta rutas relativas.
  baseUrl: new URL("/api/v1", window.location.origin).href,
  // fetch se resuelve en cada llamada (no al importar) para poder interceptarlo en tests.
  fetch: (request) => globalThis.fetch(request),
});

export type Problema = components["schemas"]["Problema"];
export type ErrorCampo = components["schemas"]["ErrorCampo"];
export type Usuario = components["schemas"]["Usuario"];

/** Error con el problem+json del backend. El front decide el mensaje por `codigo`. */
export class ErrorDeApi extends Error {
  readonly status: number;
  readonly codigo: string;
  /** Errores por campo de un 422. */
  readonly errores: ErrorCampo[];

  constructor(status: number, problema: Partial<Problema> | undefined) {
    const codigo = problema?.codigo ?? "error_desconocido";
    super(codigo);
    this.name = "ErrorDeApi";
    this.status = status;
    this.codigo = codigo;
    this.errores = problema?.errores ?? [];
  }
}
