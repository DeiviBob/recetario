import { useEffect, useId, useState } from "react";
import { Link, useSearchParams } from "react-router";

import { useDebounce } from "../../shared/hooks/useDebounce";
import { mostrarTag } from "../../shared/reglas/tags";
import { claseBotonPrimario, claseBotonSecundario, claseCampo } from "../../shared/ui/estilos";
import { mensajeDeBusqueda } from "../busqueda/mensajes";
import { useMisRecetas } from "./api";
import { Cargando } from "./Estados";
import { TarjetaReceta } from "./TarjetaReceta";

const DEMORA_MS = 250;
const Q_MIN = 2;

export function PaginaMisRecetas() {
  const id = useId();
  const [params, setParams] = useSearchParams();
  const qUrl = params.get("q") ?? "";
  const tag = params.get("tag") ?? "";
  const [texto, setTexto] = useState(qUrl);
  const demorado = useDebounce(texto, DEMORA_MS).trim();

  useEffect(() => {
    if (demorado === qUrl) return;
    setParams((p) => {
      const n = new URLSearchParams(p);
      if (demorado) n.set("q", demorado);
      else n.delete("q");
      return n;
    }, { replace: true });
  }, [demorado, qUrl, setParams]);

  // Con menos de 2 caracteres no se busca: se muestra el listado común.
  const q = qUrl.length >= Q_MIN ? qUrl : "";
  const filtrando = q !== "" || tag !== "";
  const consulta = useMisRecetas(tag ? { tag } : { q });
  const recetas = consulta.data?.pages.flatMap((p) => p.recetas) ?? [];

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

      <div className="space-y-2">
        <label htmlFor={`${id}-q`} className="sr-only">Buscar en mis recetas</label>
        <input id={`${id}-q`} type="search" value={texto} autoComplete="off" className={claseCampo}
          placeholder="Buscar en mis recetas: nombre, ingrediente o #tag" disabled={tag !== ""}
          onChange={(e) => { setTexto(e.target.value); }} />
        {tag && (
          <p className="flex items-center gap-2 text-sm">
            Filtrando por <span className="font-medium text-orange-900">{mostrarTag(tag)}</span>
            <button type="button" className={claseBotonSecundario}
              onClick={() => { setParams((p) => { const n = new URLSearchParams(p); n.delete("tag"); return n; }); }}>
              Quitar filtro
            </button>
          </p>
        )}
      </div>

      {consulta.isPending && <Cargando />}
      {consulta.isError && (
        <div role="alert" className="space-y-2">
          <p className="text-red-700">{mensajeDeBusqueda(consulta.error)}</p>
          <button type="button" onClick={() => { void consulta.refetch(); }} className="text-orange-700 underline">
            Reintentar
          </button>
        </div>
      )}
      {consulta.isSuccess && recetas.length === 0 && !filtrando && (
        <div className="space-y-2 rounded-md border border-dashed border-stone-300 p-6 text-center">
          <p className="text-stone-700">Todavía no tenés recetas.</p>
          <Link to="/recetas/nueva" className="text-orange-700 underline">
            Crear tu primera receta
          </Link>
        </div>
      )}
      {consulta.isSuccess && recetas.length === 0 && filtrando && (
        <p role="status" className="text-stone-600">No hay recetas tuyas que coincidan.</p>
      )}
      {recetas.length > 0 && (
        <ul className="grid gap-3 sm:grid-cols-2" aria-busy={consulta.isFetching}>
          {recetas.map((r) => (
            <li key={r.id}>
              <TarjetaReceta receta={r} />
            </li>
          ))}
        </ul>
      )}
      {consulta.hasNextPage && (
        <button type="button" className={claseBotonSecundario} disabled={consulta.isFetchingNextPage}
          onClick={() => { void consulta.fetchNextPage(); }}>
          {consulta.isFetchingNextPage ? "Cargando…" : "Cargar más"}
        </button>
      )}
    </section>
  );
}
