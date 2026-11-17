import { Link } from "react-router";

import type { Aviso, Receta } from "../../api/cliente";
import { mostrarNick } from "../../shared/reglas/nick";
import { claseBotonSecundario } from "../../shared/ui/estilos";
import { useUsadaEn } from "./api";
import { mensajeDeError } from "./mensajes";

/** "Esta receta usa": las recetas referenciadas en orden de aparición (spec §2). */
export function EstaRecetaUsa({ receta }: { receta: Receta }) {
  if (receta.referencias.length === 0) return null;
  return (
    <section aria-labelledby="titulo-usa" className="space-y-2">
      <h2 id="titulo-usa" className="text-xl font-semibold">
        Esta receta usa
      </h2>
      <ul className="list-disc space-y-1 pl-6">
        {receta.referencias.map((id) => {
          const r = receta.referenciasResueltas[id];
          return (
            <li key={id}>
              {r?.disponible ? (
                <Link to={`/recetas/${id}`} className="underline hover:text-orange-700">
                  {r.nombre}
                </Link>
              ) : (
                <span className="text-stone-600 italic">Receta no disponible</span>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

/**
 * "Usada en": las recetas que puedo ver que usan esta. Mientras carga no muestra
 * nada (la mayoría de las recetas no tiene ninguna y el título aparecería y se iría);
 * vacía tampoco. El error se muestra con reintentar.
 */
export function UsadaEn({ id }: { id: string }) {
  const usadaEn = useUsadaEn(id);
  if (usadaEn.isPending) return null;
  if (usadaEn.isError) {
    return (
      <section aria-labelledby="titulo-usada-en" className="space-y-2">
        <h2 id="titulo-usada-en" className="text-xl font-semibold">
          Usada en
        </h2>
        <div role="alert" className="space-y-1">
          <p className="text-red-700">{mensajeDeError(usadaEn.error)}</p>
          <button type="button" onClick={() => { void usadaEn.refetch(); }} className="text-orange-700 underline">
            Reintentar
          </button>
        </div>
      </section>
    );
  }
  const recetas = usadaEn.data.pages.flatMap((p) => p.recetas);
  if (recetas.length === 0) return null;
  return (
    <section aria-labelledby="titulo-usada-en" className="space-y-2">
      <h2 id="titulo-usada-en" className="text-xl font-semibold">
        Usada en
      </h2>
      <ul className="list-disc space-y-1 pl-6">
        {recetas.map((r) => (
          <li key={r.id}>
            <Link to={`/recetas/${r.id}`} className="underline hover:text-orange-700">
              {r.nombre}
            </Link>{" "}
            <span className="text-sm text-stone-600">de {mostrarNick(r.autor.nick)}</span>
          </li>
        ))}
      </ul>
      {usadaEn.hasNextPage && (
        <button type="button" className={claseBotonSecundario} disabled={usadaEn.isFetchingNextPage}
          onClick={() => { void usadaEn.fetchNextPage(); }}>
          {usadaEn.isFetchingNextPage ? "Cargando…" : "Ver más"}
        </button>
      )}
    </section>
  );
}

/** R6: se guardó igual, pero la receta forma un ciclo. */
export function AvisoCiclo({ aviso }: { aviso: Aviso }) {
  return (
    <div role="status" className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900">
      <p className="font-medium">Se guardó, pero esta receta forma un ciclo:</p>
      <p>
        {aviso.recetas.map((r) => r.nombre).join(" → ")}
        {aviso.ocultas > 0 &&
          ` (pasa también por ${aviso.ocultas === 1 ? "1 receta" : `${String(aviso.ocultas)} recetas`} que no podés ver)`}
        .
      </p>
    </div>
  );
}
