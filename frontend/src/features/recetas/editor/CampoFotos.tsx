import { useEffect, useId, useState, type ChangeEvent, type Dispatch } from "react";

import { ErrorDeApi } from "../../../api/cliente";
import { claseBotonSecundario, claseCampo } from "../../../shared/ui/estilos";
import { urlMedia } from "../../../shared/ui/urlMedia";
import { useSubirFoto } from "../api";
import { GENERICO, mensajeDe } from "../mensajes";
import { campoDeFila, FOTOS_MAX, type Accion, type Errores, type FilaFoto } from "./borrador";
import { BotonesFila } from "./BotonesFila";
import { ErrorCampo } from "./ErrorCampo";

/** Lo que acepta el servidor. Sin HEIC: Safari en iOS convierte a JPEG (ARQUITECTURA §13). */
const ACEPTA = "image/jpeg,image/png,image/webp";
const BYTES_MAX = 10 * 1024 * 1024;

interface Props {
  fotos: FilaFoto[];
  errores: Errores;
  dispatch: Dispatch<Accion>;
  /** Avisa cuántas subidas hay en curso (el editor no deja guardar mientras tanto). */
  onSubiendo: (cantidad: number) => void;
}

/**
 * Fotos de la receta: subir (se suben enseguida, quedan sin receta hasta guardar),
 * descripción, subir / bajar (la primera es la portada) y quitar.
 */
export function CampoFotos({ fotos, errores, dispatch, onSubiendo }: Props) {
  const id = useId();
  const subir = useSubirFoto();
  const [subiendo, setSubiendo] = useState<string[]>([]);
  const [problemas, setProblemas] = useState<string[]>([]);
  const lugares = FOTOS_MAX - fotos.length - subiendo.length;

  useEffect(() => {
    onSubiendo(subiendo.length);
  }, [subiendo.length, onSubiendo]);

  const alElegir = (e: ChangeEvent<HTMLInputElement>) => {
    const elegidos = Array.from(e.target.files ?? []);
    e.target.value = ""; // permite volver a elegir el mismo archivo
    const avisos: string[] = [];
    if (elegidos.length > lugares) {
      avisos.push(`Podés tener hasta ${String(FOTOS_MAX)} fotos: se ${lugares === 1 ? "agrega 1" : `agregan ${String(Math.max(lugares, 0))}`}.`);
    }
    for (const archivo of elegidos.slice(0, Math.max(lugares, 0))) {
      if (archivo.size > BYTES_MAX) {
        avisos.push(`${archivo.name}: ${mensajeDe("archivo_muy_grande")}`);
        continue;
      }
      const clave = `${archivo.name}-${String(Date.now())}-${String(Math.random())}`;
      setSubiendo((s) => [...s, clave]);
      // mutateAsync y no mutate: con varias subidas a la vez, los callbacks de mutate
      // solo corren para la última llamada.
      subir.mutateAsync(archivo)
        .then((m) => { dispatch({ tipo: "agregarFoto", mediaId: m.mediaId }); })
        .catch((err: unknown) => {
          const texto = err instanceof ErrorDeApi ? mensajeDe(err.codigo) : GENERICO;
          setProblemas((p) => [...p, `${archivo.name}: ${texto}`]);
        })
        .finally(() => { setSubiendo((s) => s.filter((x) => x !== clave)); });
    }
    setProblemas(avisos);
  };

  return (
    <fieldset className="space-y-3">
      <legend className="text-lg font-semibold">Fotos</legend>
      <p id={`${id}-ayuda`} className="text-sm text-stone-600">
        Hasta {FOTOS_MAX}. La primera es la portada. JPEG, PNG o WebP de hasta 10 MB.
      </p>
      {fotos.length > 0 && (
        <ol aria-label="Fotos de la receta" className="space-y-3">
          {fotos.map((f, i) => {
            const n = i + 1;
            const err = (campo: string) => errores[campoDeFila("fotos", f.clave, campo)];
            return (
              <li key={f.clave} className="flex items-start gap-3 rounded-md border border-stone-200 bg-white p-3">
                <div className="relative shrink-0">
                  <img src={urlMedia(f.mediaId, "miniatura")} alt={f.descripcion.trim() || `Foto ${String(n)}`}
                    width={96} height={96} className="h-24 w-24 rounded object-cover" />
                  {i === 0 && (
                    <span className="absolute left-1 top-1 rounded bg-orange-700 px-1.5 py-0.5 text-xs font-medium text-white">
                      Portada
                    </span>
                  )}
                </div>
                <div className="min-w-0 flex-1 space-y-1">
                  <input aria-label={`Descripción de la foto ${String(n)}`} placeholder="Descripción (opcional)"
                    value={f.descripcion} className={claseCampo} maxLength={500}
                    aria-invalid={err("descripcion") ? true : undefined}
                    onChange={(e) => { dispatch({ tipo: "descripcionFoto", clave: f.clave, descripcion: e.target.value }); }} />
                  <ErrorCampo id={`${id}-${f.clave}-mediaId`} codigo={err("mediaId")} />
                  <ErrorCampo id={`${id}-${f.clave}-descripcion`} codigo={err("descripcion")} />
                </div>
                <BotonesFila nombre={`foto ${String(n)}`} esPrimera={i === 0} esUltima={i === fotos.length - 1}
                  onMover={(delta) => { dispatch({ tipo: "mover", lista: "fotos", clave: f.clave, delta }); }}
                  onQuitar={() => { dispatch({ tipo: "quitar", lista: "fotos", clave: f.clave }); }} />
              </li>
            );
          })}
        </ol>
      )}
      {subiendo.length > 0 && (
        <p role="status" className="text-sm text-stone-600">
          {subiendo.length === 1 ? "Subiendo 1 foto…" : `Subiendo ${String(subiendo.length)} fotos…`}
        </p>
      )}
      {problemas.length > 0 && (
        <ul role="alert" className="space-y-1 text-sm text-red-700">
          {problemas.map((p, i) => <li key={i}>{p}</li>)}
        </ul>
      )}
      <ErrorCampo id={`${id}-error`} codigo={errores.fotos} />
      <label className={`${claseBotonSecundario} inline-block cursor-pointer ${lugares <= 0 ? "pointer-events-none opacity-60" : ""}`}>
        Agregar fotos
        <input type="file" accept={ACEPTA} multiple className="sr-only" disabled={lugares <= 0}
          aria-describedby={`${id}-ayuda`} onChange={alElegir} />
      </label>
    </fieldset>
  );
}
