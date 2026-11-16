import { Link, useNavigate } from "react-router";

import { FormularioCredenciales } from "./FormularioCredenciales";
import { useRegistrar } from "./useAuth";

export const AVISO_SIN_RECUPERACION =
  "Guardá bien tu contraseña: si la olvidás, no se puede recuperar la cuenta.";

export function PaginaRegistro() {
  const registrar = useRegistrar();
  const navegar = useNavigate();

  return (
    <FormularioCredenciales
      titulo="Crear cuenta"
      textoBoton="Crear cuenta"
      textoEnviando="Creando cuenta…"
      modo="nueva"
      enviando={registrar.isPending}
      error={registrar.error}
      onEnviar={(c) => {
        registrar.mutate(c, {
          onSuccess: () => {
            void navegar("/", { replace: true });
          },
        });
      }}
      antesDelBoton={
        <p
          role="note"
          className="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-900"
        >
          {AVISO_SIN_RECUPERACION}
        </p>
      }
      pie={
        <p className="text-sm text-stone-600">
          ¿Ya tenés cuenta?{" "}
          <Link to="/ingresar" className="text-orange-700 underline">
            Ingresá
          </Link>
        </p>
      }
    />
  );
}
