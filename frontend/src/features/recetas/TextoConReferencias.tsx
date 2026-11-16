import { Fragment } from "react";
import { Link } from "react-router";

import type { ReferenciaResuelta } from "../../api/cliente";
import { parsearReferencias } from "../../shared/reglas/referencias";

interface Props {
  texto: string;
  resueltas: Record<string, ReferenciaResuelta | undefined>;
}

/**
 * Pinta un texto con `[[id|texto]]`: enlace si quien mira puede ver la receta;
 * si no (R8), el texto que escribió el autor sin enlace y la marca "(receta no
 * disponible)". Nunca muestra el nombre de la receta oculta.
 */
export function TextoConReferencias({ texto, resueltas }: Props) {
  const { segmentos } = parsearReferencias(texto);
  return (
    <>
      {segmentos.map((s, i) => {
        if (!("ref" in s)) return <Fragment key={i}>{s.texto}</Fragment>;
        if (resueltas[s.ref]?.disponible) {
          return (
            <Link key={i} to={`/recetas/${s.ref}`} className="font-medium text-orange-800 underline hover:text-orange-950">
              {s.texto}
            </Link>
          );
        }
        return (
          <Fragment key={i}>
            {s.texto} <span className="text-sm text-stone-500 italic">(receta no disponible)</span>
          </Fragment>
        );
      })}
    </>
  );
}
