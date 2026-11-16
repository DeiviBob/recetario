import { useQuery } from "@tanstack/react-query";

import { api, ErrorDeApi, type Usuario } from "../../api/cliente";

export const CLAVE_YO = ["auth", "yo"] as const;

/** Usuario de la sesión actual, o `null` si no hay sesión. */
export function useYo() {
  return useQuery({
    queryKey: CLAVE_YO,
    queryFn: async (): Promise<Usuario | null> => {
      const { data, error, response } = await api.GET("/auth/yo");
      if (response.status === 401) return null;
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    retry: false,
    staleTime: Infinity,
  });
}
