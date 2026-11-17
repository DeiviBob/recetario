import { Link } from "react-router";

import type { Coleccion } from "../../api/cliente";
import { EtiquetaVisibilidad } from "../recetas/Visibilidad";
import { cantidadDeRecetas } from "./textos";

/** Una colección en una lista (mis colecciones, perfil). */
export function TarjetaColeccion({ coleccion: c, conVisibilidad = true }: { coleccion: Coleccion; conVisibilidad?: boolean }) {
  return (
    <article className="space-y-1 rounded-md border border-stone-200 bg-white p-4 hover:border-orange-400">
      <div className="flex items-start justify-between gap-2">
        <h2 className="font-semibold">
          <Link to={`/colecciones/${c.id}`} className="hover:text-orange-700">{c.nombre}</Link>
        </h2>
        {conVisibilidad && <EtiquetaVisibilidad visibilidad={c.visibilidad} />}
      </div>
      {c.descripcion && <p className="line-clamp-2 text-sm text-stone-600">{c.descripcion}</p>}
      <p className="text-sm text-stone-500">{cantidadDeRecetas(c.cantidadRecetas)}</p>
    </article>
  );
}
