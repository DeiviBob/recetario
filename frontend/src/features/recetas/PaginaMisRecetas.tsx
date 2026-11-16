import { Link } from "react-router";

import { mostrarTag } from "../../shared/reglas/tags";
import { claseBotonPrimario, claseBotonSecundario } from "../../shared/ui/estilos";
import { urlMedia } from "../../shared/ui/urlMedia";
import { useMisRecetas } from "./api";
import { Cargando } from "./Estados";
import { mensajeDeError } from "./mensajes";
import { EtiquetaVisibilidad } from "./Visibilidad";

export function PaginaMisRecetas() {
  const q = useMisRecetas();
  const recetas = q.data?.pages.flatMap((p) => p.recetas) ?? [];

  return (
    <section aria-labelledby="titulo-mis-recetas" className="space-y-6">
      <div className="flex items-center justify-between gap-4">
        <h1 id="titulo-mis-recetas" className="text-2xl font-semibold">
          Mis recetas
        </h1>
        <Link to="/recetas/nueva" className={claseBotonPrimario}>
          Nueva receta
        </Link>
      </div>

      {q.isPending && <Cargando />}
      {q.isError && (
        <div role="alert" className="space-y-2">
          <p className="text-red-700">{mensajeDeError(q.error)}</p>
          <button type="button" onClick={() => { void q.refetch(); }} className="text-orange-700 underline">
            Reintentar
          </button>
        </div>
      )}
      {q.isSuccess && recetas.length === 0 && (
        <div className="space-y-2 rounded-md border border-dashed border-stone-300 p-6 text-center">
          <p className="text-stone-700">Todavía no tenés recetas.</p>
          <Link to="/recetas/nueva" className="text-orange-700 underline">
            Crear tu primera receta
          </Link>
        </div>
      )}
      {recetas.length > 0 && (
        <ul className="grid gap-3 sm:grid-cols-2">
          {recetas.map((r) => (
            <li key={r.id}>
              <Link to={`/recetas/${r.id}`}
                className="block space-y-2 overflow-hidden rounded-md border border-stone-200 bg-white p-4 hover:border-orange-400">
                {/* Alto fijo con o sin portada: las tarjetas no saltan al cargar la imagen. */}
                <div className="-mx-4 -mt-4 mb-2 aspect-[4/3] bg-stone-100">
                  {r.portada && (
                    <img src={urlMedia(r.portada, "miniatura")} alt="" loading="lazy" data-testid="portada"
                      className="h-full w-full object-cover" />
                  )}
                </div>
                <div className="flex items-start justify-between gap-2">
                  <h2 className="font-semibold">{r.nombre}</h2>
                  <EtiquetaVisibilidad visibilidad={r.visibilidad} />
                </div>
                <p className="text-sm text-stone-500">{r.porcionesBase} porciones</p>
                {r.tags.length > 0 && (
                  <p className="text-sm text-orange-800">{r.tags.map(mostrarTag).join(" ")}</p>
                )}
              </Link>
            </li>
          ))}
        </ul>
      )}
      {q.hasNextPage && (
        <button type="button" className={claseBotonSecundario} disabled={q.isFetchingNextPage}
          onClick={() => { void q.fetchNextPage(); }}>
          {q.isFetchingNextPage ? "Cargando…" : "Cargar más"}
        </button>
      )}
    </section>
  );
}
