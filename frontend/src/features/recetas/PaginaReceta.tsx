import { Fragment, useState } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router";

import type { Receta } from "../../api/cliente";
import { cantidadMostrada } from "../../shared/reglas/escalado";
import { agruparPorSeccion } from "../../shared/reglas/secciones";
import { claseBotonSecundario } from "../../shared/ui/estilos";
import { ListaTags } from "../../shared/ui/Tag";
import { useYo } from "../auth/useYo";
import { AgregarAColeccion } from "../colecciones/AgregarAColeccion";
import { useCambiarVisibilidad, useEliminarReceta, useReceta } from "./api";
import { DialogoEnUso } from "./DialogoEnUso";
import { detalleEnUso } from "./enUso";
import { Cargando, ErrorReceta } from "./Estados";
import { mensajeDeError } from "./mensajes";
import { avisosDelEstado } from "./avisos";
import { AvisoCiclo, EstaRecetaUsa, UsadaEn } from "./Referencias";
import { SelectorPorciones } from "./SelectorPorciones";
import { TextoConReferencias } from "./TextoConReferencias";
import { EtiquetaVisibilidad } from "./Visibilidad";
import { Galeria } from "./Galeria";
import { BasadaEn } from "./BasadaEn";
import { GuardarCopia } from "./GuardarCopia";
import { EnlaceAutor } from "../../shared/ui/EnlaceAutor";

function Acciones({ receta }: { receta: Receta }) {
  const navegar = useNavigate();
  const visibilidad = useCambiarVisibilidad(receta.id);
  const eliminar = useEliminarReceta(receta.id);
  const publica = receta.visibilidad === "publica";
  // 409 receta_en_uso: se pide confirmación con el diálogo (R7 y al pasar a privada).
  const enUsoBorrar = detalleEnUso(eliminar.error);
  const enUsoPrivada = detalleEnUso(visibilidad.error);
  const error = (enUsoPrivada ? null : visibilidad.error) ?? (enUsoBorrar ? null : eliminar.error);
  const borrar = (confirmar: boolean) => {
    eliminar.mutate({ confirmar }, {
      onSuccess: () => {
        void navegar("/", { replace: true });
      },
    });
  };
  const cambiarVisibilidad = (confirmar: boolean) => {
    visibilidad.mutate({ visibilidad: publica ? "privada" : "publica", version: receta.version, confirmar });
  };
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-2">
        <Link to={`/recetas/${receta.id}/editar`} className={claseBotonSecundario}>
          Editar
        </Link>
        <button type="button" className={claseBotonSecundario} disabled={visibilidad.isPending}
          onClick={() => { cambiarVisibilidad(false); }}>
          {publica ? "Hacer privada" : "Hacer pública"}
        </button>
        <button type="button" className={`${claseBotonSecundario} text-red-700`} disabled={eliminar.isPending}
          onClick={() => {
            if (!window.confirm(`¿Borrar «${receta.nombre}»? No se puede deshacer.`)) return;
            borrar(false);
          }}>
          Borrar
        </button>
      </div>
      {error && (
        <p role="alert" className="text-sm text-red-700">
          {mensajeDeError(error)}
          {visibilidad.error ? " Recargá la página para ver la última versión." : ""}
        </p>
      )}
      {enUsoBorrar && (
        <DialogoEnUso accion="borrar" nombre={receta.nombre} detalle={enUsoBorrar} ocupado={eliminar.isPending}
          onCancelar={() => { eliminar.reset(); }}
          onConfirmar={() => { borrar(true); }} />
      )}
      {enUsoPrivada && (
        <DialogoEnUso accion="privada" nombre={receta.nombre} detalle={enUsoPrivada} ocupado={visibilidad.isPending}
          onCancelar={() => { visibilidad.reset(); }}
          onConfirmar={() => { cambiarVisibilidad(true); }} />
      )}
    </div>
  );
}

function Detalle({ receta, esMia }: { receta: Receta; esMia: boolean }) {
  const [elegidas, setElegidas] = useState(receta.porcionesBase);
  const avisos = avisosDelEstado(useLocation().state);
  const resueltas = receta.referenciasResueltas;
  return (
    <article className="space-y-6">
      {avisos.map((a, i) => (
        <AvisoCiclo key={i} aviso={a} />
      ))}
      <header className="space-y-2">
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="text-3xl font-semibold">{receta.nombre}</h1>
          <EtiquetaVisibilidad visibilidad={receta.visibilidad} />
        </div>
        <p className="text-sm text-stone-600">
          por <EnlaceAutor nick={receta.autor.nick} />
        </p>
        <BasadaEn receta={receta} />
        <ListaTags tags={receta.tags} />
        {esMia && <Acciones receta={receta} />}
        <div className="flex flex-wrap items-start gap-3">
          <AgregarAColeccion recetaId={receta.id} nombre={receta.nombre} />
          {!esMia && receta.visibilidad === "publica" && <GuardarCopia recetaId={receta.id} />}
        </div>
      </header>

      <Galeria receta={receta} />

      <section aria-labelledby="titulo-ingredientes" className="space-y-3">
        <h2 id="titulo-ingredientes" className="text-xl font-semibold">
          Ingredientes
        </h2>
        <SelectorPorciones valor={elegidas} base={receta.porcionesBase} onCambiar={setElegidas} />
        {receta.ingredientes.length === 0 ? (
          <p className="text-stone-600">Sin ingredientes.</p>
        ) : (
          agruparPorSeccion(receta.ingredientes).map((grupo) => (
            <Fragment key={grupo.inicio}>
              {grupo.seccion !== null && <h3 className="pt-2 text-lg font-semibold">{grupo.seccion}</h3>}
          <ul className="space-y-1">
            {grupo.items.map((ing) => {
              const r = cantidadMostrada({
                cantidad: ing.cantidad,
                cantidadMax: ing.cantidadMax,
                unidad: ing.unidad,
                porcionesBase: receta.porcionesBase,
                porcionesElegidas: elegidas,
              });
              const cantidad = r.ok ? r.texto : null;
              return (
                <li key={ing.id} data-testid="ingrediente">
                  {cantidad && <span className="font-semibold">{cantidad} </span>}
                  <span>{ing.nombre}</span>
                  {ing.nota && (
                    <span className="text-stone-600">
                      {" — "}
                      <TextoConReferencias texto={ing.nota} resueltas={resueltas} />
                    </span>
                  )}
                </li>
              );
            })}
          </ul>
            </Fragment>
          ))
        )}
      </section>

      <section aria-labelledby="titulo-pasos" className="space-y-3">
        <h2 id="titulo-pasos" className="text-xl font-semibold">
          Pasos
        </h2>
        {receta.pasos.length === 0 ? (
          <p className="text-stone-600">Sin pasos.</p>
        ) : (
          // Numeración de corrido en toda la receta: cada grupo sigue donde terminó el anterior.
          agruparPorSeccion(receta.pasos).map((grupo) => (
            <Fragment key={grupo.inicio}>
              {grupo.seccion !== null && <h3 className="pt-2 text-lg font-semibold">{grupo.seccion}</h3>}
              <ol className="list-decimal space-y-2 pl-6" start={grupo.inicio === 0 ? undefined : grupo.inicio + 1}>
                {grupo.items.map((p) => (
                  <li key={p.id} className="whitespace-pre-line">
                    <TextoConReferencias texto={p.texto} resueltas={resueltas} />
                  </li>
                ))}
              </ol>
            </Fragment>
          ))
        )}
      </section>

      {receta.observaciones.length > 0 && (
        <section aria-labelledby="titulo-observaciones" className="space-y-3">
          <h2 id="titulo-observaciones" className="text-xl font-semibold">
            Observaciones
          </h2>
          <ul className="list-disc space-y-1 pl-6">
            {receta.observaciones.map((o) => (
              <li key={o.id} className="whitespace-pre-line">
                <TextoConReferencias texto={o.texto} resueltas={resueltas} />
              </li>
            ))}
          </ul>
        </section>
      )}

      <EstaRecetaUsa receta={receta} />
      <UsadaEn id={receta.id} />
    </article>
  );
}

export function PaginaReceta() {
  const { id = "" } = useParams();
  const receta = useReceta(id);
  const yo = useYo();
  if (receta.isPending) return <Cargando />;
  if (receta.isError)
    return <ErrorReceta error={receta.error} reintentar={() => { void receta.refetch(); }} />;
  // key: al pasar a otra receta se reinicia el selector de porciones.
  return <Detalle key={receta.data.id} receta={receta.data} esMia={yo.data?.id === receta.data.usuarioId} />;
}
