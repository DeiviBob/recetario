import { Link, useNavigate, useSearchParams } from "react-router";

import { FormularioCredenciales } from "./FormularioCredenciales";
import { useIngresar } from "./useAuth";
import { destinoSeguro } from "./volver";

export function PaginaIngreso() {
  const ingresar = useIngresar();
  const navegar = useNavigate();
  const [params] = useSearchParams();

  return (
    <FormularioCredenciales
      titulo="Ingresar"
      textoBoton="Ingresar"
      textoEnviando="Ingresando…"
      modo="actual"
      enviando={ingresar.isPending}
      error={ingresar.error}
      onEnviar={(c) => {
        ingresar.mutate(c, {
          onSuccess: () => {
            void navegar(destinoSeguro(params.get("volver")), { replace: true });
          },
        });
      }}
      pie={
        <p className="text-sm text-stone-600">
          ¿No tenés cuenta?{" "}
          <Link to="/registro" className="text-orange-700 underline">
            Creá una
          </Link>
        </p>
      }
    />
  );
}
