import { claseBotonSecundario } from "../../shared/ui/estilos";

interface Props {
  pagina: number;
  haySiguiente: boolean;
  onCambiar: (pagina: number) => void;
}

/** Anterior / siguiente para la búsqueda con ranking (hasta 10 páginas, ARQUITECTURA §6). */
export function Paginador({ pagina, haySiguiente, onCambiar }: Props) {
  if (pagina === 1 && !haySiguiente) return null;
  return (
    <nav aria-label="Páginas" className="flex items-center gap-3">
      <button type="button" className={claseBotonSecundario} disabled={pagina <= 1}
        onClick={() => { onCambiar(pagina - 1); }}>
        Anterior
      </button>
      <span className="text-sm text-stone-600">Página {pagina}</span>
      <button type="button" className={claseBotonSecundario} disabled={!haySiguiente}
        onClick={() => { onCambiar(pagina + 1); }}>
        Siguiente
      </button>
    </nav>
  );
}
