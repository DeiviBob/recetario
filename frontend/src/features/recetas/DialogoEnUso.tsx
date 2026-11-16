import { Link } from "react-router";

import { claseBotonPrimario, claseBotonSecundario } from "../../shared/ui/estilos";
import { TOPE_EN_USO, type DetalleEnUso } from "./enUso";

interface Props {
  accion: "borrar" | "privada";
  nombre: string;
  detalle: DetalleEnUso;
  ocupado: boolean;
  onConfirmar: () => void;
  onCancelar: () => void;
}

const TEXTOS = {
  borrar: {
    explicacion: "Si la borrás, en esas recetas va a aparecer como «receta no disponible».",
    confirmar: "Borrar igual",
  },
  privada: {
    explicacion: "Si la hacés privada, dejarán de verla: en las recetas de otras personas va a aparecer como «receta no disponible».",
    confirmar: "Hacerla privada igual",
  },
};

/** Confirmación cuando otras recetas usan esta (R7 al borrar; también al pasar a privada). */
export function DialogoEnUso({ accion, nombre, detalle, ocupado, onConfirmar, onCancelar }: Props) {
  const textos = TEXTOS[accion];
  const sinListar = detalle.visibles - detalle.usadaEn.length;
  // El backend cuenta hasta el tope: una cuenta que llegó ahí (con masDe) es "más de".
  const visiblesMasDe = detalle.masDe && detalle.visibles >= TOPE_EN_USO;
  const ocultasMasDe = detalle.masDe && detalle.ocultas >= TOPE_EN_USO;
  return (
    <div className="fixed inset-0 z-10 flex items-center justify-center bg-stone-900/40 p-4">
      <div role="alertdialog" aria-modal="true" aria-labelledby="en-uso-titulo" aria-describedby="en-uso-texto"
        className="w-full max-w-md space-y-4 rounded-lg bg-white p-5 shadow-lg"
        onKeyDown={(e) => {
          if (e.key === "Escape") onCancelar();
        }}>
        <h2 id="en-uso-titulo" className="font-semibold">
          «{nombre}» se usa en otras recetas
        </h2>
        <p id="en-uso-texto" className="text-sm text-stone-700">
          {textos.explicacion}
        </p>
        {detalle.usadaEn.length > 0 && (
          <ul aria-label="Recetas que la usan" className="max-h-48 list-disc space-y-1 overflow-y-auto pl-6 text-sm">
            {detalle.usadaEn.map((r) => (
              <li key={r.id}>
                <Link to={`/recetas/${r.id}`} className="underline hover:text-orange-700">
                  {r.nombre}
                </Link>
              </li>
            ))}
          </ul>
        )}
        {sinListar > 0 && (
          <p className="text-sm text-stone-500">{visiblesMasDe ? `Y más de ${String(sinListar)} más.` : `Y ${String(sinListar)} más.`}</p>
        )}
        {detalle.ocultas > 0 && (
          <p className="text-sm text-stone-500">
            {detalle.ocultas === 1
              ? "También la usa 1 receta que no podés ver."
              : `También la usan ${ocultasMasDe ? "más de " : ""}${String(detalle.ocultas)} recetas que no podés ver.`}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <button type="button" className={claseBotonSecundario} autoFocus onClick={onCancelar}>
            Cancelar
          </button>
          <button type="button" className={`${claseBotonPrimario} bg-red-700 hover:bg-red-800`} disabled={ocupado}
            onClick={onConfirmar}>
            {textos.confirmar}
          </button>
        </div>
      </div>
    </div>
  );
}
