import { useParams, useSearchParams } from "react-router";

import { ErrorDeApi } from "../../api/cliente";
import { mostrarNick } from "../../shared/reglas/nick";
import { claseBotonSecundario } from "../../shared/ui/estilos";
import { PaginaNoEncontrada } from "../../app/PaginaNoEncontrada";
import { useYo } from "../auth/useYo";
import { useColeccionesDeUsuario } from "../colecciones/api";
import { TarjetaColeccion } from "../colecciones/TarjetaColeccion";
import { Cargando } from "../recetas/Estados";
import { GENERICO } from "../recetas/mensajes";
import { TarjetaReceta } from "../recetas/TarjetaReceta";
import { usePerfil, useRecetasDeUsuario } from "./api";

type Pestana = "recetas" | "colecciones";

function ErrorConReintento({ reintentar }: { reintentar: () => void }) {
  return (
    <div role="alert" className="space-y-2">
      <p className="text-red-700">{GENERICO}</p>
      <button type="button" onClick={reintentar} className="text-orange-700 underline">Reintentar</button>
    </div>
  );
}

function CargarMas({ hay, cargando, onCargar }: { hay: boolean; cargando: boolean; onCargar: () => void }) {
  if (!hay) return null;
  return (
    <button type="button" className={claseBotonSecundario} disabled={cargando} onClick={onCargar}>
      {cargando ? "Cargando…" : "Cargar más"}
    </button>
  );
}

function Recetas({ nick }: { nick: string }) {
  const consulta = useRecetasDeUsuario(nick, true);
  const recetas = consulta.data?.pages.flatMap((p) => p.recetas) ?? [];
  if (consulta.isPending) return <Cargando />;
  if (consulta.isError) return <ErrorConReintento reintentar={() => { void consulta.refetch(); }} />;
  if (recetas.length === 0) return <p role="status" className="text-stone-600">{mostrarNick(nick)} todavía no publicó recetas.</p>;
  return (
    <div className="space-y-3">
      <ul aria-label="Recetas públicas" className="grid gap-3 sm:grid-cols-2" aria-busy={consulta.isFetching}>
        {recetas.map((r) => <li key={r.id}><TarjetaReceta receta={r} conVisibilidad={false} /></li>)}
      </ul>
      <CargarMas hay={consulta.hasNextPage} cargando={consulta.isFetchingNextPage} onCargar={() => { void consulta.fetchNextPage(); }} />
    </div>
  );
}

function Colecciones({ nick }: { nick: string }) {
  const consulta = useColeccionesDeUsuario(nick, true);
  const colecciones = consulta.data?.pages.flatMap((p) => p.colecciones) ?? [];
  if (consulta.isPending) return <Cargando />;
  if (consulta.isError) return <ErrorConReintento reintentar={() => { void consulta.refetch(); }} />;
  if (colecciones.length === 0) return <p role="status" className="text-stone-600">{mostrarNick(nick)} todavía no tiene colecciones públicas.</p>;
  return (
    <div className="space-y-3">
      <ul aria-label="Colecciones públicas" className="grid gap-3 sm:grid-cols-2" aria-busy={consulta.isFetching}>
        {colecciones.map((c) => <li key={c.id}><TarjetaColeccion coleccion={c} conVisibilidad={false} /></li>)}
      </ul>
      <CargarMas hay={consulta.hasNextPage} cargando={consulta.isFetchingNextPage} onCargar={() => { void consulta.fetchNextPage(); }} />
    </div>
  );
}

function Perfil({ nick }: { nick: string }) {
  const perfil = usePerfil(nick);
  const yo = useYo();
  const [params, setParams] = useSearchParams();
  const pestana: Pestana = params.get("tab") === "colecciones" ? "colecciones" : "recetas";
  const elegir = (p: Pestana) => {
    setParams((actual) => {
      const n = new URLSearchParams(actual);
      if (p === "recetas") n.delete("tab");
      else n.set("tab", p);
      return n;
    }, { replace: true });
  };

  if (perfil.isPending) return <Cargando />;
  if (perfil.isError) {
    if (perfil.error instanceof ErrorDeApi && perfil.error.status === 404) {
      return (
        <div className="space-y-2">
          <h1 className="text-2xl font-semibold">Este perfil no existe</h1>
          <p role="alert" className="text-stone-700">No hay ninguna cuenta con el nick {mostrarNick(nick)}.</p>
        </div>
      );
    }
    return <ErrorConReintento reintentar={() => { void perfil.refetch(); }} />;
  }
  const p = perfil.data;
  const pestanas: { id: Pestana; texto: string }[] = [
    { id: "recetas", texto: `Recetas (${String(p.recetasPublicas)})` },
    { id: "colecciones", texto: `Colecciones (${String(p.coleccionesPublicas)})` },
  ];
  return (
    <section aria-labelledby="titulo-perfil" className="space-y-6">
      <header className="space-y-1">
        <div className="flex flex-wrap items-center gap-3">
          <h1 id="titulo-perfil" className="text-3xl font-semibold">{mostrarNick(p.nick)}</h1>
          {p.esSistema && (
            <span className="rounded-full border border-orange-300 bg-orange-50 px-2.5 py-0.5 text-sm font-medium text-orange-800">
              Cuenta oficial
            </span>
          )}
        </div>
        {yo.data?.nick === p.nick && (
          <p className="text-sm text-stone-600">Así ven tu perfil otras personas: solo lo que es público.</p>
        )}
      </header>
      <div role="tablist" aria-label="Contenido del perfil" className="flex gap-2 border-b border-stone-200">
        {pestanas.map((t) => (
          <button key={t.id} type="button" role="tab" id={`pestana-${t.id}`} aria-controls={`panel-${t.id}`}
            aria-selected={pestana === t.id}
            className={`-mb-px border-b-2 px-3 py-2 text-sm ${pestana === t.id ? "border-orange-700 font-semibold text-orange-800" : "border-transparent text-stone-600 hover:text-orange-700"}`}
            onClick={() => { elegir(t.id); }}>
            {t.texto}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`panel-${pestana}`} aria-labelledby={`pestana-${pestana}`}>
        {pestana === "recetas" ? <Recetas nick={p.nick} /> : <Colecciones nick={p.nick} />}
      </div>
    </section>
  );
}

/**
 * Ruta `/:arroba`: React Router no admite `/@:nick` (el parámetro tiene que ocupar
 * todo el segmento), así que el segmento entero llega acá y tiene que empezar con '@'.
 */
export function PaginaPerfil() {
  const { arroba = "" } = useParams();
  if (!arroba.startsWith("@") || arroba.length < 2) return <PaginaNoEncontrada />;
  const nick = arroba.slice(1).toLowerCase();
  return <Perfil key={nick} nick={nick} />;
}
