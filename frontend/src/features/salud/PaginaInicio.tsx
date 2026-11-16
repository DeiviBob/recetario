import { useSalud } from "./useSalud";

// Página provisoria de la Fase 0: muestra el estado de la API. En la Fase 2
// la ruta "/" pasa a ser "Mis recetas".
export function PaginaInicio() {
  const salud = useSalud();

  return (
    <section aria-labelledby="titulo-estado" className="space-y-2">
      <h1 id="titulo-estado" className="text-2xl font-semibold">
        Estado del servicio
      </h1>
      {salud.isPending && <p className="text-stone-500">Consultando…</p>}
      {salud.isError && (
        <p role="alert" className="text-red-700">
          No pudimos conectar con el servidor. Probá de nuevo en un rato.
        </p>
      )}
      {salud.isSuccess && (
        <p className="text-green-700" data-testid="estado-salud">
          OK
        </p>
      )}
    </section>
  );
}
