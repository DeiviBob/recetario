import { useEffect, useId, useRef, useState, type SyntheticEvent } from "react";
import { Link, useNavigate } from "react-router";

import { mostrarNick } from "../../shared/reglas/nick";
import { claseBotonPrimario, claseBotonSecundario, claseCampo } from "../../shared/ui/estilos";
import { useSalir } from "../auth/useAuth";
import { useYo } from "../auth/useYo";
import { useEliminarCuenta } from "./api";
import { esContrasenaIncorrecta, mensajeDeCuenta } from "./mensajes";

/** Pasos de "Eliminar mi cuenta" (ARQUITECTURA §9): pregunta → contraseña → confirmación final. */
type Paso = "inicio" | "pregunta" | "contrasena" | "confirmar";

export const PREGUNTA_CONSERVAR =
  "¿Querés que tus recetas públicas sigan disponibles? Aparecerán como @anonimo";

const claseBotonPeligro =
  "rounded-md bg-red-700 px-4 py-2 font-medium text-white hover:bg-red-800 disabled:opacity-60";

function CerrarSesion() {
  const salir = useSalir();
  const navegar = useNavigate();
  return (
    <section aria-labelledby="cuenta-sesion" className="space-y-3">
      <h2 id="cuenta-sesion" className="text-lg font-semibold">Sesión</h2>
      <button
        type="button"
        disabled={salir.isPending}
        className={claseBotonSecundario}
        onClick={() => {
          salir.mutate(undefined, {
            onSuccess: () => {
              void navegar("/ingresar", { replace: true });
            },
          });
        }}
      >
        {salir.isPending ? "Cerrando sesión…" : "Cerrar sesión"}
      </button>
      {salir.isError && <p role="alert" className="text-sm text-red-700">No pudimos cerrar la sesión.</p>}
    </section>
  );
}

function EliminarCuenta() {
  const id = useId();
  const eliminar = useEliminarCuenta();
  const [paso, setPaso] = useState<Paso>("inicio");
  const [conservar, setConservar] = useState<boolean | null>(null);
  const [contrasena, setContrasena] = useState("");
  const [faltaElegir, setFaltaElegir] = useState(false);
  const [faltaContrasena, setFaltaContrasena] = useState(false);
  const titulo = useRef<HTMLHeadingElement>(null);

  // Cada paso nuevo lleva el foco a su título (el lector de pantalla anuncia dónde está).
  useEffect(() => {
    if (paso !== "inicio") titulo.current?.focus();
  }, [paso]);

  const contrasenaMal = esContrasenaIncorrecta(eliminar.error);

  function cancelar() {
    eliminar.reset();
    setPaso("inicio");
    setConservar(null);
    setContrasena("");
    setFaltaElegir(false);
    setFaltaContrasena(false);
  }

  function alElegir(e: SyntheticEvent<HTMLFormElement>) {
    e.preventDefault();
    if (conservar === null) {
      setFaltaElegir(true);
      return;
    }
    setPaso("contrasena");
  }

  function alIngresarContrasena(e: SyntheticEvent<HTMLFormElement>) {
    e.preventDefault();
    if (contrasena === "") {
      setFaltaContrasena(true);
      return;
    }
    eliminar.reset();
    setPaso("confirmar");
  }

  function confirmar() {
    if (conservar === null) return;
    eliminar.mutate(
      { contrasena, conservarPublicas: conservar },
      {
        // El éxito lo maneja el hook (navega y descarta la sesión, en ese orden).
        onError: (err) => {
          if (esContrasenaIncorrecta(err)) setPaso("contrasena");
        },
      },
    );
  }

  return (
    <section aria-labelledby={`${id}-titulo`} className="space-y-4 rounded-lg border border-red-200 bg-white p-4">
      <h2 id={`${id}-titulo`} className="text-lg font-semibold">Eliminar mi cuenta</h2>

      {paso === "inicio" && (
        <>
          <p className="text-sm text-stone-700">
            Se borran tus recetas privadas, tus colecciones y tus fotos. No se puede deshacer y tu
            nick no se podrá volver a usar.
          </p>
          <button type="button" className={claseBotonPeligro} onClick={() => { setPaso("pregunta"); }}>
            Eliminar mi cuenta
          </button>
        </>
      )}

      {paso === "pregunta" && (
        <form onSubmit={alElegir} noValidate className="space-y-4">
          <fieldset className="space-y-2" aria-describedby={faltaElegir ? `${id}-falta-elegir` : undefined}>
            <legend>
              <h3 ref={titulo} tabIndex={-1} className="font-medium focus:outline-none">{PREGUNTA_CONSERVAR}</h3>
            </legend>
            <label className="flex items-center gap-2">
              <input type="radio" name={`${id}-conservar`} checked={conservar === true}
                onChange={() => { setConservar(true); setFaltaElegir(false); }} />
              Sí, que sigan disponibles como @anonimo
            </label>
            <label className="flex items-center gap-2">
              <input type="radio" name={`${id}-conservar`} checked={conservar === false}
                onChange={() => { setConservar(false); setFaltaElegir(false); }} />
              No, borrá también mis recetas públicas
            </label>
            {faltaElegir && <p id={`${id}-falta-elegir`} role="alert" className="text-sm text-red-700">Elegí una opción.</p>}
          </fieldset>
          <div className="flex gap-3">
            <button type="submit" className={claseBotonPrimario}>Continuar</button>
            <button type="button" className={claseBotonSecundario} onClick={cancelar}>Cancelar</button>
          </div>
        </form>
      )}

      {paso === "contrasena" && (
        <form onSubmit={alIngresarContrasena} noValidate className="space-y-4">
          <h3 ref={titulo} tabIndex={-1} className="font-medium focus:outline-none">Confirmá que sos vos</h3>
          <div className="space-y-1">
            <label htmlFor={`${id}-contrasena`} className="block text-sm font-medium">Contraseña</label>
            <input
              id={`${id}-contrasena`}
              type="password"
              autoComplete="current-password"
              value={contrasena}
              onChange={(e) => { setContrasena(e.target.value); setFaltaContrasena(false); }}
              aria-invalid={faltaContrasena || contrasenaMal ? true : undefined}
              aria-describedby={faltaContrasena || contrasenaMal ? `${id}-contrasena-error` : undefined}
              className={claseCampo}
            />
            {(faltaContrasena || contrasenaMal) && (
              <p id={`${id}-contrasena-error`} role="alert" className="text-sm text-red-700">
                {faltaContrasena ? "Ingresá tu contraseña." : mensajeDeCuenta(eliminar.error)}
              </p>
            )}
          </div>
          <div className="flex gap-3">
            <button type="submit" className={claseBotonPrimario}>Continuar</button>
            <button type="button" className={claseBotonSecundario} onClick={cancelar}>Cancelar</button>
          </div>
        </form>
      )}

      {paso === "confirmar" && (
        <div className="space-y-4">
          <h3 ref={titulo} tabIndex={-1} className="font-medium focus:outline-none">¿Eliminar tu cuenta?</h3>
          <p className="text-sm text-stone-700">
            {conservar
              ? "Tus recetas públicas quedan disponibles como @anonimo, con sus fotos. Se borran tus recetas privadas, tus colecciones y tus sesiones."
              : "Se borran todas tus recetas (también las públicas), tus colecciones, tus fotos y tus sesiones."}{" "}
            <strong>No se puede deshacer.</strong>
          </p>
          {eliminar.isError && !contrasenaMal && (
            <p role="alert" className="text-sm text-red-700">{mensajeDeCuenta(eliminar.error)}</p>
          )}
          <div className="flex gap-3">
            <button type="button" className={claseBotonPeligro} disabled={eliminar.isPending} onClick={confirmar}>
              {eliminar.isPending ? "Eliminando…" : "Eliminar mi cuenta definitivamente"}
            </button>
            <button type="button" className={claseBotonSecundario} disabled={eliminar.isPending} onClick={cancelar}>
              Cancelar
            </button>
          </div>
        </div>
      )}
    </section>
  );
}

export function PaginaCuenta() {
  const yo = useYo();
  return (
    <div className="mx-auto max-w-xl space-y-8">
      <h1 className="text-2xl font-semibold">Tu cuenta</h1>
      {yo.data && (
        <p className="text-stone-700">
          Ingresaste como <Link to={`/@${yo.data.nick}`} className="font-medium text-orange-700 underline">{mostrarNick(yo.data.nick)}</Link>
        </p>
      )}
      <CerrarSesion />
      <EliminarCuenta />
    </div>
  );
}

/** Después de eliminar la cuenta (pública: ya no hay sesión). */
export function PaginaCuentaEliminada() {
  return (
    <section className="mx-auto max-w-xl space-y-3">
      <h1 className="text-2xl font-semibold">Tu cuenta fue eliminada</h1>
      <p className="text-stone-700">Cerramos todas tus sesiones. Gracias por cocinar con nosotros.</p>
      <Link to="/explorar" className="text-orange-700 underline">Explorar recetas</Link>
    </section>
  );
}
