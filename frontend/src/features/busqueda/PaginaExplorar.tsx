import { useEffect, useId, useState, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router";

import { useDebounce } from "../../shared/hooks/useDebounce";
import { mostrarNick } from "../../shared/reglas/nick";
import { claseCampo } from "../../shared/ui/estilos";
import { Q_MIN, useBuscarRecetas, useBuscarUsuarios } from "./api";
import { mensajeDeBusqueda } from "./mensajes";
import { Paginador } from "./Paginador";
import { TarjetaResultado } from "./TarjetaResultado";

type Pestana = "recetas" | "usuarios";
const PAGINAS_MAX = 10;
export const DEMORA_BUSQUEDA_MS = 250;

function leerPagina(valor: string | null): number {
  const n = Number(valor);
  return Number.isInteger(n) && n >= 1 && n <= PAGINAS_MAX ? n : 1;
}

/**
 * /explorar: búsqueda pública de recetas y usuarios. El estado vive en la URL
 * (?q=&tab=&pagina=) para poder compartirla y volver atrás; el campo espera 250 ms
 * sin cambios antes de buscar.
 */
export function PaginaExplorar() {
  const id = useId();
  const [params, setParams] = useSearchParams();
  const q = params.get("q") ?? "";
  const pestana: Pestana = params.get("tab") === "usuarios" ? "usuarios" : "recetas";
  const pagina = leerPagina(params.get("pagina"));
  const [texto, setTexto] = useState(q);
  const demorado = useDebounce(texto, DEMORA_BUSQUEDA_MS);

  useEffect(() => {
    if (demorado.trim() === q) return;
    setParams((p) => {
      const n = new URLSearchParams(p);
      if (demorado.trim()) n.set("q", demorado.trim());
      else n.delete("q");
      n.delete("pagina");
      return n;
    }, { replace: true });
  }, [demorado, q, setParams]);

  const cambiar = (cambios: Record<string, string | null>) => {
    setParams((p) => {
      const n = new URLSearchParams(p);
      for (const [k, v] of Object.entries(cambios)) {
        if (v === null) n.delete(k);
        else n.set(k, v);
      }
      return n;
    });
  };

  return (
    <section aria-labelledby={`${id}-titulo`} className="space-y-6">
      <h1 id={`${id}-titulo`} className="text-2xl font-semibold">Explorar</h1>
      <div className="space-y-1">
        <label htmlFor={`${id}-q`} className="block text-sm font-medium">
          Buscar {pestana === "recetas" ? "recetas públicas" : "usuarios"}
        </label>
        <input id={`${id}-q`} type="search" value={texto} autoComplete="off" className={claseCampo}
          placeholder={pestana === "recetas" ? "Un plato, un ingrediente o un #tag" : "@nick"}
          onChange={(e) => { setTexto(e.target.value); }} />
      </div>
      <div role="tablist" aria-label="Qué buscar" className="flex gap-2 border-b border-stone-200">
        {(["recetas", "usuarios"] as const).map((t) => (
          <button key={t} type="button" role="tab" id={`${id}-tab-${t}`} aria-selected={pestana === t}
            aria-controls={`${id}-panel`}
            className={`-mb-px border-b-2 px-3 py-2 text-sm font-medium ${pestana === t ? "border-orange-700 text-orange-800" : "border-transparent text-stone-600 hover:text-stone-900"}`}
            onClick={() => { cambiar({ tab: t === "recetas" ? null : t, pagina: null }); }}>
            {t === "recetas" ? "Recetas" : "Usuarios"}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`${id}-panel`} aria-labelledby={`${id}-tab-${pestana}`}>
        {pestana === "recetas" ? (
          <ResultadosRecetas q={q} pagina={pagina} onPagina={(p) => { cambiar({ pagina: p === 1 ? null : String(p) }); }} />
        ) : (
          <ResultadosUsuarios q={q} />
        )}
      </div>
    </section>
  );
}

function Estado({ children, alerta = false }: { children: ReactNode; alerta?: boolean }) {
  return <p role={alerta ? "alert" : "status"} className={alerta ? "text-red-700" : "text-stone-600"}>{children}</p>;
}

function ResultadosRecetas({ q, pagina, onPagina }: { q: string; pagina: number; onPagina: (p: number) => void }) {
  const r = useBuscarRecetas(q, pagina);
  if (q.trim().length < Q_MIN) return <Estado>Escribí lo que buscás: un plato, un ingrediente o un #tag.</Estado>;
  if (r.isPending) return <Estado>Buscando…</Estado>;
  if (r.isError) return <Estado alerta>{mensajeDeBusqueda(r.error)}</Estado>;
  if (r.data.recetas.length === 0) return <Estado>No encontramos recetas públicas para «{q}».</Estado>;
  return (
    <div className="space-y-4" aria-busy={r.isFetching}>
      {r.data.correccion && (
        <p role="status" className="text-sm text-stone-600">
          No encontramos «{q}». Mostrando resultados para <strong>«{r.data.correccion}»</strong>.
        </p>
      )}
      <ul aria-label="Recetas encontradas" className="space-y-3">
        {r.data.recetas.map((x) => <li key={x.id}><TarjetaResultado receta={x} /></li>)}
      </ul>
      <Paginador pagina={r.data.pagina} haySiguiente={r.data.haySiguiente} onCambiar={onPagina} />
    </div>
  );
}

function ResultadosUsuarios({ q }: { q: string }) {
  const r = useBuscarUsuarios(q);
  if (q.trim().replace(/^@/, "").length < Q_MIN) return <Estado>Escribí al menos 2 letras del nick.</Estado>;
  if (r.isPending) return <Estado>Buscando…</Estado>;
  if (r.isError) return <Estado alerta>{mensajeDeBusqueda(r.error)}</Estado>;
  if (r.data.usuarios.length === 0) return <Estado>No encontramos usuarios para «{q}».</Estado>;
  return (
    <ul aria-label="Usuarios encontrados" className="space-y-2">
      {r.data.usuarios.map((u) => (
        <li key={u.nick}>
          <Link to={`/@${u.nick}`}
            className="block rounded-md border border-stone-200 bg-white px-3 py-2 font-medium hover:border-orange-400 hover:text-orange-700">
            {mostrarNick(u.nick)}
          </Link>
        </li>
      ))}
    </ul>
  );
}
