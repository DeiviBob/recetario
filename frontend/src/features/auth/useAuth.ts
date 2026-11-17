import { type QueryClient, useMutation, useQueryClient } from "@tanstack/react-query";

import { api, ErrorDeApi, type Usuario } from "../../api/cliente";
import { CLAVE_YO } from "./useYo";

/**
 * Al cambiar de sesión se descarta todo lo de la cuenta anterior, salvo la
 * query de la sesión: esa se actualiza en el lugar para que los componentes
 * montados (el menú) la sigan viendo. `clear()` los dejaría colgados.
 */
export function cambiarSesion(cliente: QueryClient, usuario: Usuario | null) {
  cliente.removeQueries({ predicate: (q) => q.queryKey[0] !== CLAVE_YO[0] });
  cliente.setQueryData(CLAVE_YO, usuario);
}

export interface Credenciales {
  nick: string;
  contrasena: string;
}

export function useRegistrar() {
  const cliente = useQueryClient();
  return useMutation({
    mutationFn: async (body: Credenciales): Promise<Usuario> => {
      const { data, error, response } = await api.POST("/auth/registro", { body });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    onSuccess: (usuario) => {
      cambiarSesion(cliente, usuario);
    },
  });
}

export function useIngresar() {
  const cliente = useQueryClient();
  return useMutation({
    mutationFn: async (body: Credenciales): Promise<Usuario> => {
      const { data, error, response } = await api.POST("/auth/ingreso", { body });
      if (data === undefined) throw new ErrorDeApi(response.status, error);
      return data;
    },
    onSuccess: (usuario) => {
      cambiarSesion(cliente, usuario);
    },
  });
}

export function useSalir() {
  const cliente = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { response } = await api.POST("/auth/salida");
      if (!response.ok) throw new ErrorDeApi(response.status, undefined);
    },
    onSuccess: () => {
      cambiarSesion(cliente, null);
    },
  });
}
