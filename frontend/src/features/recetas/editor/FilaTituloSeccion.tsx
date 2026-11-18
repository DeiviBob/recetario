import type { Dispatch } from "react";

import { claseBotonSecundario, claseCampo } from "../../../shared/ui/estilos";
import { campoDeFila, type Accion, type Errores, type FilaSeccion, type ListaConSecciones } from "./borrador";
import { BotonesFila } from "./BotonesFila";
import { ErrorCampo } from "./ErrorCampo";

interface Props {
  lista: ListaConSecciones;
  fila: FilaSeccion;
  /** Número de sección (1, 2…) para las etiquetas accesibles. */
  numero: number;
  esPrimera: boolean;
  esUltima: boolean;
  errores: Errores;
  inputId: string;
  dispatch: Dispatch<Accion>;
  onQuitar: () => void;
}

/** Fila de título de una sección: los ítems de abajo, hasta el próximo título, son de ella. */
export function FilaTituloSeccion({ lista, fila, numero, esPrimera, esUltima, errores, inputId, dispatch, onQuitar }: Props) {
  const nombre = `sección ${String(numero)} de ${lista}`;
  const codigo = errores[campoDeFila(lista, fila.clave, "titulo")];
  const errorId = `${inputId}-error`;
  return (
    <li className="space-y-1 border-t border-stone-300 pt-3" data-testid="fila-seccion">
      <div className="flex items-center gap-2">
        <input id={inputId} aria-label={`Título de la ${nombre}`} placeholder="Ej.: Para el relleno"
          value={fila.titulo} className={`${claseCampo} font-semibold`}
          aria-invalid={codigo ? true : undefined} aria-describedby={codigo ? errorId : undefined}
          onChange={(e) => { dispatch({ tipo: "tituloSeccion", lista, clave: fila.clave, titulo: e.target.value }); }} />
        <BotonesFila nombre={nombre} esPrimera={esPrimera} esUltima={esUltima}
          onMover={(delta) => { dispatch({ tipo: "mover", lista, clave: fila.clave, delta }); }}
          onQuitar={onQuitar} />
      </div>
      <ErrorCampo id={errorId} codigo={codigo} />
    </li>
  );
}

/** Botón "Agregar sección" (comparte estilo con "Agregar ingrediente"). */
export function BotonAgregarSeccion({ id, onAgregar }: { id: string; onAgregar: () => void }) {
  return (
    <button id={id} type="button" className={claseBotonSecundario} onClick={onAgregar}>
      Agregar sección
    </button>
  );
}
