import { Link } from "react-router";

export function PaginaNoEncontrada() {
  return (
    <section className="space-y-2">
      <h1 className="text-2xl font-semibold">No encontramos esta página</h1>
      <Link to="/" className="text-orange-700 underline">
        Volver al inicio
      </Link>
    </section>
  );
}
