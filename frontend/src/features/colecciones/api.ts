// Hooks de datos de colecciones. Estado de servidor solo en TanStack Query.
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  api,
  ErrorDeApi,
  type Coleccion,
  type PaginaColecciones,
  type PaginaItemsColeccion,
  type Visibilidad,
} from "../../api/cliente";

export const CLAVES_COLECCIONES = {
  todas: ["colecciones"] as const,
  mias: ["colecciones", "mias"] as const,
  paraReceta: (recetaId: string) => ["colecciones", "para-receta", recetaId] as const,
  detalle: (id: string) => ["colecciones", "detalle", id] as const,
  items: (id: string) => ["colecciones", "items", id] as const,
  deUsuario: (nick: string) => ["colecciones", "usuario", nick] as const,
};

/** Tope de colecciones por usuario (ARQUITECTURA §7): con este límite entran todas en una página. */
export const COLECCIONES_MAX = 100;
export const RECETAS_POR_COLECCION_MAX = 500;
export const NOMBRE_COLECCION_MAX = 100;
export const DESCRIPCION_COLECCION_MAX = 1000;

const POR_PAGINA = 20;

const sinReintentoEn4xx = (intentos: number, error: unknown) =>
  !(error instanceof ErrorDeApi && error.status < 500) && intentos < 2;

export function useMisColecciones() {
  return useInfiniteQuery({
    queryKey: CLAVES_COLECCIONES.mias,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }): Promise<PaginaColecciones> => {
      const { data, error, response } = await api.GET("/mis/colecciones", {
        params: { query: { limite: POR_PAGINA, ...(pageParam ? { cursor: pageParam } : {}) } },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    getNextPageParam: (ultima) => ultima.siguienteCursor ?? undefined,
  });
}

/** Todas mis colecciones (hasta el tope) con `contieneReceta` para el diálogo "Agregar a colección". */
export function useColeccionesParaReceta(recetaId: string, habilitada: boolean) {
  return useQuery({
    queryKey: CLAVES_COLECCIONES.paraReceta(recetaId),
    enabled: habilitada,
    queryFn: async (): Promise<Coleccion[]> => {
      const { data, error, response } = await api.GET("/mis/colecciones", {
        params: { query: { receta: recetaId, limite: COLECCIONES_MAX } },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data.colecciones;
    },
    retry: sinReintentoEn4xx,
  });
}

export function useColeccion(id: string) {
  return useQuery({
    queryKey: CLAVES_COLECCIONES.detalle(id),
    queryFn: async (): Promise<Coleccion> => {
      const { data, error, response } = await api.GET("/colecciones/{id}", { params: { path: { id } } });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    retry: sinReintentoEn4xx,
  });
}

export function useItemsColeccion(id: string, habilitada = true) {
  return useInfiniteQuery({
    queryKey: CLAVES_COLECCIONES.items(id),
    enabled: habilitada,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }): Promise<PaginaItemsColeccion> => {
      const { data, error, response } = await api.GET("/colecciones/{id}/recetas", {
        params: { path: { id }, query: { limite: POR_PAGINA, ...(pageParam ? { cursor: pageParam } : {}) } },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    getNextPageParam: (ultima) => ultima.siguienteCursor ?? undefined,
    retry: sinReintentoEn4xx,
  });
}

function useInvalidarColecciones() {
  const cliente = useQueryClient();
  return () => cliente.invalidateQueries({ queryKey: CLAVES_COLECCIONES.todas });
}

export function useCrearColeccion() {
  const invalidar = useInvalidarColecciones();
  return useMutation({
    mutationFn: async (body: { nombre: string; descripcion?: string | null }): Promise<Coleccion> => {
      const { data, error, response } = await api.POST("/colecciones", { body });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    onSuccess: () => invalidar(),
  });
}

export interface CambiosColeccion {
  nombre: string;
  descripcion: string | null;
  visibilidad: Visibilidad;
  version: number;
}

export function useActualizarColeccion(id: string) {
  const cliente = useQueryClient();
  const invalidar = useInvalidarColecciones();
  return useMutation({
    mutationFn: async (body: CambiosColeccion): Promise<Coleccion> => {
      const { data, error, response } = await api.PUT("/colecciones/{id}", { params: { path: { id } }, body });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    onSuccess: (c) => {
      cliente.setQueryData(CLAVES_COLECCIONES.detalle(id), c);
      void invalidar();
    },
  });
}

export function useEliminarColeccion(id: string) {
  const cliente = useQueryClient();
  const invalidar = useInvalidarColecciones();
  return useMutation({
    mutationFn: async (): Promise<void> => {
      const { error, response } = await api.DELETE("/colecciones/{id}", { params: { path: { id } } });
      if (!response.ok) throw new ErrorDeApi(response.status, error);
    },
    onSuccess: () => {
      cliente.removeQueries({ queryKey: CLAVES_COLECCIONES.detalle(id) });
      cliente.removeQueries({ queryKey: CLAVES_COLECCIONES.items(id) });
      void invalidar();
    },
  });
}

/** Agrega (o quita) una receta de una colección. No invalida: quien la usa decide cuándo. */
export function useAgregarOQuitar() {
  return useMutation({
    mutationFn: async ({ coleccionId, recetaId, agregar }: { coleccionId: string; recetaId: string; agregar: boolean }) => {
      if (agregar) {
        const { error, response } = await api.POST("/colecciones/{id}/recetas", {
          params: { path: { id: coleccionId } },
          body: { recetaId },
        });
        if (!response.ok) throw new ErrorDeApi(response.status, error);
        return;
      }
      const { error, response } = await api.DELETE("/colecciones/{id}/recetas/{recetaId}", {
        params: { path: { id: coleccionId, recetaId } },
      });
      if (!response.ok) throw new ErrorDeApi(response.status, error);
    },
  });
}

/**
 * "Nueva colección" del diálogo: la crea (privada) y le agrega la receta, en ese orden y
 * sin invalidar en el medio (un refetch entre las dos la traería sin la receta). Deja la
 * colección nueva primera en la lista del diálogo.
 */
export function useCrearYAgregar(recetaId: string) {
  const cliente = useQueryClient();
  return useMutation({
    mutationFn: async (nombre: string): Promise<Coleccion> => {
      const creada = await api.POST("/colecciones", { body: { nombre } });
      if (creada.data === undefined) throw new ErrorDeApi(creada.response.status, creada.error);
      const { error, response } = await api.POST("/colecciones/{id}/recetas", {
        params: { path: { id: creada.data.id } },
        body: { recetaId },
      });
      if (!response.ok) throw new ErrorDeApi(response.status, error);
      return { ...creada.data, cantidadRecetas: 1, contieneReceta: true };
    },
    onSuccess: async (nueva) => {
      const clave = CLAVES_COLECCIONES.paraReceta(recetaId);
      await cliente.cancelQueries({ queryKey: clave });
      cliente.setQueryData<Coleccion[]>(clave, (lista) => [nueva, ...(lista ?? []).filter((c) => c.id !== nueva.id)]);
    },
  });
}

export function useQuitarDeColeccion(coleccionId: string) {
  const invalidar = useInvalidarColecciones();
  return useMutation({
    mutationFn: async (recetaId: string): Promise<void> => {
      const { error, response } = await api.DELETE("/colecciones/{id}/recetas/{recetaId}", {
        params: { path: { id: coleccionId, recetaId } },
      });
      if (!response.ok) throw new ErrorDeApi(response.status, error);
    },
    onSuccess: () => invalidar(),
  });
}

export function useMoverEnColeccion(coleccionId: string) {
  const cliente = useQueryClient();
  return useMutation({
    mutationFn: async ({ recetaId, posicion }: { recetaId: string; posicion: number }): Promise<void> => {
      const { error, response } = await api.PUT("/colecciones/{id}/orden", {
        params: { path: { id: coleccionId } },
        body: { recetaId, posicion },
      });
      if (!response.ok) throw new ErrorDeApi(response.status, error);
    },
    onSuccess: () => cliente.invalidateQueries({ queryKey: CLAVES_COLECCIONES.items(coleccionId) }),
  });
}

export function useColeccionesDeUsuario(nick: string, habilitada: boolean) {
  return useInfiniteQuery({
    queryKey: CLAVES_COLECCIONES.deUsuario(nick),
    enabled: habilitada,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }): Promise<PaginaColecciones> => {
      const { data, error, response } = await api.GET("/usuarios/{nick}/colecciones", {
        params: { path: { nick }, query: { limite: POR_PAGINA, ...(pageParam ? { cursor: pageParam } : {}) } },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    getNextPageParam: (ultima) => ultima.siguienteCursor ?? undefined,
    retry: sinReintentoEn4xx,
  });
}
