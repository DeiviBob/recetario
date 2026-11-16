import { Link } from "react-router";

import type { ResultadoReceta } from "../../api/cliente";
import { mostrarNick } from "../../shared/reglas/nick";
import { ListaTags } from "../../shared/ui/Tag";
import { urlMedia } from "../../shared/ui/urlMedia";

/** Una receta pública encontrada. El enlace cubre portada y nombre; los tags son enlaces aparte. */
export function TarjetaResultado({ receta }: { receta: ResultadoReceta }) {
  return (
    <article className="flex gap-3 rounded-md border border-stone-200 bg-white p-3">
      <Link to={`/recetas/${receta.id}`} tabIndex={-1} aria-hidden="true"
        className="block h-20 w-20 shrink-0 overflow-hidden rounded bg-stone-100">
        {receta.portada && (
          <img src={urlMedia(receta.portada, "miniatura")} alt="" loading="lazy" className="h-full w-full object-cover" />
        )}
      </Link>
      <div className="min-w-0 space-y-1">
        <h2 className="font-semibold">
          <Link to={`/recetas/${receta.id}`} className="hover:text-orange-700">{receta.nombre}</Link>
        </h2>
        <p className="text-sm text-stone-500">
          de {mostrarNick(receta.autor.nick)} · {receta.porcionesBase} porciones
        </p>
        <ListaTags tags={receta.tags} />
      </div>
    </article>
  );
}
