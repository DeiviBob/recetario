import { useId, useState, type SyntheticEvent } from "react";

import { claseBotonPrimario, claseBotonSecundario, claseCampo } from "../../shared/ui/estilos";
import { Cargando } from "../recetas/Estados";
import { NOMBRE_COLECCION_MAX, useCrearColeccion, useMisColecciones } from "./api";
import { mensajeDeColeccion } from "./mensajes";
import { TarjetaColeccion } from "./TarjetaColeccion";

function NuevaColeccion() {
  const id = useId();
  const crear = useCrearColeccion();
  const [nombre, setNombre] = useState("");
  const enviar = (e: SyntheticEvent<HTMLFormElement>) => {
    e.preventDefault();
    const limpio = nombre.trim();
    if (!limpio) return;
    crear.mutate({ nombre: limpio }, { onSuccess: () => { setNombre(""); } });
  };
  return (
    <form onSubmit={enviar} className="space-y-2">
      <label htmlFor={id} className="sr-only">Nombre de la colección nueva</label>
      <div className="flex gap-2">
        <input id={id} className={claseCampo} value={nombre} maxLength={NOMBRE_COLECCION_MAX}
          placeholder="Nueva colección, ej.: Para el finde" aria-invalid={crear.isError ? true : undefined}
          onChange={(e) => { setNombre(e.target.value); }} />
        <button type="submit" className={`${claseBotonPrimario} shrink-0`} disabled={crear.isPending || !nombre.trim()}>
          {crear.isPending ? "Creando…" : "Crear colección"}
        </button>
      </div>
      {crear.isError && <p role="alert" className="text-sm text-red-700">{mensajeDeColeccion(crear.error)}</p>}
      <p className="text-sm text-stone-500">Las colecciones nuevas son privadas. Después podés hacerlas públicas.</p>
    </form>
  );
}

export function PaginaMisColecciones() {
  const consulta = useMisColecciones();
  const colecciones = consulta.data?.pages.flatMap((p) => p.colecciones) ?? [];
  return (
    <section aria-labelledby="titulo-mis-colecciones" className="space-y-6">
      <h1 id="titulo-mis-colecciones" className="text-2xl font-semibold">Mis colecciones</h1>
      <NuevaColeccion />
      {consulta.isPending && <Cargando />}
      {consulta.isError && (
        <div role="alert" className="space-y-2">
          <p className="text-red-700">{mensajeDeColeccion(consulta.error)}</p>
          <button type="button" onClick={() => { void consulta.refetch(); }} className="text-orange-700 underline">
            Reintentar
          </button>
        </div>
      )}
      {consulta.isSuccess && colecciones.length === 0 && (
        <div className="rounded-md border border-dashed border-stone-300 p-6 text-center">
          <p className="text-stone-700">Todavía no tenés colecciones.</p>
          <p className="text-sm text-stone-500">Creá una arriba, o desde una receta con «Agregar a colección».</p>
        </div>
      )}
      {colecciones.length > 0 && (
        <ul className="grid gap-3 sm:grid-cols-2" aria-busy={consulta.isFetching}>
          {colecciones.map((c) => <li key={c.id}><TarjetaColeccion coleccion={c} /></li>)}
        </ul>
      )}
      {consulta.hasNextPage && (
        <button type="button" className={claseBotonSecundario} disabled={consulta.isFetchingNextPage}
          onClick={() => { void consulta.fetchNextPage(); }}>
          {consulta.isFetchingNextPage ? "Cargando…" : "Cargar más"}
        </button>
      )}
    </section>
  );
}
