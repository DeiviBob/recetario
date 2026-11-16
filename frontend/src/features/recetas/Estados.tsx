import { Link } from "react-router";

import { esNoEncontrada, mensajeDeError } from "./mensajes";

export function Cargando() {
  return <p className="text-stone-500">Cargando…</p>;
}

/** Error al leer una receta: 404 = no existe o no la podés ver (sin distinguir, R8). */
export function ErrorReceta({ error, reintentar }: { error: unknown; reintentar: () => void }) {
  if (esNoEncontrada(error)) {
    return (
      <div className="space-y-2">
        <h1 className="text-2xl font-semibold">Receta no disponible</h1>
        <p role="alert" className="text-stone-700">
          Esta receta no existe o no está disponible.
        </p>
        <Link to="/" className="text-orange-700 underline">
          Ir a mis recetas
        </Link>
      </div>
    );
  }
  return (
    <div role="alert" className="space-y-2">
      <p className="text-red-700">{mensajeDeError(error)}</p>
      <button type="button" onClick={reintentar} className="text-orange-700 underline">
        Reintentar
      </button>
    </div>
  );
}
