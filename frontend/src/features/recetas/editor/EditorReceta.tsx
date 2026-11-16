import { useId, useReducer, useState, type SyntheticEvent } from "react";
import { Link, useNavigate } from "react-router";

import { ErrorDeApi, type Receta, type RecetaEntrada } from "../../../api/cliente";
import { claseBotonPrimario, claseCampo } from "../../../shared/ui/estilos";
import { GENERICO, mensajeDe } from "../mensajes";
import { AvisoConflicto } from "./AvisoConflicto";
import {
  entradaDesdeBorrador,
  erroresDelServidor,
  estaSucio,
  reducerBorrador,
  type BorradorReceta,
  type Errores,
} from "./borrador";
import { CampoFotos } from "./CampoFotos";
import { CampoTags } from "./CampoTags";
import { DialogoSalir } from "./DialogoSalir";
import { ErrorCampo } from "./ErrorCampo";
import { ListaIngredientes } from "./ListaIngredientes";
import { ListaTextos } from "./ListaTextos";
import { useAvisoSinGuardar } from "./useAvisoSinGuardar";

interface Props {
  titulo: string;
  /** Solo se lee al montar (para reiniciar, cambiar la `key`). */
  inicial: BorradorReceta;
  /** Versión leída (solo al editar). */
  version?: number;
  guardar: (entrada: RecetaEntrada, version: number | undefined) => Promise<Receta>;
  /** Al editar: vuelve a leer la receta del servidor y reinicia el editor. */
  onRecargar?: () => Promise<void>;
  /** Al editar: la receta no se sugiere a sí misma al escribir `[[` (R5). */
  recetaId?: string;
  volverA: string;
}

export function EditorReceta({ titulo, inicial, version, guardar, onRecargar, recetaId, volverA }: Props) {
  const id = useId();
  const navegar = useNavigate();
  // Lo cargado al montar: contra eso se decide si hay cambios sin guardar.
  const [base] = useState(inicial);
  const [borrador, dispatch] = useReducer(reducerBorrador, base);
  const [errores, setErrores] = useState<Errores>({});
  const [enviando, setEnviando] = useState(false);
  const [conflicto, setConflicto] = useState<{ versionActual: number } | null>(null);
  const [fotosSubiendo, setFotosSubiendo] = useState(0);
  const { blocker, permitirSalida } = useAvisoSinGuardar(estaSucio(borrador, base));

  async function enviar(versionAUsar: number | undefined) {
    // El tag a medio escribir también se guarda: se ve como chip.
    if (borrador.tagPendiente.trim() !== "") dispatch({ tipo: "agregarTag", texto: borrador.tagPendiente });
    const r = entradaDesdeBorrador(borrador);
    if (!r.ok) {
      setErrores(r.errores);
      return;
    }
    setErrores({});
    setEnviando(true);
    try {
      const receta = await guardar(r.entrada, versionAUsar);
      permitirSalida();
      // Los avisos (R6: ciclo) no se guardan: el detalle los muestra una vez.
      void navegar(`/recetas/${receta.id}`, receta.avisos.length > 0 ? { state: { avisos: receta.avisos } } : undefined);
    } catch (err) {
      if (err instanceof ErrorDeApi && err.codigo === "conflicto_version") {
        const actual = err.detalle.versionActual;
        setConflicto({ versionActual: typeof actual === "number" ? actual : (versionAUsar ?? 0) });
      } else if (err instanceof ErrorDeApi && err.errores.length > 0) {
        setErrores(erroresDelServidor(err.errores, r.claves));
      } else {
        setErrores({ general: err instanceof ErrorDeApi ? err.codigo : "" });
      }
    } finally {
      setEnviando(false);
    }
  }

  function alEnviar(e: SyntheticEvent<HTMLFormElement>) {
    e.preventDefault();
    void enviar(version);
  }

  const general = errores.general;
  const hayErrores = Object.keys(errores).length > 0;

  return (
    <section aria-labelledby={`${id}-titulo`} className="space-y-6">
      <h1 id={`${id}-titulo`} className="text-2xl font-semibold">
        {titulo}
      </h1>
      <form onSubmit={alEnviar} noValidate className="space-y-8">
        <div className="grid gap-4 sm:grid-cols-[1fr_10rem]">
          <div className="space-y-1">
            <label htmlFor={`${id}-nombre`} className="block text-sm font-medium">
              Nombre
            </label>
            <input id={`${id}-nombre`} value={borrador.nombre} className={claseCampo}
              aria-invalid={errores.nombre ? true : undefined}
              aria-describedby={errores.nombre ? `${id}-nombre-error` : undefined}
              onChange={(e) => { dispatch({ tipo: "campo", campo: "nombre", valor: e.target.value }); }} />
            <ErrorCampo id={`${id}-nombre-error`} codigo={errores.nombre} />
          </div>
          <div className="space-y-1">
            <label htmlFor={`${id}-porciones`} className="block text-sm font-medium">
              Porciones
            </label>
            <input id={`${id}-porciones`} inputMode="numeric" value={borrador.porciones} className={claseCampo}
              aria-invalid={errores.porcionesBase ? true : undefined}
              aria-describedby={errores.porcionesBase ? `${id}-porciones-error` : undefined}
              onChange={(e) => { dispatch({ tipo: "campo", campo: "porciones", valor: e.target.value }); }} />
            <ErrorCampo id={`${id}-porciones-error`} codigo={errores.porcionesBase} />
          </div>
        </div>

        <ListaIngredientes filas={borrador.ingredientes} errores={errores} dispatch={dispatch} recetaId={recetaId} />
        <ListaTextos lista="pasos" titulo="Pasos" singular="paso" textoAgregar="Agregar paso"
          filas={borrador.pasos} errores={errores} dispatch={dispatch} recetaId={recetaId} />
        <ListaTextos lista="observaciones" titulo="Observaciones" singular="observación" recetaId={recetaId}
          textoAgregar="Agregar observación" filas={borrador.observaciones} errores={errores} dispatch={dispatch} />
        <CampoFotos fotos={borrador.fotos} errores={errores} dispatch={dispatch} onSubiendo={setFotosSubiendo} />
        <CampoTags tags={borrador.tags} pendiente={borrador.tagPendiente} error={errores.tags} dispatch={dispatch} />

        {conflicto && (
          <AvisoConflicto ocupado={enviando}
            onRecargar={() => {
              setConflicto(null);
              void onRecargar?.();
            }}
            onGuardarIgual={() => {
              const v = conflicto.versionActual;
              setConflicto(null);
              void enviar(v);
            }} />
        )}
        {hayErrores && !conflicto && (
          <p role="alert" className="text-red-700">
            {general !== undefined ? (general === "" ? GENERICO : mensajeDe(general)) : "Revisá los campos marcados."}
          </p>
        )}

        <div className="flex items-center gap-4">
          <button type="submit" disabled={enviando || fotosSubiendo > 0} className={claseBotonPrimario}>
            {enviando ? "Guardando…" : fotosSubiendo > 0 ? "Esperando las fotos…" : "Guardar"}
          </button>
          <Link to={volverA} className="text-stone-700 underline hover:text-orange-700">
            Cancelar
          </Link>
        </div>
      </form>
      <DialogoSalir blocker={blocker} />
    </section>
  );
}
