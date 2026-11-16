import { useQuery } from "@tanstack/react-query";

import { api, ErrorDeApi } from "../../api/cliente";

export function useSalud() {
  return useQuery({
    queryKey: ["salud"],
    queryFn: async () => {
      const { data, error, response } = await api.GET("/salud");
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    retry: false,
  });
}
