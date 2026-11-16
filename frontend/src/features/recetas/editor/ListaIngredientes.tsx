import { useId, type Dispatch } from "react";

import { UNIDADES_CONOCIDAS } from "../../../shared/reglas/unidades";
import { claseBotonSecundario, claseCampo } from "../../../shared/ui/estilos";
import { campoDeFila, type Accion, type Errores, type FilaIngrediente } from "./borrador";
import { BotonesFila } from "./BotonesFila";
import { CampoConReferencias } from "./CampoConReferencias";
import { ErrorCampo } from "./ErrorCampo";

const OTRA = "__otra";

interface Props {
  filas: FilaIngrediente[];
  errores: Errores;
  dispatch: Dispatch<Accion>;
  /** Receta en edición (no se sugiere a sí misma al escribir `[[`). */
  recetaId?: string | undefined;
}

export function ListaIngredientes({ filas, errores, dispatch, recetaId }: Props) {
  const id = useId();
  return (
    <fieldset className="space-y-3">
      <legend className="text-lg font-semibold">Ingredientes</legend>
      <p className="text-sm text-stone-500">
        Cantidad: 2, 1,5, ½ o 1 1/2. Si es "a gusto", dejala vacía y escribilo en la nota. En la nota
        podés usar otra receta escribiendo [[.
      </p>
      <ol className="space-y-3">
        {filas.map((f, i) => {
          const n = i + 1;
          const err = (campo: string) => errores[campoDeFila("ingredientes", f.clave, campo)];
          const idErr = (campo: string) => `${id}-${f.clave}-${campo}`;
          const cambiar = (cambios: Partial<FilaIngrediente>) => {
            dispatch({ tipo: "ingrediente", clave: f.clave, cambios });
          };
          return (
            <li key={f.clave} className="space-y-2 rounded-md border border-stone-200 bg-white p-3">
              <div className="flex gap-2">
                <input aria-label={`Nombre del ingrediente ${String(n)}`} placeholder="Ingrediente"
                  value={f.nombre} className={claseCampo}
                  aria-invalid={err("nombre") ? true : undefined}
                  aria-describedby={err("nombre") ? idErr("nombre") : undefined}
                  onChange={(e) => { cambiar({ nombre: e.target.value }); }} />
                <BotonesFila nombre={`ingrediente ${String(n)}`} esPrimera={i === 0} esUltima={i === filas.length - 1}
                  onMover={(delta) => { dispatch({ tipo: "mover", lista: "ingredientes", clave: f.clave, delta }); }}
                  onQuitar={() => { dispatch({ tipo: "quitar", lista: "ingredientes", clave: f.clave }); }} />
              </div>
              <ErrorCampo id={idErr("nombre")} codigo={err("nombre")} />
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                <input aria-label={`Cantidad del ingrediente ${String(n)}`} placeholder="Cantidad"
                  inputMode="decimal" value={f.cantidad} className={claseCampo}
                  aria-invalid={err("cantidad") ? true : undefined}
                  aria-describedby={err("cantidad") ? idErr("cantidad") : undefined}
                  onChange={(e) => { cambiar({ cantidad: e.target.value }); }} />
                <select aria-label={`Unidad del ingrediente ${String(n)}`} className={claseCampo}
                  value={f.otra ? OTRA : f.unidad}
                  onChange={(e) => {
                    const v = e.target.value;
                    cambiar(v === OTRA ? { otra: true, unidad: "" } : { otra: false, unidad: v });
                  }}>
                  <option value="">sin unidad</option>
                  {UNIDADES_CONOCIDAS.map((u) => (
                    <option key={u} value={u}>{u}</option>
                  ))}
                  <option value={OTRA}>otra…</option>
                </select>
                {f.otra && (
                  <input aria-label={`Otra unidad del ingrediente ${String(n)}`} placeholder="Unidad"
                    value={f.unidad} className={claseCampo}
                    onChange={(e) => { cambiar({ unidad: e.target.value }); }} />
                )}
                <div className={f.otra ? "" : "sm:col-span-2"}>
                  <CampoConReferencias etiqueta={`Nota del ingrediente ${String(n)}`} placeholder="Nota (opcional)"
                    valor={f.nota} className={claseCampo} invalido={Boolean(err("nota"))} excluir={recetaId}
                    describedBy={err("nota") ? idErr("nota") : undefined}
                    onCambiar={(nota) => { cambiar({ nota }); }} />
                </div>
              </div>
              <ErrorCampo id={idErr("cantidad")} codigo={err("cantidad")} />
              <ErrorCampo id={idErr("unidad")} codigo={err("unidad")} />
              <ErrorCampo id={idErr("nota")} codigo={err("nota")} />
            </li>
          );
        })}
      </ol>
      <button type="button" className={claseBotonSecundario}
        onClick={() => { dispatch({ tipo: "agregar", lista: "ingredientes" }); }}>
        Agregar ingrediente
      </button>
    </fieldset>
  );
}
