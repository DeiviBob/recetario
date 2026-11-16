import { PORCIONES_MAX } from "../../shared/reglas/escalado";
import { claseBotonIcono } from "../../shared/ui/estilos";

interface Props {
  valor: number;
  base: number;
  onCambiar: (n: number) => void;
}

/** − / + instantáneo: el escalado se calcula en el navegador (shared/reglas/escalado). */
export function SelectorPorciones({ valor, base, onCambiar }: Props) {
  return (
    <div className="flex items-center gap-3" role="group" aria-label="Porciones">
      <span className="text-sm font-medium">Porciones</span>
      <button type="button" aria-label="Menos porciones" disabled={valor <= 1} className={`${claseBotonIcono} px-3 py-1.5`}
        onClick={() => { onCambiar(valor - 1); }}>
        −
      </button>
      <output aria-live="polite" data-testid="porciones" className="min-w-8 text-center text-lg font-semibold">
        {valor}
      </output>
      <button type="button" aria-label="Más porciones" disabled={valor >= PORCIONES_MAX} className={`${claseBotonIcono} px-3 py-1.5`}
        onClick={() => { onCambiar(valor + 1); }}>
        +
      </button>
      {valor !== base && (
        <button type="button" className="text-sm text-orange-700 underline" onClick={() => { onCambiar(base); }}>
          Volver a {base}
        </button>
      )}
    </div>
  );
}
