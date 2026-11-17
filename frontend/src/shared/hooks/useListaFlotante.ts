import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";

/** Espacio que se deja entre la lista y el borde de la pantalla. */
const MARGEN = 8;
/** Alto mínimo útil: con menos lugar de los dos lados, igual se muestra así (con scroll). */
const ALTO_MIN = 120;
/** Alto máximo (como el `max-h-60` que tenía la lista de `[[`): más largo, scroll. */
const ALTO_MAX = 240;

export type Lado = "abajo" | "arriba";

/**
 * Lista flotante debajo (o encima) de un campo: sugerencias de tags, autocompletado de `[[`.
 * Va con `position: absolute` dentro del ancla (que tiene que ser `relative`), así que
 * abrirla o cerrarla no mueve nada de la página: si empujara el contenido, un clic en
 * "Guardar" que cierra la lista (blur del campo) caería donde ya no está el botón.
 *
 * Se abre debajo; si ahí no entra y arriba hay más lugar, encima. El alto se limita al
 * espacio disponible para que el borde de la pantalla no la corte. Se vuelve a medir con
 * scroll y resize mientras está abierta. z-20: por encima del contenido, por debajo de los
 * diálogos modales (z-30).
 */
export function useListaFlotante(abierta: boolean) {
  const anclaRef = useRef<HTMLDivElement>(null);
  const listaRef = useRef<HTMLDivElement>(null);
  const [posicion, setPosicion] = useState<{ lado: Lado; alto: number }>({ lado: "abajo", alto: 0 });

  const medir = useRef(() => {
    const a = anclaRef.current?.getBoundingClientRect();
    const l = listaRef.current;
    if (!a || !l) return;
    const abajo = window.innerHeight - a.bottom - MARGEN;
    const arriba = a.top - MARGEN;
    const necesita = Math.min(l.scrollHeight, ALTO_MAX);
    const lado: Lado = necesita > abajo && arriba > abajo ? "arriba" : "abajo";
    const alto = Math.min(Math.max(Math.floor(lado === "abajo" ? abajo : arriba), ALTO_MIN), ALTO_MAX);
    setPosicion((p) => (p.lado === lado && p.alto === alto ? p : { lado, alto }));
  });

  // Cada render con la lista abierta (cambia el contenido → cambia el alto que necesita).
  useLayoutEffect(() => {
    if (abierta) medir.current();
  });

  useEffect(() => {
    if (!abierta) return;
    const f = () => { medir.current(); };
    window.addEventListener("scroll", f, true);
    window.addEventListener("resize", f);
    return () => {
      window.removeEventListener("scroll", f, true);
      window.removeEventListener("resize", f);
    };
  }, [abierta]);

  const clase = `absolute left-0 right-0 z-20 overflow-y-auto rounded-md border border-stone-300 bg-white shadow-lg ${
    posicion.lado === "abajo" ? "top-full mt-1" : "bottom-full mb-1"
  }`;
  const estilo: CSSProperties = { maxHeight: posicion.alto > 0 ? posicion.alto : ALTO_MAX };
  return { anclaRef, listaRef, lado: posicion.lado, clase, estilo };
}
