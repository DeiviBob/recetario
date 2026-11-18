import { useId, type Dispatch } from "react";

import { UNIDADES_CONOCIDAS } from "../../../shared/reglas/unidades";
import { claseBotonSecundario, claseCampo } from "../../../shared/ui/estilos";
import { campoDeFila, esSeccion, numerarFilas, type Accion, type Errores, type FilaDeIngredientes, type FilaIngrediente } from "./borrador";
import { BotonesFila } from "./BotonesFila";
import { CampoConReferencias } from "./CampoConReferencias";
import { ErrorCampo } from "./ErrorCampo";
import { BotonAgregarSeccion, FilaTituloSeccion } from "./FilaTituloSeccion";
import { useSecciones } from "./useSecciones";

const OTRA = "__otra";

interface Props {
  /** Ingredientes con los títulos de sección intercalados. */
  filas: FilaDeIngredientes[];
  errores: Errores;
  dispatch: Dispatch<Accion>;
  /** Receta en edición (no se sugiere a sí misma al escribir `[[`). */
  recetaId?: string | undefined;
}

export function ListaIngredientes({ filas, errores, dispatch, recetaId }: Props) {
  const id = useId();
  const secciones = useSecciones("ingredientes", filas, dispatch);
  // Numeración de corrido: los títulos no cuentan.
  const numeros = numerarFilas(filas);
  return (
    <fieldset className="space-y-3">
      <legend className="text-lg font-semibold">Ingredientes</legend>
      <p className="text-sm text-stone-600">
        Cantidad: 2, 1,5, ½, 1 1/2 o un rango (60-70, ½ a 1). Si es "a gusto", dejala vacía y escribilo
        en la nota. En la nota podés usar otra receta escribiendo [[. Para separar por partes ("Para el
        relleno"), agregá una sección: los ingredientes de abajo quedan en ella.
      </p>
      <ErrorCampo id={`${id}-lista`} codigo={errores.ingredientes} />
      <ol className="space-y-3">
        {filas.map((f, i) => {
          if (esSeccion(f)) {
            return (
              <FilaTituloSeccion key={f.clave} lista="ingredientes" fila={f} numero={numeros[i] ?? 0} errores={errores}
                esPrimera={i === 0} esUltima={i === filas.length - 1} inputId={secciones.idTitulo(f.clave)}
                dispatch={dispatch} onQuitar={() => { secciones.quitar(f.clave); }} />
            );
          }
          const n = numeros[i] ?? 0;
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
      <div className="flex flex-wrap gap-2">
        <button type="button" className={claseBotonSecundario}
          onClick={() => { dispatch({ tipo: "agregar", lista: "ingredientes" }); }}>
          Agregar ingrediente
        </button>
        <BotonAgregarSeccion id={secciones.idBoton} onAgregar={secciones.agregar} />
      </div>
    </fieldset>
  );
}
