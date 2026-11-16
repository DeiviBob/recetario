import { useId, type Dispatch } from "react";

import { claseBotonSecundario, claseCampo } from "../../../shared/ui/estilos";
import { campoDeFila, type Accion, type Errores, type FilaTexto } from "./borrador";
import { BotonesFila } from "./BotonesFila";
import { ErrorCampo } from "./ErrorCampo";

interface Props {
  lista: "pasos" | "observaciones";
  titulo: string;
  /** "paso", "observación". */
  singular: string;
  textoAgregar: string;
  filas: FilaTexto[];
  errores: Errores;
  dispatch: Dispatch<Accion>;
}

/** Pasos y observaciones: textos con orden, agregar / quitar / subir / bajar. */
export function ListaTextos({ lista, titulo, singular, textoAgregar, filas, errores, dispatch }: Props) {
  const id = useId();
  const Lista = lista === "pasos" ? "ol" : "ul";
  return (
    <fieldset className="space-y-3">
      <legend className="text-lg font-semibold">{titulo}</legend>
      <Lista className="space-y-3">
        {filas.map((f, i) => {
          const nombre = `${singular} ${String(i + 1)}`;
          const codigo = errores[campoDeFila(lista, f.clave, "texto")];
          return (
            <li key={f.clave} className="space-y-1">
              <div className="flex items-start gap-2">
                {lista === "pasos" && <span className="mt-2 w-6 shrink-0 text-right font-semibold text-stone-500">{i + 1}.</span>}
                <textarea aria-label={nombre.charAt(0).toUpperCase() + nombre.slice(1)} rows={2} value={f.texto}
                  className={claseCampo} aria-invalid={codigo ? true : undefined}
                  aria-describedby={codigo ? `${id}-${f.clave}` : undefined}
                  onChange={(e) => { dispatch({ tipo: "texto", lista, clave: f.clave, texto: e.target.value }); }} />
                <BotonesFila nombre={nombre} esPrimera={i === 0} esUltima={i === filas.length - 1}
                  onMover={(delta) => { dispatch({ tipo: "mover", lista, clave: f.clave, delta }); }}
                  onQuitar={() => { dispatch({ tipo: "quitar", lista, clave: f.clave }); }} />
              </div>
              <ErrorCampo id={`${id}-${f.clave}`} codigo={codigo} />
            </li>
          );
        })}
      </Lista>
      <button type="button" className={claseBotonSecundario}
        onClick={() => { dispatch({ tipo: "agregar", lista }); }}>
        {textoAgregar}
      </button>
    </fieldset>
  );
}
