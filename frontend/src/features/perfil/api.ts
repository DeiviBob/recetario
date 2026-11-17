import { useInfiniteQuery, useQuery } from "@tanstack/react-query";

import { api, ErrorDeApi, type PaginaRecetas, type PerfilPublico } from "../../api/cliente";

export const CLAVES_PERFIL = {
  perfil: (nick: string) => ["perfil", nick] as const,
  recetas: (nick: string) => ["perfil", nick, "recetas"] as const,
};

const POR_PAGINA = 20;
const sinReintentoEn4xx = (intentos: number, error: unknown) =>
  !(error instanceof ErrorDeApi && error.status < 500) && intentos < 2;

export function usePerfil(nick: string) {
  return useQuery({
    queryKey: CLAVES_PERFIL.perfil(nick),
    queryFn: async (): Promise<PerfilPublico> => {
      const { data, error, response } = await api.GET("/usuarios/{nick}", { params: { path: { nick } } });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    retry: sinReintentoEn4xx,
  });
}

export function useRecetasDeUsuario(nick: string, habilitada: boolean) {
  return useInfiniteQuery({
    queryKey: CLAVES_PERFIL.recetas(nick),
    enabled: habilitada,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }): Promise<PaginaRecetas> => {
      const { data, error, response } = await api.GET("/usuarios/{nick}/recetas", {
        params: { path: { nick }, query: { limite: POR_PAGINA, ...(pageParam ? { cursor: pageParam } : {}) } },
      });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    getNextPageParam: (ultima) => ultima.siguienteCursor ?? undefined,
    retry: sinReintentoEn4xx,
  });
}
