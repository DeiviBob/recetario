import { useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";

import { useDebounce } from "../../../shared/hooks/useDebounce";
import { useListaFlotante } from "../../../shared/hooks/useListaFlotante";
import { mostrarNick } from "../../../shared/reglas/nick";
import { armarReferencia, parsearReferencias } from "../../../shared/reglas/referencias";
import { useReferenciables } from "../api";
import { consultaEn, type Consulta } from "./consultaReferencia";

/** Largo de búsqueda desde el que el servidor también busca en las públicas. */
const CON_PUBLICAS = 3;
type Elemento = HTMLTextAreaElement | HTMLInputElement;

interface Props {
  valor: string;
  onCambiar: (texto: string) => void;
  /** textarea (pasos, observaciones) o input (nota de ingrediente). */
  multilinea?: boolean;
  /** Receta en edición: no se sugiere a sí misma (R5). */
  excluir?: string | undefined;
  etiqueta: string;
  placeholder?: string;
  className: string;
  invalido: boolean;
  describedBy?: string | undefined;
}

/**
 * Campo de texto con autocompletado de referencias: al escribir `[[` aparece una
 * lista de recetas (mías y públicas) y al elegir una se inserta `[[id|nombre]]`.
 * Flechas para moverse, Enter o Tab para insertar, Escape para cerrar.
 * El campo conserva su rol de texto: la opción activa se anuncia con
 * aria-activedescendant y la cantidad de resultados en una región "polite".
 */
export function CampoConReferencias(props: Props) {
  const { valor, onCambiar, multilinea = false, excluir, etiqueta, placeholder, className, invalido, describedBy } = props;
  const id = useId();
  const listaId = `${id}-sugerencias`;
  const elemento = useRef<Elemento | null>(null);
  const [consulta, setConsulta] = useState<Consulta | null>(null);
  const [activa, setActiva] = useState(0);
  // Cursor a restaurar después de insertar (el valor nuevo llega en el próximo render).
  const cursorPendiente = useRef<number | null>(null);

  const q = useDebounce(consulta?.q ?? "", 250);
  const sugeridas = useReferenciables(q.trim(), excluir, consulta !== null);
  const opciones = consulta ? (sugeridas.data ?? []) : [];
  const abierta = consulta !== null;
  const { anclaRef, listaRef, lado, clase: claseLista, estilo: estiloLista } = useListaFlotante(abierta);

  useLayoutEffect(() => {
    const pos = cursorPendiente.current;
    if (pos !== null && elemento.current) {
      elemento.current.setSelectionRange(pos, pos);
      cursorPendiente.current = null;
    }
  }, [valor]);

  const actualizar = (texto: string, cursor: number | null) => {
    const nueva = cursor === null ? null : consultaEn(texto, cursor);
    setConsulta((previa) => (previa?.inicio === nueva?.inicio && previa?.q === nueva?.q ? previa : nueva));
    if (nueva?.q !== consulta?.q) setActiva(0);
  };

  const insertar = (i: number) => {
    const op = opciones[i];
    if (!op || !consulta) return;
    const fin = consulta.inicio + 2 + consulta.q.length;
    const ref = armarReferencia(op.id, op.nombre);
    cursorPendiente.current = consulta.inicio + ref.length;
    onCambiar(valor.slice(0, consulta.inicio) + ref + valor.slice(fin));
    setConsulta(null);
  };

  const alTeclear = (e: KeyboardEvent<Elemento>) => {
    if (!abierta) return;
    if (e.key === "Escape") {
      e.preventDefault();
      setConsulta(null);
    } else if (opciones.length > 0 && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
      e.preventDefault();
      const delta = e.key === "ArrowDown" ? 1 : -1;
      setActiva((a) => (a + delta + opciones.length) % opciones.length);
    } else if (opciones.length > 0 && (e.key === "Enter" || e.key === "Tab")) {
      e.preventDefault();
      insertar(Math.min(activa, opciones.length - 1));
    }
  };

  const comunes = {
    "aria-label": etiqueta,
    placeholder,
    value: valor,
    className,
    autoComplete: "off",
    "aria-invalid": invalido ? true : undefined,
    "aria-describedby": [describedBy, `${id}-ayuda`].filter(Boolean).join(" "),
    "aria-controls": abierta ? listaId : undefined,
    "aria-activedescendant": abierta && opciones.length > 0 ? `${listaId}-${String(activa)}` : undefined,
    onChange: (e: { target: Elemento }) => {
      onCambiar(e.target.value);
      actualizar(e.target.value, e.target.selectionStart);
    },
    onSelect: (e: { currentTarget: Elemento }) => {
      actualizar(e.currentTarget.value, e.currentTarget.selectionStart);
    },
    onKeyDown: alTeclear,
    onBlur: () => { setConsulta(null); },
  };

  const usadas = parsearReferencias(valor).segmentos.flatMap((s) => ("ref" in s ? [s.texto] : []));

  let estado: string;
  if (sugeridas.isError) estado = "No pudimos buscar recetas. Probá de nuevo.";
  else if (sugeridas.isPending || (sugeridas.isFetching && opciones.length === 0)) estado = "Buscando…";
  else if (opciones.length === 0)
    estado = consulta?.q.trim() ? "No hay recetas con ese nombre." : "Todavía no tenés recetas para usar.";
  else estado = `${String(opciones.length)} ${opciones.length === 1 ? "receta" : "recetas"}. Flechas para elegir, Enter para insertar.`;

  return (
    <div className="w-full">
      {/* La lista flota junto al campo (no debajo de "Usa: …"): abrirla no mueve la página. */}
      <div ref={anclaRef} className="relative">
        {multilinea ? (
          <textarea ref={(el) => { elemento.current = el; }} rows={2} {...comunes} />
        ) : (
          <input ref={(el) => { elemento.current = el; }} {...comunes} />
        )}
        {consulta && (
          <div ref={listaRef} data-testid="lista-referencias" data-lado={lado}
            className={claseLista} style={estiloLista}>
            <p aria-live="polite" className="px-3 py-2 text-xs text-stone-600">
              {estado}
              {!sugeridas.isError && (consulta.q.trim().length < CON_PUBLICAS) && " Escribí 3 letras o más para buscar también en recetas públicas."}
            </p>
            {opciones.length > 0 && (
              <ul id={listaId} role="listbox" aria-label="Recetas para usar" className="py-1">
                {opciones.map((op, i) => (
                  <li key={op.id} id={`${listaId}-${String(i)}`} role="option" aria-selected={i === activa}
                    className={`cursor-pointer px-3 py-1.5 text-sm ${i === activa ? "bg-orange-100" : "hover:bg-stone-100"}`}
                    // mousedown + preventDefault: el campo no pierde el foco (el blur cerraría la lista).
                    onMouseDown={(e) => {
                      e.preventDefault();
                      insertar(i);
                    }}
                    onMouseEnter={() => { setActiva(i); }}>
                    <span className="font-medium">{op.nombre}</span>{" "}
                    <span className="text-stone-600">{op.esMia ? "· mía" : `· ${mostrarNick(op.autor.nick)}`}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </div>
      <p id={`${id}-ayuda`} className="sr-only">
        Para usar otra receta escribí dos corchetes, [[, y elegila de la lista.
      </p>
      {usadas.length > 0 && (
        <p className="mt-1 text-xs text-stone-600">Usa: {usadas.join(", ")}</p>
      )}
    </div>
  );
}
