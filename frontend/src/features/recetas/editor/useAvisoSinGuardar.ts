import { useCallback, useEffect, useRef } from "react";
import { useBlocker } from "react-router";

/**
 * Avisa antes de perder cambios sin guardar: navegación interna (useBlocker →
 * quien llama muestra un diálogo) y cerrar o recargar la pestaña (beforeunload).
 * `permitirSalida()` se llama justo antes de navegar después de guardar.
 */
export function useAvisoSinGuardar(sucio: boolean) {
  const permitida = useRef(false);
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      sucio && !permitida.current && currentLocation.pathname !== nextLocation.pathname,
  );

  useEffect(() => {
    if (!sucio) return;
    const avisar = (e: BeforeUnloadEvent) => {
      e.preventDefault();
    };
    window.addEventListener("beforeunload", avisar);
    return () => {
      window.removeEventListener("beforeunload", avisar);
    };
  }, [sucio]);

  const permitirSalida = useCallback(() => {
    permitida.current = true;
  }, []);

  return { blocker, permitirSalida };
}
