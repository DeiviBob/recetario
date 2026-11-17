import { useEffect, useRef, type KeyboardEvent, type RefObject } from "react";

const ENFOCABLES = 'a[href], button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

/**
 * Diálogo modal accesible: al abrir enfoca el primer elemento (o `inicial`), Tab y
 * Shift+Tab no salen del diálogo, Escape lo cierra y al cerrar el foco vuelve a
 * donde estaba (el botón que lo abrió).
 */
export function useDialogo(onCerrar: () => void, inicial?: RefObject<HTMLElement | null>) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const previo = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const primero = inicial?.current ?? ref.current?.querySelector<HTMLElement>(ENFOCABLES);
    primero?.focus();
    return () => previo?.focus();
  }, [inicial]);

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === "Escape") {
      e.stopPropagation();
      onCerrar();
      return;
    }
    if (e.key !== "Tab" || !ref.current) return;
    const enfocables = Array.from(ref.current.querySelectorAll<HTMLElement>(ENFOCABLES));
    const primero = enfocables[0];
    const ultimo = enfocables.at(-1);
    if (!primero || !ultimo) return;
    if (e.shiftKey && document.activeElement === primero) {
      e.preventDefault();
      ultimo.focus();
    } else if (!e.shiftKey && document.activeElement === ultimo) {
      e.preventDefault();
      primero.focus();
    }
  };
  return { ref, onKeyDown };
}
