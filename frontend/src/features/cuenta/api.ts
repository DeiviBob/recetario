import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";

import { api, ErrorDeApi } from "../../api/cliente";
import { cambiarSesion } from "../auth/useAuth";

export interface EliminacionCuenta {
  contrasena: string;
  /** true = las recetas públicas siguen disponibles como @anonimo (R15). */
  conservarPublicas: boolean;
}

/** A dónde lleva eliminar la cuenta: una página pública (ya no hay sesión). */
export const RUTA_CUENTA_ELIMINADA = "/cuenta/eliminada";

/**
 * DELETE /usuarios/yo (ARQUITECTURA §9). Al terminar no queda sesión: primero se navega a
 * la página pública y recién después se descarta la sesión; al revés, /cuenta (protegida)
 * redirigiría a /ingresar antes de llegar.
 */
export function useEliminarCuenta() {
  const cliente = useQueryClient();
  const navegar = useNavigate();
  return useMutation({
    mutationFn: async (body: EliminacionCuenta) => {
      const { error, response } = await api.DELETE("/usuarios/yo", { body });
      if (!response.ok) throw new ErrorDeApi(response.status, error);
    },
    onSuccess: async () => {
      await navegar(RUTA_CUENTA_ELIMINADA, { replace: true });
      cambiarSesion(cliente, null);
    },
  });
}
