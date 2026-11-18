import { useEffect, useId, useRef, type Dispatch } from "react";

import { esSeccion, nuevaClave, type Accion, type ListaConSecciones } from "./borrador";

/**
 * Agregar y quitar secciones con el foco en su lugar: al agregar, el foco va al
 * título nuevo; al quitar, al título anterior o al botón "Agregar sección".
 */
export function useSecciones(lista: ListaConSecciones, filas: readonly { tipo: string; clave: string }[], dispatch: Dispatch<Accion>) {
  const id = useId();
  // El elemento a enfocar cuando la lista se vuelva a pintar.
  const enfocar = useRef<string | null>(null);
  const idTitulo = (clave: string) => `${id}-${clave}-titulo`;
  const idBoton = `${id}-agregar-seccion`;

  useEffect(() => {
    if (enfocar.current === null) return;
    document.getElementById(enfocar.current)?.focus();
    enfocar.current = null;
  }, [filas]);

  const agregar = () => {
    const clave = nuevaClave();
    enfocar.current = idTitulo(clave);
    dispatch({ tipo: "agregarSeccion", lista, clave });
  };
  const quitar = (clave: string) => {
    const i = filas.findIndex((f) => f.clave === clave);
    const anterior = filas.slice(0, Math.max(i, 0)).findLast(esSeccion);
    enfocar.current = anterior ? idTitulo(anterior.clave) : idBoton;
    dispatch({ tipo: "quitar", lista, clave });
  };
  return { idTitulo, idBoton, agregar, quitar };
}
