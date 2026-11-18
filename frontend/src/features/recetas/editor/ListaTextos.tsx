import { useId, type Dispatch } from "react";

import { claseBotonSecundario, claseCampo } from "../../../shared/ui/estilos";
import { campoDeFila, esSeccion, numerarFilas, type Accion, type Errores, type FilaDePasos } from "./borrador";
import { BotonesFila } from "./BotonesFila";
import { CampoConReferencias } from "./CampoConReferencias";
import { ErrorCampo } from "./ErrorCampo";
import { BotonAgregarSeccion, FilaTituloSeccion } from "./FilaTituloSeccion";
import { useSecciones } from "./useSecciones";

interface Props {
  lista: "pasos" | "observaciones";
  titulo: string;
  /** "paso", "observación". */
  singular: string;
  textoAgregar: string;
  /** Pasos con los títulos de sección intercalados (observaciones: sin títulos). */
  filas: FilaDePasos[];
  errores: Errores;
  dispatch: Dispatch<Accion>;
  /** Receta en edición (no se sugiere a sí misma al escribir `[[`). */
  recetaId?: string | undefined;
}

/**
 * Pasos y observaciones: textos con orden, agregar / quitar / subir / bajar. Los
 * pasos además tienen secciones; se numeran de corrido (los títulos no cuentan).
 */
export function ListaTextos({ lista, titulo, singular, textoAgregar, filas, errores, dispatch, recetaId }: Props) {
  const id = useId();
  const Lista = lista === "pasos" ? "ol" : "ul";
  const secciones = useSecciones("pasos", filas, dispatch);
  const numeros = numerarFilas(filas);
  return (
    <fieldset className="space-y-3">
      <legend className="text-lg font-semibold">{titulo}</legend>
      <p className="text-sm text-stone-600">
        Para usar otra receta, escribí [[ y elegila de la lista.
        {lista === "pasos" && " Para separar por partes, agregá una sección: los pasos de abajo quedan en ella."}
      </p>
      <ErrorCampo id={`${id}-lista`} codigo={errores[lista]} />
      <Lista className="space-y-3">
        {filas.map((f, i) => {
          if (esSeccion(f)) {
            return (
              <FilaTituloSeccion key={f.clave} lista="pasos" fila={f} numero={numeros[i] ?? 0} errores={errores}
                esPrimera={i === 0} esUltima={i === filas.length - 1} inputId={secciones.idTitulo(f.clave)}
                dispatch={dispatch} onQuitar={() => { secciones.quitar(f.clave); }} />
            );
          }
          const numero = numeros[i] ?? 0;
          const nombre = `${singular} ${String(numero)}`;
          const codigo = errores[campoDeFila(lista, f.clave, "texto")];
          return (
            <li key={f.clave} className="space-y-1">
              <div className="flex items-start gap-2">
                {lista === "pasos" && <span className="mt-2 w-6 shrink-0 text-right font-semibold text-stone-600">{numero}.</span>}
                <CampoConReferencias multilinea etiqueta={nombre.charAt(0).toUpperCase() + nombre.slice(1)}
                  valor={f.texto} className={claseCampo} invalido={Boolean(codigo)} excluir={recetaId}
                  describedBy={codigo ? `${id}-${f.clave}` : undefined}
                  onCambiar={(texto) => { dispatch({ tipo: "texto", lista, clave: f.clave, texto }); }} />
                <BotonesFila nombre={nombre} esPrimera={i === 0} esUltima={i === filas.length - 1}
                  onMover={(delta) => { dispatch({ tipo: "mover", lista, clave: f.clave, delta }); }}
                  onQuitar={() => { dispatch({ tipo: "quitar", lista, clave: f.clave }); }} />
              </div>
              <ErrorCampo id={`${id}-${f.clave}`} codigo={codigo} />
            </li>
          );
        })}
      </Lista>
      <div className="flex flex-wrap gap-2">
        <button type="button" className={claseBotonSecundario}
          onClick={() => { dispatch({ tipo: "agregar", lista }); }}>
          {textoAgregar}
        </button>
        {lista === "pasos" && <BotonAgregarSeccion id={secciones.idBoton} onAgregar={secciones.agregar} />}
      </div>
    </fieldset>
  );
}
