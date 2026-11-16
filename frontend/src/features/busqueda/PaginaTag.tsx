import { useState } from "react";
import { Link, useParams } from "react-router";

import { mostrarTag, normalizarTag } from "../../shared/reglas/tags";
import { claseBotonSecundario } from "../../shared/ui/estilos";
import { useYo } from "../auth/useYo";
import { useMisRecetas } from "../recetas/api";
import { mensajeDeError } from "../recetas/mensajes";
import { useBuscarRecetas } from "./api";
import { mensajeDeBusqueda } from "./mensajes";
import { Paginador } from "./Paginador";
import { TarjetaResultado } from "./TarjetaResultado";

/** /tags/:tag: mis recetas con ese tag (si hay sesión) y las públicas de otras personas. */
export function PaginaTag() {
  const { tag: crudo = "" } = useParams();
  const tag = normalizarTag(crudo);
  const yo = useYo();
  return (
    <section aria-labelledby="titulo-tag" className="space-y-8">
      <h1 id="titulo-tag" className="text-2xl font-semibold">{mostrarTag(tag)}</h1>
      {yo.data && <Tuyas tag={tag} />}
      <Publicas key={tag} tag={tag} excluirNick={yo.data?.nick} />
    </section>
  );
}

function Tuyas({ tag }: { tag: string }) {
  const q = useMisRecetas({ tag });
  const recetas = q.data?.pages.flatMap((p) => p.recetas) ?? [];
  return (
    <section aria-labelledby="titulo-tuyas" className="space-y-3">
      <h2 id="titulo-tuyas" className="text-xl font-semibold">Tuyas</h2>
      {q.isPending && <p role="status" className="text-stone-500">Cargando…</p>}
      {q.isError && <p role="alert" className="text-red-700">{mensajeDeError(q.error)}</p>}
      {q.isSuccess && recetas.length === 0 && <p className="text-stone-500">No tenés recetas con este tag.</p>}
      {recetas.length > 0 && (
        <ul className="space-y-1">
          {recetas.map((r) => (
            <li key={r.id}>
              <Link to={`/recetas/${r.id}`} className="underline hover:text-orange-700">{r.nombre}</Link>
            </li>
          ))}
        </ul>
      )}
      {q.hasNextPage && (
        <button type="button" className={claseBotonSecundario} disabled={q.isFetchingNextPage}
          onClick={() => { void q.fetchNextPage(); }}>
          Ver más
        </button>
      )}
    </section>
  );
}

function Publicas({ tag, excluirNick }: { tag: string; excluirNick: string | undefined }) {
  const [pagina, setPagina] = useState(1);
  const r = useBuscarRecetas(`#${tag}`, pagina);
  // Las públicas propias ya están en "Tuyas".
  const ajenas = r.data?.recetas.filter((x) => x.autor.nick !== excluirNick) ?? [];
  return (
    <section aria-labelledby="titulo-publicas" className="space-y-3">
      <h2 id="titulo-publicas" className="text-xl font-semibold">Públicas</h2>
      {r.isPending && <p role="status" className="text-stone-500">Buscando…</p>}
      {r.isError && <p role="alert" className="text-red-700">{mensajeDeBusqueda(r.error)}</p>}
      {r.isSuccess && ajenas.length === 0 && <p className="text-stone-500">Todavía no hay recetas públicas con este tag.</p>}
      {ajenas.length > 0 && (
        <ul aria-label="Recetas públicas" className="space-y-3">
          {ajenas.map((x) => <li key={x.id}><TarjetaResultado receta={x} /></li>)}
        </ul>
      )}
      {r.data && <Paginador pagina={r.data.pagina} haySiguiente={r.data.haySiguiente} onCambiar={setPagina} />}
    </section>
  );
}
