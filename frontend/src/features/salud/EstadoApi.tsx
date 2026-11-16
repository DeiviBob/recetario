import { useSalud } from "./useSalud";

/** Indicador chico del estado de la API (va en el pie del Layout). */
export function EstadoApi() {
  const salud = useSalud();
  return (
    <p className="text-xs text-stone-500">
      Servidor:{" "}
      {salud.isPending && <span>consultando…</span>}
      {salud.isError && (
        <span role="alert" className="text-red-700">
          No pudimos conectar con el servidor. Probá de nuevo en un rato.
        </span>
      )}
      {salud.isSuccess && (
        <span className="text-green-700" data-testid="estado-salud">
          OK
        </span>
      )}
    </p>
  );
}
