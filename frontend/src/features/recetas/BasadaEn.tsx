import { Link } from "react-router";

import type { Receta } from "../../api/cliente";
import { EnlaceAutor } from "../../shared/ui/EnlaceAutor";

/**
 * "Basada en … de @nick" en el detalle de una copia. Si quien mira ya no puede ver la
 * original (privada o borrada), sin nombre ni autor (R8): la API tampoco los manda.
 */
export function BasadaEn({ receta }: { receta: Receta }) {
  const resuelta = receta.basadaEnResuelta;
  if (!resuelta) return null;
  if (!resuelta.disponible || !receta.basadaEn) {
    return (
      <p className="text-sm text-stone-600" data-testid="basada-en">
        Basada en una receta no disponible
      </p>
    );
  }
  return (
    <p className="text-sm text-stone-600" data-testid="basada-en">
      Basada en{" "}
      <Link to={`/recetas/${receta.basadaEn.recetaId}`} className="text-orange-700 underline">
        {resuelta.nombre}
      </Link>
      {resuelta.autor && (
        <>
          {" "}de <EnlaceAutor nick={resuelta.autor.nick} />
        </>
      )}
    </p>
  );
}
