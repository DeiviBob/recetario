// Búsqueda pública (ARQUITECTURA §6). Las consultas ya llegan demoradas (250 ms).
import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { api, ErrorDeApi, type ListaUsuarios, type PaginaBusqueda } from "../../api/cliente";

/** Largo mínimo de una búsqueda (el backend responde 422 con menos). */
export const Q_MIN = 2;

export const CLAVES_BUSQUEDA = {
  recetas: (q: string, pagina: number) => ["busqueda", "recetas", q, pagina] as const,
  usuarios: (q: string) => ["busqueda", "usuarios", q] as const,
};

const reintentar = (intentos: number, error: unknown) =>
  !(error instanceof ErrorDeApi && error.status < 500) && intentos < 1;

export function useBuscarRecetas(q: string, pagina: number) {
  const texto = q.trim();
  return useQuery({
    queryKey: CLAVES_BUSQUEDA.recetas(texto, pagina),
    queryFn: async (): Promise<PaginaBusqueda> => {
      const { data, error, response } = await api.GET("/buscar/recetas", { params: { query: { q: texto, pagina } } });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    enabled: texto.length >= Q_MIN,
    placeholderData: keepPreviousData,
    staleTime: 30_000,
    retry: reintentar,
  });
}

export function useBuscarUsuarios(q: string) {
  const texto = q.trim();
  return useQuery({
    queryKey: CLAVES_BUSQUEDA.usuarios(texto),
    queryFn: async (): Promise<ListaUsuarios> => {
      const { data, error, response } = await api.GET("/buscar/usuarios", { params: { query: { q: texto } } });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    enabled: texto.replace(/^@/, "").length >= Q_MIN,
    placeholderData: keepPreviousData,
    staleTime: 30_000,
    retry: reintentar,
  });
}
