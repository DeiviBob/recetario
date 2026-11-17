import { Link, useLocation, useNavigate } from "react-router";

import { claseBotonSecundario } from "../../shared/ui/estilos";
import { useYo } from "../auth/useYo";
import { useCopiarReceta } from "./api";
import { mensajeDeErrorOCampo } from "./mensajes";

/**
 * "Guardar una copia" en el detalle de una receta pública ajena (Fase 8). La copia es
 * privada y mía; al guardarla se abre. Sin sesión, un enlace para ingresar y volver.
 */
export function GuardarCopia({ recetaId }: { recetaId: string }) {
  const yo = useYo();
  const ubicacion = useLocation();
  const navegar = useNavigate();
  const copiar = useCopiarReceta(recetaId);
  if (yo.isPending || yo.isError) return null;
  if (!yo.data) {
    const volver = encodeURIComponent(ubicacion.pathname + ubicacion.search);
    return (
      <Link to={`/ingresar?volver=${volver}`} className="text-sm text-orange-700 underline">
        Ingresá para guardar una copia
      </Link>
    );
  }
  return (
    <div className="space-y-1">
      <button type="button" className={claseBotonSecundario} disabled={copiar.isPending}
        onClick={() => {
          copiar.mutate(undefined, {
            onSuccess: (copia) => {
              void navegar(`/recetas/${copia.id}`);
            },
          });
        }}>
        {copiar.isPending ? "Guardando la copia…" : "Guardar una copia"}
      </button>
      {copiar.error && (
        <p role="alert" className="text-sm text-red-700">
          {mensajeDeErrorOCampo(copiar.error)}
        </p>
      )}
    </div>
  );
}
