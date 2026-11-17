import { useId, useState, type Dispatch } from "react";

import { useDebounce } from "../../../shared/hooks/useDebounce";
import { useListaFlotante } from "../../../shared/hooks/useListaFlotante";
import { formaBusquedaTag, mostrarTag, normalizarTag } from "../../../shared/reglas/tags";
import { claseCampo } from "../../../shared/ui/estilos";
import { useMisTags } from "../api";
import { agregarTags, type Accion } from "./borrador";
import { ErrorCampo } from "./ErrorCampo";

interface Props {
  tags: string[];
  pendiente: string;
  error: string | undefined;
  dispatch: Dispatch<Accion>;
}

/**
 * Tags como chips. Enter o coma agregan; también al salir del campo (blur) y
 * al guardar el texto pendiente se convierte en tag. Sugiere los que ya usé.
 */
export function CampoTags({ tags, pendiente, error, dispatch }: Props) {
  const id = useId();
  const [enfocado, setEnfocado] = useState(false);
  // Escape cierra las sugerencias hasta que se vuelva a escribir o a entrar al campo.
  const [cerradas, setCerradas] = useState(false);
  const prefijo = useDebounce(normalizarTag(pendiente), 250);
  const sugeridos = useMisTags(prefijo, enfocado);
  const formas = new Set(tags.map(formaBusquedaTag));
  const sugerencias = (sugeridos.data ?? []).filter((t) => !formas.has(formaBusquedaTag(t)));
  const conSugerencias = enfocado && !cerradas && sugerencias.length > 0;
  // Flotante: si empujara "Guardar", el clic que saca el foco del campo (y las cierra) se perdería.
  const { anclaRef, listaRef, lado, clase: claseLista, estilo: estiloLista } = useListaFlotante(conSugerencias);

  // Vista previa de lo que se va a agregar, con el mismo tamaño que el chip
  // final (los dos con borde de 1 px: punteado acá, transparente en el chip):
  // al confirmar (blur, Enter, guardar) no se mueve nada en la pantalla.
  // Si se moviera, un clic en "Guardar" que dispara el blur se perdería.
  const vistaPrevia = agregarTags(tags, pendiente).slice(tags.length);

  const agregar = (texto: string) => {
    if (texto.trim() !== "") dispatch({ tipo: "agregarTag", texto });
  };

  return (
    <div className="space-y-2">
      <label htmlFor={`${id}-input`} className="block text-lg font-semibold">
        Tags
      </label>
      {tags.length + vistaPrevia.length > 0 && (
        <ul aria-label="Tags de la receta" className="flex flex-wrap gap-2">
          {tags.map((t) => (
            <li key={t} className="flex items-center gap-1 rounded-full border border-transparent bg-orange-100 px-3 py-1 text-sm text-orange-900">
              {mostrarTag(t)}
              <button type="button" aria-label={`Quitar ${mostrarTag(t)}`} className="ml-1 text-orange-700 hover:text-orange-950"
                onClick={() => { dispatch({ tipo: "quitarTag", tag: t }); }}>
                ✕
              </button>
            </li>
          ))}
          {vistaPrevia.map((t) => (
            <li key={`previa-${t}`} aria-hidden="true" data-testid="tag-previo"
              className="flex items-center gap-1 rounded-full border border-dashed border-orange-400 bg-orange-50 px-3 py-1 text-sm text-orange-900/70">
              {mostrarTag(t)}
              <span className="invisible ml-1">✕</span>
            </li>
          ))}
        </ul>
      )}
      <div ref={anclaRef} className="relative">
      <input id={`${id}-input`} value={pendiente} placeholder="#salsa, #vegetariano…" autoComplete="off"
        className={claseCampo} aria-invalid={error ? true : undefined}
        aria-describedby={`${id}-ayuda${error ? ` ${id}-error` : ""}`}
        onChange={(e) => {
          setCerradas(false);
          dispatch({ tipo: "tagPendiente", valor: e.target.value });
        }}
        onFocus={() => { setEnfocado(true); setCerradas(false); }}
        onBlur={() => {
          setEnfocado(false);
          agregar(pendiente);
        }}
        onKeyDown={(e) => {
          if (e.key === "Escape" && conSugerencias) {
            e.preventDefault();
            setCerradas(true);
          } else if (e.key === "Enter" || e.key === ",") {
            e.preventDefault();
            agregar(pendiente);
          } else if (e.key === "Backspace" && pendiente === "" && tags.length > 0) {
            const ultimo = tags[tags.length - 1];
            if (ultimo !== undefined) dispatch({ tipo: "quitarTag", tag: ultimo });
          }
        }} />
      {conSugerencias && (
        <div ref={listaRef} data-testid="lista-tags" data-lado={lado}
          className={`${claseLista} space-y-1 p-2`} style={estiloLista}>
          <p className="text-sm text-stone-600">Ya usaste:</p>
          <ul aria-label="Tags sugeridos" className="flex flex-wrap gap-2">
            {sugerencias.map((t) => (
              <li key={t}>
                {/* onMouseDown evita que el blur del input agregue el texto a medio escribir. */}
                <button type="button" className="rounded-full border border-orange-300 px-3 py-1 text-sm hover:bg-orange-50"
                  onMouseDown={(e) => { e.preventDefault(); }}
                  onClick={() => { dispatch({ tipo: "agregarTag", texto: t }); }}>
                  {mostrarTag(t)}
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
      </div>
      <p id={`${id}-ayuda`} className="text-sm text-stone-600">
        Con o sin #. Enter o coma para agregar. Hasta 20.
      </p>
      <ErrorCampo id={`${id}-error`} codigo={error} />
    </div>
  );
}
