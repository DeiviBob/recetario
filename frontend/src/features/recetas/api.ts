// Hooks de datos de recetas. Estado de servidor solo en TanStack Query.
import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, ErrorDeApi, type PaginaRecetas, type Receta, type RecetaEntrada, type Visibilidad } from "../../api/cliente";

export const CLAVES = {
  todas: ["recetas"] as const,
  mias: ["recetas", "mias"] as const,
  detalle: (id: string) => ["recetas", "detalle", id] as const,
  tags: (prefijo: string) => ["recetas", "tags", prefijo] as const,
};

const POR_PAGINA = 20;

export function useMisRecetas() {
  return useInfiniteQuery({
    queryKey: CLAVES.mias,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }): Promise<PaginaRecetas> => {
      const { data, error, response } = await api.GET("/mis/recetas", {
        params: { query: { limite: POR_PAGINA, ...(pageParam ? { cursor: pageParam } : {}) } },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    getNextPageParam: (ultima) => ultima.siguienteCursor ?? undefined,
  });
}

async function obtenerReceta(id: string): Promise<Receta> {
  const { data, error, response } = await api.GET("/recetas/{id}", { params: { path: { id } } });
  if (data === undefined) throw new ErrorDeApi(response.status, error);
  return data;
}

/** La receta tal como está guardada (sin `?porciones`: el escalado se hace en pantalla). */
export function useReceta(id: string) {
  return useQuery({
    queryKey: CLAVES.detalle(id),
    queryFn: () => obtenerReceta(id),
    retry: (intentos, error) => !(error instanceof ErrorDeApi && error.status < 500) && intentos < 2,
  });
}

function useAlGuardar() {
  const cliente = useQueryClient();
  return (receta: Receta) => {
    cliente.setQueryData(CLAVES.detalle(receta.id), receta);
    void cliente.invalidateQueries({ queryKey: CLAVES.mias });
  };
}

export function useCrearReceta() {
  const alGuardar = useAlGuardar();
  return useMutation({
    mutationFn: async (body: RecetaEntrada): Promise<Receta> => {
      const { data, error, response } = await api.POST("/recetas", { body });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    onSuccess: alGuardar,
  });
}

export function useActualizarReceta(id: string) {
  const alGuardar = useAlGuardar();
  return useMutation({
    mutationFn: async ({ entrada, version }: { entrada: RecetaEntrada; version: number }): Promise<Receta> => {
      const { data, error, response } = await api.PUT("/recetas/{id}", {
        params: { path: { id } },
        body: { ...entrada, version },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    onSuccess: alGuardar,
  });
}

export function useCambiarVisibilidad(id: string) {
  const alGuardar = useAlGuardar();
  return useMutation({
    mutationFn: async ({ visibilidad, version }: { visibilidad: Visibilidad; version: number }): Promise<Receta> => {
      const { data, error, response } = await api.PUT("/recetas/{id}/visibilidad", {
        params: { path: { id } },
        body: { visibilidad, version },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    onSuccess: alGuardar,
  });
}

export function useEliminarReceta(id: string) {
  const cliente = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { error, response } = await api.DELETE("/recetas/{id}", { params: { path: { id } } });
      if (!response.ok) throw new ErrorDeApi(response.status, error);
    },
    onSuccess: () => {
      cliente.removeQueries({ queryKey: CLAVES.detalle(id) });
      void cliente.invalidateQueries({ queryKey: CLAVES.mias });
    },
  });
}

/** Tags que ya usé que empiezan con `prefijo` (ya demorado por quien llama). */
export function useMisTags(prefijo: string, habilitado: boolean) {
  return useQuery({
    queryKey: CLAVES.tags(prefijo),
    queryFn: async (): Promise<string[]> => {
      const { data, error, response } = await api.GET("/mis/tags", { params: { query: { prefijo } } });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data.tags;
    },
    enabled: habilitado,
    staleTime: 30_000,
    placeholderData: keepPreviousData,
  });
}
