import { useId, useRef, useState, type SyntheticEvent } from "react";
import { Link, useLocation } from "react-router";
import { useQueryClient } from "@tanstack/react-query";

import type { Coleccion } from "../../api/cliente";
import { useDialogo } from "../../shared/hooks/useDialogo";
import { claseBotonPrimario, claseBotonSecundario, claseCampo } from "../../shared/ui/estilos";
import { useYo } from "../auth/useYo";
import { EtiquetaVisibilidad } from "../recetas/Visibilidad";
import {
  CLAVES_COLECCIONES,
  COLECCIONES_MAX,
  NOMBRE_COLECCION_MAX,
  useAgregarOQuitar,
  useColeccionesParaReceta,
  useCrearYAgregar,
} from "./api";
import { mensajeDeColeccion } from "./mensajes";

interface Props {
  recetaId: string;
  nombre: string;
}

/**
 * "Agregar a colección" en el detalle de una receta (propia o pública ajena). Sin
 * sesión, un enlace para ingresar y volver a la receta.
 */
export function AgregarAColeccion({ recetaId, nombre }: Props) {
  const yo = useYo();
  const ubicacion = useLocation();
  const [abierto, setAbierto] = useState(false);
  if (yo.isPending || yo.isError) return null;
  if (!yo.data) {
    const volver = encodeURIComponent(ubicacion.pathname + ubicacion.search);
    return (
      <Link to={`/ingresar?volver=${volver}`} className="text-sm text-orange-700 underline">
        Ingresá para guardarla en una colección
      </Link>
    );
  }
  return (
    <>
      <button type="button" className={claseBotonSecundario} aria-haspopup="dialog"
        onClick={() => { setAbierto(true); }}>
        Agregar a colección
      </button>
      {abierto && <Dialogo recetaId={recetaId} nombre={nombre} onCerrar={() => { setAbierto(false); }} />}
    </>
  );
}

function Dialogo({ recetaId, nombre, onCerrar }: Props & { onCerrar: () => void }) {
  const id = useId();
  const cliente = useQueryClient();
  const colecciones = useColeccionesParaReceta(recetaId, true);
  const cerrar = () => {
    // Al cerrar se refrescan las listas y contadores de colecciones que cambiaron.
    void cliente.invalidateQueries({ queryKey: CLAVES_COLECCIONES.todas });
    onCerrar();
  };
  const { ref, onKeyDown } = useDialogo(cerrar);

  return (
    <div className="fixed inset-0 z-30 flex items-center justify-center bg-stone-900/40 p-4"
      onClick={(e) => { if (e.target === e.currentTarget) cerrar(); }}>
      <div ref={ref} role="dialog" aria-modal="true" aria-labelledby={`${id}-titulo`} onKeyDown={onKeyDown}
        className="flex max-h-[90dvh] w-full max-w-md flex-col gap-4 rounded-lg bg-white p-5 shadow-lg">
        <div className="flex items-start justify-between gap-2">
          <h2 id={`${id}-titulo`} className="font-semibold">Agregar «{nombre}» a una colección</h2>
          <button type="button" className={claseBotonSecundario} onClick={cerrar}>Cerrar</button>
        </div>
        <div className="min-h-0 overflow-y-auto">
          {colecciones.isPending && <p className="text-stone-500">Cargando…</p>}
          {colecciones.isError && (
            <div role="alert" className="space-y-2">
              <p className="text-red-700">{mensajeDeColeccion(colecciones.error)}</p>
              <button type="button" className="text-orange-700 underline" onClick={() => { void colecciones.refetch(); }}>
                Reintentar
              </button>
            </div>
          )}
          {colecciones.isSuccess && colecciones.data.length === 0 && (
            <p className="text-stone-600">Todavía no tenés colecciones.</p>
          )}
          {colecciones.isSuccess && colecciones.data.length > 0 && (
            <ul aria-label="Mis colecciones" className="space-y-1">
              {colecciones.data.map((c) => <Fila key={c.id} coleccion={c} recetaId={recetaId} />)}
            </ul>
          )}
        </div>
        {colecciones.isSuccess && (
          <NuevaColeccion recetaId={recetaId} llena={colecciones.data.length >= COLECCIONES_MAX} />
        )}
      </div>
    </div>
  );
}

/**
 * Una colección con su casilla. Se marca enseguida (optimista) y, si la API falla,
 * vuelve a lo que dice el servidor.
 */
function Fila({ coleccion: c, recetaId }: { coleccion: Coleccion; recetaId: string }) {
  const id = useId();
  const cliente = useQueryClient();
  const cambio = useAgregarOQuitar();
  const [optimista, setOptimista] = useState<boolean | null>(null);
  const marcada = optimista ?? c.contieneReceta ?? false;

  const alternar = () => {
    const agregar = !marcada;
    setOptimista(agregar);
    cambio.mutate({ coleccionId: c.id, recetaId, agregar }, {
      onSuccess: () => {
        cliente.setQueryData<Coleccion[]>(CLAVES_COLECCIONES.paraReceta(recetaId), (lista) =>
          lista?.map((x) => (x.id === c.id ? { ...x, contieneReceta: agregar } : x)));
      },
      onSettled: () => { setOptimista(null); },
    });
  };

  return (
    <li className="rounded-md px-2 py-1.5 hover:bg-stone-50">
      <div className="flex items-center gap-3">
        <input id={id} type="checkbox" className="h-4 w-4 accent-orange-700" checked={marcada}
          disabled={cambio.isPending} aria-describedby={cambio.isError ? `${id}-error` : undefined}
          onChange={alternar} />
        <label htmlFor={id} className="flex flex-1 items-center justify-between gap-2">
          <span>{c.nombre}</span>
          <EtiquetaVisibilidad visibilidad={c.visibilidad} />
        </label>
      </div>
      {cambio.isError && (
        <p id={`${id}-error`} role="alert" className="pl-7 text-sm text-red-700">{mensajeDeColeccion(cambio.error)}</p>
      )}
    </li>
  );
}

/** Crea una colección nueva (privada) y le agrega la receta enseguida. */
function NuevaColeccion({ recetaId, llena }: { recetaId: string; llena: boolean }) {
  const id = useId();
  const crear = useCrearYAgregar(recetaId);
  const [nombre, setNombre] = useState("");
  const campo = useRef<HTMLInputElement>(null);

  const enviar = (e: SyntheticEvent<HTMLFormElement>) => {
    e.preventDefault();
    const limpio = nombre.trim();
    if (!limpio) {
      campo.current?.focus();
      return;
    }
    crear.mutate(limpio, { onSuccess: () => { setNombre(""); } });
  };

  if (llena) {
    return <p className="text-sm text-stone-600">Llegaste al máximo de {COLECCIONES_MAX} colecciones.</p>;
  }
  return (
    <form onSubmit={enviar} className="space-y-2 border-t border-stone-200 pt-4">
      <label htmlFor={id} className="block text-sm font-medium">Nueva colección</label>
      <div className="flex gap-2">
        <input ref={campo} id={id} className={claseCampo} value={nombre} maxLength={NOMBRE_COLECCION_MAX}
          placeholder="Ej.: Para el finde" aria-invalid={crear.isError ? true : undefined}
          onChange={(e) => { setNombre(e.target.value); }} />
        <button type="submit" className={`${claseBotonPrimario} shrink-0`} disabled={crear.isPending}>
          {crear.isPending ? "Creando…" : "Crear y agregar"}
        </button>
      </div>
      {crear.isError && <p role="alert" className="text-sm text-red-700">{mensajeDeColeccion(crear.error)}</p>}
    </form>
  );
}
