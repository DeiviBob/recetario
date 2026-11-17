import { Link } from "react-router";

import type { ResumenReceta } from "../../api/cliente";
import { ListaTags } from "../../shared/ui/Tag";
import { urlMedia } from "../../shared/ui/urlMedia";
import { EtiquetaVisibilidad } from "./Visibilidad";

/** Tarjeta de una receta en una grilla ("Mis recetas", perfil). */
export function TarjetaReceta({ receta: r, conVisibilidad = true }: { receta: ResumenReceta; conVisibilidad?: boolean }) {
  // El enlace cubre portada y nombre; los tags son enlaces aparte (no se anidan links).
  return (
    <article className="overflow-hidden rounded-md border border-stone-200 bg-white hover:border-orange-400">
      <Link to={`/recetas/${r.id}`} className="block">
        {/* Alto fijo con o sin portada: las tarjetas no saltan al cargar la imagen. */}
        <div className="aspect-[4/3] bg-stone-100">
          {r.portada && (
            <img src={urlMedia(r.portada, "miniatura")} alt="" loading="lazy" data-testid="portada"
              className="h-full w-full object-cover" />
          )}
        </div>
        <div className="flex items-start justify-between gap-2 px-4 pt-3">
          <h2 className="font-semibold">{r.nombre}</h2>
          {conVisibilidad && <EtiquetaVisibilidad visibilidad={r.visibilidad} />}
        </div>
        <p className="px-4 text-sm text-stone-500">{r.porcionesBase} porciones</p>
      </Link>
      <div className="px-4 pb-3 pt-2">
        <ListaTags tags={r.tags} />
      </div>
    </article>
  );
}
