import { mensajeDe } from "../mensajes";

export function ErrorCampo({ id, codigo }: { id: string; codigo: string | undefined }) {
  if (!codigo) return null;
  return (
    <p id={id} className="text-sm text-red-700">
      {mensajeDe(codigo)}
    </p>
  );
}
