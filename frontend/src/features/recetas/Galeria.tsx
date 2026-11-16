import { useState } from "react";

import type { Receta } from "../../api/cliente";
import { urlMedia } from "../../shared/ui/urlMedia";

/** Fotos del detalle: la elegida en tamaño pantalla (al entrar, la portada) y las demás en miniatura. */
export function Galeria({ receta }: { receta: Receta }) {
  const [elegida, setElegida] = useState(0);
  const fotos = receta.fotos;
  const actual = fotos[elegida] ?? fotos[0];
  if (!actual) return null;
  const alt = (i: number) => fotos[i]?.descripcion ?? `Foto ${String(i + 1)} de ${receta.nombre}`;
  return (
    <section aria-label="Fotos" className="space-y-2">
      <figure className="space-y-1">
        <img src={urlMedia(actual.mediaId, "pantalla")} alt={alt(fotos.indexOf(actual))}
          className="max-h-[32rem] w-full rounded-md bg-stone-100 object-contain" />
        {actual.descripcion && <figcaption className="text-sm text-stone-600">{actual.descripcion}</figcaption>}
      </figure>
      {fotos.length > 1 && (
        <ul className="flex flex-wrap gap-2">
          {fotos.map((f, i) => (
            <li key={f.id}>
              <button type="button" aria-label={`Ver ${alt(i)}`} aria-pressed={f === actual}
                className={`rounded border-2 ${f === actual ? "border-orange-600" : "border-transparent"}`}
                onClick={() => { setElegida(i); }}>
                <img src={urlMedia(f.mediaId, "miniatura")} alt="" width={64} height={64}
                  loading="lazy" className="h-16 w-16 rounded object-cover" />
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
