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
export type Receta = components["schemas"]["Receta"];
export type IngredienteApi = components["schemas"]["Ingrediente"];
export type RecetaEntrada = components["schemas"]["RecetaEntrada"];
export type ResumenReceta = components["schemas"]["ResumenReceta"];
export type PaginaRecetas = components["schemas"]["PaginaRecetas"];
export type Visibilidad = components["schemas"]["Visibilidad"];
export type Aviso = components["schemas"]["Aviso"];
export type RecetaEnlace = components["schemas"]["RecetaEnlace"];
export type ReferenciaResuelta = components["schemas"]["ReferenciaResuelta"];
export type PaginaUsadaEn = components["schemas"]["PaginaUsadaEn"];
export type Referenciable = components["schemas"]["Referenciable"];
export type MediaSubida = components["schemas"]["MediaSubida"];
export type PaginaBusqueda = components["schemas"]["PaginaBusqueda"];
export type ResultadoReceta = components["schemas"]["ResultadoReceta"];
export type ListaUsuarios = components["schemas"]["ListaUsuarios"];
export type Coleccion = components["schemas"]["Coleccion"];
export type PaginaColecciones = components["schemas"]["PaginaColecciones"];
export type ItemColeccion = components["schemas"]["ItemColeccion"];
export type PaginaItemsColeccion = components["schemas"]["PaginaItemsColeccion"];
export type PerfilPublico = components["schemas"]["PerfilPublico"];

/** Error con el problem+json del backend. El front decide el mensaje por `codigo`. */
export class ErrorDeApi extends Error {
  readonly status: number;
  readonly codigo: string;
  /** Errores por campo de un 422. */
  readonly errores: ErrorCampo[];
  /** Datos extra según el código (ej. `versionActual` en `conflicto_version`). */
  readonly detalle: Record<string, unknown>;

  constructor(status: number, problema: Partial<Problema> | undefined) {
    const codigo = problema?.codigo ?? "error_desconocido";
    super(codigo);
    this.name = "ErrorDeApi";
    this.status = status;
    this.codigo = codigo;
    this.errores = problema?.errores ?? [];
    this.detalle = problema?.detalle ?? {};
  }
}
