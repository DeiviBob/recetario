import { claseBotonIcono } from "../../../shared/ui/estilos";

interface Props {
  /** "ingrediente 2", "paso 1": se usa en las etiquetas accesibles. */
  nombre: string;
  esPrimera: boolean;
  esUltima: boolean;
  onMover: (delta: -1 | 1) => void;
  onQuitar: () => void;
}

/** Subir / bajar / quitar una fila (sin drag & drop en el MVP). */
export function BotonesFila({ nombre, esPrimera, esUltima, onMover, onQuitar }: Props) {
  return (
    <div className="flex shrink-0 gap-1">
      <button type="button" aria-label={`Subir ${nombre}`} disabled={esPrimera} className={claseBotonIcono}
        onClick={() => { onMover(-1); }}>
        ↑
      </button>
      <button type="button" aria-label={`Bajar ${nombre}`} disabled={esUltima} className={claseBotonIcono}
        onClick={() => { onMover(1); }}>
        ↓
      </button>
      <button type="button" aria-label={`Quitar ${nombre}`} className={claseBotonIcono} onClick={onQuitar}>
        ✕
      </button>
    </div>
  );
}
