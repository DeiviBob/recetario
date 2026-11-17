// Hooks de datos de recetas. Estado de servidor solo en TanStack Query.
import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  api,
  ErrorDeApi,
  type MediaSubida,
  type PaginaRecetas,
  type PaginaUsadaEn,
  type Receta,
  type RecetaEntrada,
  type Referenciable,
  type Visibilidad,
} from "../../api/cliente";

export const CLAVES = {
  todas: ["recetas"] as const,
  mias: ["recetas", "mias"] as const,
  miasFiltradas: (filtro: FiltroMisRecetas) => ["recetas", "mias", filtro.q ?? "", filtro.tag ?? ""] as const,
  detalle: (id: string) => ["recetas", "detalle", id] as const,
  tags: (prefijo: string) => ["recetas", "tags", prefijo] as const,
  usadaEn: (id: string) => ["recetas", "usada-en", id] as const,
  referenciables: (q: string, excluir: string | undefined) => ["recetas", "referenciables", q, excluir ?? ""] as const,
};

const POR_PAGINA = 20;

/** Búsqueda en mis recetas: texto (o #tag) o un tag exacto. Vacío = el listado común. */
export interface FiltroMisRecetas {
  q?: string;
  tag?: string;
}

export function useMisRecetas(filtro: FiltroMisRecetas = {}) {
  const q = filtro.q?.trim() ?? "";
  const tag = filtro.tag?.trim() ?? "";
  return useInfiniteQuery({
    queryKey: CLAVES.miasFiltradas({ q, tag }),
    initialPageParam: undefined as string | undefined,
    // Con búsqueda, mientras llega la nueva se sigue viendo la anterior (no parpadea al escribir).
    ...(q || tag ? { placeholderData: keepPreviousData } : {}),
    queryFn: async ({ pageParam }): Promise<PaginaRecetas> => {
      const { data, error, response } = await api.GET("/mis/recetas", {
        params: {
          query: {
            limite: POR_PAGINA,
            ...(q ? { q } : {}),
            ...(tag ? { tag } : {}),
            ...(pageParam ? { cursor: pageParam } : {}),
          },
        },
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

/**
 * Al guardar una receta cambian otras cosas en caché: "Usada en" de las que usa,
 * `referenciasResueltas` de las que la usan (nombre o visibilidad) y mis recetas.
 * Se invalida todo lo de recetas salvo el detalle recién guardado.
 */
function useAlGuardar() {
  const cliente = useQueryClient();
  return (receta: Receta) => {
    cliente.setQueryData(CLAVES.detalle(receta.id), receta);
    const propia = CLAVES.detalle(receta.id);
    void cliente.invalidateQueries({
      queryKey: CLAVES.todas,
      predicate: (q) => !(q.queryKey[1] === propia[1] && q.queryKey[2] === propia[2]),
    });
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
    mutationFn: async ({ visibilidad, version, confirmar = false }: { visibilidad: Visibilidad; version: number; confirmar?: boolean }): Promise<Receta> => {
      const { data, error, response } = await api.PUT("/recetas/{id}/visibilidad", {
        params: { path: { id }, query: confirmar ? { confirmar: true } : {} },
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
    mutationFn: async ({ confirmar }: { confirmar: boolean }) => {
      const { error, response } = await api.DELETE("/recetas/{id}", {
        params: { path: { id }, query: confirmar ? { confirmar: true } : {} },
      });
      if (!response.ok) throw new ErrorDeApi(response.status, error);
    },
    onSuccess: () => {
      cliente.removeQueries({ queryKey: CLAVES.detalle(id) });
      // Las que la usaban ahora la ven "no disponible".
      void cliente.invalidateQueries({ queryKey: CLAVES.todas });
    },
  });
}

/** Guarda una copia privada de la receta `id` (Fase 8). La copia queda en caché como una receta recién creada. */
export function useCopiarReceta(id: string) {
  const alGuardar = useAlGuardar();
  return useMutation({
    mutationFn: async (): Promise<Receta> => {
      const { data, error, response } = await api.POST("/recetas/{id}/copias", { params: { path: { id } } });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    onSuccess: alGuardar,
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

/** "Usada en": recetas que puedo ver que usan esta, por páginas. */
export function useUsadaEn(id: string) {
  return useInfiniteQuery({
    queryKey: CLAVES.usadaEn(id),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }): Promise<PaginaUsadaEn> => {
      const { data, error, response } = await api.GET("/recetas/{id}/usada-en", {
        params: { path: { id }, query: { limite: POR_PAGINA, ...(pageParam ? { cursor: pageParam } : {}) } },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    getNextPageParam: (ultima) => ultima.siguienteCursor ?? undefined,
  });
}

/** Recetas para el autocompletado de `[[` (provisorio hasta la búsqueda). `q` ya viene demorado. */
export function useReferenciables(q: string, excluir: string | undefined, habilitado: boolean) {
  return useQuery({
    queryKey: CLAVES.referenciables(q, excluir),
    queryFn: async (): Promise<Referenciable[]> => {
      const { data, error, response } = await api.GET("/recetas/referenciables", {
        params: { query: { q, ...(excluir ? { excluir } : {}) } },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data.recetas;
    },
    enabled: habilitado,
    staleTime: 30_000,
    placeholderData: keepPreviousData,
  });
}

/** Sube una foto (POST /media, multipart). Queda sin receta hasta que se guarde la receta. */
export function useSubirFoto() {
  return useMutation({
    mutationFn: async (archivo: File): Promise<MediaSubida> => {
      const form = new FormData();
      form.append("archivo", archivo, archivo.name);
      const { data, error, response } = await api.POST("/media", {
        // El contrato tipa el binario como string: el serializador manda el FormData tal cual
        // (sin Content-Type propio, así el navegador pone el boundary).
        body: { archivo: "" },
        bodySerializer: () => form,
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
  });
}
