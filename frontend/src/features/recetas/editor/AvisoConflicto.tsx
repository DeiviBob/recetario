import { claseBotonPrimario, claseBotonSecundario } from "../../../shared/ui/estilos";

interface Props {
  ocupado: boolean;
  onRecargar: () => void;
  onGuardarIgual: () => void;
}

/** 409 conflicto_version: otro dispositivo guardó antes. Sin merge automático. */
export function AvisoConflicto({ ocupado, onRecargar, onGuardarIgual }: Props) {
  return (
    <div role="alertdialog" aria-labelledby="conflicto-titulo" aria-describedby="conflicto-texto"
      className="space-y-3 rounded-md border border-amber-300 bg-amber-50 p-4">
      <h2 id="conflicto-titulo" className="font-semibold text-amber-900">
        Otro dispositivo guardó cambios en esta receta
      </h2>
      <p id="conflicto-texto" className="text-sm text-amber-900">
        Mientras editabas, la receta se guardó desde otro lado. Podés recargarla para ver esa versión
        (<strong>perdés los cambios que hiciste acá</strong>) o guardar igual tu versión, que reemplaza la otra.
      </p>
      <div className="flex flex-wrap gap-2">
        <button type="button" onClick={onRecargar} disabled={ocupado} className={claseBotonSecundario}>
          Recargar (perder mis cambios)
        </button>
        <button type="button" onClick={onGuardarIgual} disabled={ocupado} className={claseBotonPrimario}>
          Guardar igual
        </button>
      </div>
    </div>
  );
}
