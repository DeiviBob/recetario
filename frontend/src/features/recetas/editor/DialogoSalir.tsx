import type { Blocker } from "react-router";

import { claseBotonPrimario, claseBotonSecundario } from "../../../shared/ui/estilos";

/** Se muestra cuando useBlocker frenó una navegación con cambios sin guardar. */
export function DialogoSalir({ blocker }: { blocker: Blocker }) {
  if (blocker.state !== "blocked") return null;
  return (
    <div className="fixed inset-0 z-30 flex items-center justify-center bg-stone-900/40 p-4">
      <div role="alertdialog" aria-modal="true" aria-labelledby="salir-titulo"
        className="w-full max-w-sm space-y-4 rounded-lg bg-white p-5 shadow-lg">
        <h2 id="salir-titulo" className="font-semibold">
          Tenés cambios sin guardar. ¿Salir igual?
        </h2>
        <div className="flex justify-end gap-2">
          <button type="button" className={claseBotonSecundario} autoFocus
            onClick={() => { blocker.reset(); }}>
            Seguir editando
          </button>
          <button type="button" className={claseBotonPrimario}
            onClick={() => { blocker.proceed(); }}>
            Salir sin guardar
          </button>
        </div>
      </div>
    </div>
  );
}
