import { useId, useState, type SyntheticEvent } from "react";
import { Link, useNavigate, useParams } from "react-router";

import { ErrorDeApi, type Coleccion, type ItemColeccion } from "../../api/cliente";
import { mostrarNick } from "../../shared/reglas/nick";
import { claseBotonIcono, claseBotonPrimario, claseBotonSecundario, claseCampo } from "../../shared/ui/estilos";
import { useYo } from "../auth/useYo";
import { TarjetaResultado } from "../busqueda/TarjetaResultado";
import { Cargando } from "../recetas/Estados";
import { EtiquetaVisibilidad } from "../recetas/Visibilidad";
import {
  DESCRIPCION_COLECCION_MAX,
  NOMBRE_COLECCION_MAX,
  useActualizarColeccion,
  useColeccion,
  useEliminarColeccion,
  useItemsColeccion,
  useMoverEnColeccion,
  useQuitarDeColeccion,
} from "./api";
import { mensajeDeColeccion } from "./mensajes";
import { cantidadDeRecetas } from "./textos";

function NoDisponible() {
  return (
    <div className="space-y-2">
      <h1 className="text-2xl font-semibold">Colección no disponible</h1>
      <p role="alert" className="text-stone-700">Esta colección no existe o no está disponible.</p>
      <Link to="/colecciones" className="text-orange-700 underline">Ir a mis colecciones</Link>
    </div>
  );
}

function ErrorConReintento({ error, reintentar }: { error: unknown; reintentar: () => void }) {
  return (
    <div role="alert" className="space-y-2">
      <p className="text-red-700">{mensajeDeColeccion(error)}</p>
      <button type="button" onClick={reintentar} className="text-orange-700 underline">Reintentar</button>
    </div>
  );
}

function esConflicto(error: unknown) {
  return error instanceof ErrorDeApi && error.codigo === "conflicto_version";
}

/** Editar nombre y descripción (el dueño). La visibilidad tiene su propio botón. */
function Formulario({ coleccion: c, onListo }: { coleccion: Coleccion; onListo: () => void }) {
  const id = useId();
  const actualizar = useActualizarColeccion(c.id);
  const [nombre, setNombre] = useState(c.nombre);
  const [descripcion, setDescripcion] = useState(c.descripcion ?? "");
  const enviar = (e: SyntheticEvent<HTMLFormElement>) => {
    e.preventDefault();
    actualizar.mutate(
      { nombre, descripcion: descripcion.trim() ? descripcion : null, visibilidad: c.visibilidad, version: c.version },
      { onSuccess: onListo },
    );
  };
  return (
    <form onSubmit={enviar} className="space-y-3 rounded-md border border-stone-200 bg-white p-4">
      <div className="space-y-1">
        <label htmlFor={`${id}-nombre`} className="block text-sm font-medium">Nombre</label>
        <input id={`${id}-nombre`} className={claseCampo} value={nombre} maxLength={NOMBRE_COLECCION_MAX} required
          onChange={(e) => { setNombre(e.target.value); }} />
      </div>
      <div className="space-y-1">
        <label htmlFor={`${id}-descripcion`} className="block text-sm font-medium">Descripción (opcional)</label>
        <textarea id={`${id}-descripcion`} className={claseCampo} rows={3} value={descripcion}
          maxLength={DESCRIPCION_COLECCION_MAX} onChange={(e) => { setDescripcion(e.target.value); }} />
      </div>
      {actualizar.isError && <ErrorEdicion error={actualizar.error} />}
      <div className="flex gap-2">
        <button type="submit" className={claseBotonPrimario} disabled={actualizar.isPending}>
          {actualizar.isPending ? "Guardando…" : "Guardar"}
        </button>
        <button type="button" className={claseBotonSecundario} onClick={onListo}>Cancelar</button>
      </div>
    </form>
  );
}

/** Error al guardar. Con 409 (otro dispositivo guardó antes) se ofrece recargar. */
function ErrorEdicion({ error }: { error: unknown }) {
  return (
    <div role="alert" className="space-y-1 text-sm text-red-700">
      <p>{mensajeDeColeccion(error)}</p>
      {esConflicto(error) && (
        <button type="button" className="text-orange-700 underline" onClick={() => { window.location.reload(); }}>
          Recargar
        </button>
      )}
    </div>
  );
}

function Acciones({ coleccion: c, onEditar }: { coleccion: Coleccion; onEditar: () => void }) {
  const navegar = useNavigate();
  const actualizar = useActualizarColeccion(c.id);
  const eliminar = useEliminarColeccion(c.id);
  const publica = c.visibilidad === "publica";
  const error = actualizar.error ?? eliminar.error;
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-2">
        <button type="button" className={claseBotonSecundario} onClick={onEditar}>Editar</button>
        <button type="button" className={claseBotonSecundario} disabled={actualizar.isPending}
          onClick={() => {
            actualizar.mutate({ nombre: c.nombre, descripcion: c.descripcion, visibilidad: publica ? "privada" : "publica", version: c.version });
          }}>
          {publica ? "Hacer privada" : "Hacer pública"}
        </button>
        <button type="button" className={`${claseBotonSecundario} text-red-700`} disabled={eliminar.isPending}
          onClick={() => {
            if (!window.confirm(`¿Borrar la colección «${c.nombre}»? Las recetas no se borran.`)) return;
            eliminar.mutate(undefined, { onSuccess: () => { void navegar("/colecciones", { replace: true }); } });
          }}>
          Borrar
        </button>
      </div>
      {error && <ErrorEdicion error={error} />}
    </div>
  );
}

interface PropsItem {
  item: ItemColeccion;
  posicion: number;
  total: number;
  coleccionId: string;
  esMia: boolean;
}

function Item({ item, posicion, total, coleccionId, esMia }: PropsItem) {
  const quitar = useQuitarDeColeccion(coleccionId);
  const mover = useMoverEnColeccion(coleccionId);
  const recetaId = item.recetaId;
  const nombre = item.receta?.nombre ?? "receta no disponible";
  const error = quitar.error ?? mover.error;
  return (
    <li className="space-y-1">
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          {item.disponible && item.receta ? (
            <TarjetaResultado receta={item.receta} />
          ) : (
            // R8: sin nombre ni datos de la receta.
            <div className="rounded-md border border-dashed border-stone-300 bg-stone-50 p-3 text-stone-600">
              Receta no disponible
            </div>
          )}
        </div>
        {esMia && recetaId && (
          <div className="flex shrink-0 flex-col gap-1">
            {item.disponible && (
              <>
                <button type="button" className={claseBotonIcono} aria-label={`Subir «${nombre}»`}
                  disabled={posicion === 0 || mover.isPending}
                  onClick={() => { mover.mutate({ recetaId, posicion: posicion - 1 }); }}>↑</button>
                <button type="button" className={claseBotonIcono} aria-label={`Bajar «${nombre}»`}
                  disabled={posicion === total - 1 || mover.isPending}
                  onClick={() => { mover.mutate({ recetaId, posicion: posicion + 1 }); }}>↓</button>
              </>
            )}
            <button type="button" className={claseBotonIcono} disabled={quitar.isPending}
              aria-label={item.disponible ? `Quitar «${nombre}»` : "Quitar"}
              onClick={() => { quitar.mutate(recetaId); }}>
              Quitar
            </button>
          </div>
        )}
      </div>
      {error && <p role="alert" className="text-sm text-red-700">{mensajeDeColeccion(error)}</p>}
    </li>
  );
}

function Items({ coleccion: c, esMia }: { coleccion: Coleccion; esMia: boolean }) {
  const consulta = useItemsColeccion(c.id);
  const items = consulta.data?.pages.flatMap((p) => p.recetas) ?? [];
  if (consulta.isPending) return <Cargando />;
  if (consulta.isError) return <ErrorConReintento error={consulta.error} reintentar={() => { void consulta.refetch(); }} />;
  if (items.length === 0) {
    return (
      <div className="rounded-md border border-dashed border-stone-300 p-6 text-center">
        <p className="text-stone-700">Todavía no hay recetas en esta colección.</p>
        {esMia && (
          <p className="text-sm text-stone-500">
            Agregalas desde cada receta con «Agregar a colección». <Link to="/explorar" className="text-orange-700 underline">Explorar recetas</Link>
          </p>
        )}
      </div>
    );
  }
  return (
    <div className="space-y-3">
      <ul aria-label="Recetas de la colección" className="space-y-3" aria-busy={consulta.isFetching}>
        {items.map((it, i) => (
          // Una no disponible para otra persona no trae id: la posición la identifica.
          <Item key={it.recetaId ?? `no-disponible-${String(i)}`} item={it} posicion={i}
            total={c.cantidadRecetas} coleccionId={c.id} esMia={esMia} />
        ))}
      </ul>
      {consulta.hasNextPage && (
        <button type="button" className={claseBotonSecundario} disabled={consulta.isFetchingNextPage}
          onClick={() => { void consulta.fetchNextPage(); }}>
          {consulta.isFetchingNextPage ? "Cargando…" : "Cargar más"}
        </button>
      )}
    </div>
  );
}

function Detalle({ coleccion: c, esMia }: { coleccion: Coleccion; esMia: boolean }) {
  const [editando, setEditando] = useState(false);
  return (
    <article className="space-y-6">
      <header className="space-y-2">
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="text-3xl font-semibold">{c.nombre}</h1>
          <EtiquetaVisibilidad visibilidad={c.visibilidad} />
        </div>
        <p className="text-sm text-stone-500">
          de <Link to={`/@${c.autor.nick}`} className="hover:text-orange-700">{mostrarNick(c.autor.nick)}</Link>
          {" · "}{cantidadDeRecetas(c.cantidadRecetas)}
        </p>
        {c.descripcion && <p className="whitespace-pre-line text-stone-700">{c.descripcion}</p>}
        {esMia && c.visibilidad === "publica" && (
          <p className="text-sm text-stone-500">
            Otras personas ven esta colección. Las recetas privadas que agregues solo las ves vos; para el resto aparecen como «Receta no disponible».
          </p>
        )}
        {esMia && (editando
          ? <Formulario coleccion={c} onListo={() => { setEditando(false); }} />
          : <Acciones coleccion={c} onEditar={() => { setEditando(true); }} />)}
      </header>
      <Items coleccion={c} esMia={esMia} />
    </article>
  );
}

export function PaginaColeccion() {
  const { id = "" } = useParams();
  const coleccion = useColeccion(id);
  const yo = useYo();
  if (coleccion.isPending) return <Cargando />;
  if (coleccion.isError) {
    if (coleccion.error instanceof ErrorDeApi && coleccion.error.status === 404) return <NoDisponible />;
    return <ErrorConReintento error={coleccion.error} reintentar={() => { void coleccion.refetch(); }} />;
  }
  return <Detalle key={coleccion.data.id} coleccion={coleccion.data} esMia={yo.data?.id === coleccion.data.usuarioId} />;
}
