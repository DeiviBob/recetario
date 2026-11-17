import { Link } from "react-router";

import { mostrarNick } from "../reglas/nick";

/** Nick con el que se muestran las recetas de cuentas eliminadas (ARQUITECTURA §9). */
export const NICK_ANONIMO = "anonimo";

/**
 * El autor de una receta o colección, con enlace a su perfil. `@anonimo` no tiene perfil
 * (junta recetas de muchas cuentas eliminadas; `/@anonimo` es 404): va como texto.
 */
export function EnlaceAutor({ nick }: { nick: string }) {
  if (nick === NICK_ANONIMO) return <span>{mostrarNick(nick)}</span>;
  return (
    <Link to={`/@${nick}`} className="hover:text-orange-700">
      {mostrarNick(nick)}
    </Link>
  );
}
