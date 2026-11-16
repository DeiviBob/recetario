import type { Visibilidad } from "../../api/cliente";

export function EtiquetaVisibilidad({ visibilidad }: { visibilidad: Visibilidad }) {
  const publica = visibilidad === "publica";
  return (
    <span data-testid="visibilidad"
      className={`rounded-full px-2 py-0.5 text-xs font-medium ${publica ? "bg-green-100 text-green-800" : "bg-stone-200 text-stone-700"}`}>
      {publica ? "Pública" : "Privada"}
    </span>
  );
}
