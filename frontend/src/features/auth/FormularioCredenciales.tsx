import { useId, useState, type SyntheticEvent, type ReactNode } from "react";

import { normalizarNick } from "../../shared/reglas/nick";
import { validarContrasena } from "./contrasena";
import { erroresDe, mensajeDe, type ErroresFormulario } from "./mensajes";
import type { Credenciales } from "./useAuth";

interface Props {
  titulo: string;
  textoBoton: string;
  textoEnviando: string;
  /** "nueva": registro (valida nick y largo antes de enviar). "actual": ingreso. */
  modo: "nueva" | "actual";
  enviando: boolean;
  error: unknown;
  onEnviar: (c: Credenciales) => void;
  antesDelBoton?: ReactNode;
  pie?: ReactNode;
}

const claseCampo =
  "w-full rounded-md border border-stone-300 bg-white px-3 py-2 focus:border-orange-600 focus:outline-none focus:ring-2 focus:ring-orange-600/30 aria-[invalid=true]:border-red-600";

export function FormularioCredenciales(props: Props) {
  const id = useId();
  const [nick, setNick] = useState("");
  const [contrasena, setContrasena] = useState("");
  const [locales, setLocales] = useState<ErroresFormulario>({});

  const delServidor = props.error ? erroresDe(props.error) : {};
  const errores: ErroresFormulario = { ...delServidor, ...locales };

  function enviar(e: SyntheticEvent<HTMLFormElement>) {
    e.preventDefault();
    if (props.modo === "nueva") {
      const n = normalizarNick(nick);
      const c = validarContrasena(contrasena);
      const nuevos: ErroresFormulario = {};
      if (!n.ok) nuevos.nick = mensajeDe(n.error);
      if (c) nuevos.contrasena = mensajeDe(c);
      setLocales(nuevos);
      if (nuevos.nick ?? nuevos.contrasena) return;
    } else {
      setLocales({});
    }
    props.onEnviar({ nick, contrasena });
  }

  return (
    <section aria-labelledby={`${id}-titulo`} className="mx-auto max-w-sm space-y-6">
      <h1 id={`${id}-titulo`} className="text-2xl font-semibold">
        {props.titulo}
      </h1>
      <form onSubmit={enviar} noValidate className="space-y-4">
        <div className="space-y-1">
          <label htmlFor={`${id}-nick`} className="block text-sm font-medium">
            Nick
          </label>
          <input
            id={`${id}-nick`}
            name="nick"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            value={nick}
            onChange={(e) => {
              setNick(e.target.value);
            }}
            aria-invalid={errores.nick ? true : undefined}
            aria-describedby={errores.nick ? `${id}-nick-error` : undefined}
            className={claseCampo}
            placeholder="@tu_nick"
          />
          {errores.nick && (
            <p id={`${id}-nick-error`} className="text-sm text-red-700">
              {errores.nick}
            </p>
          )}
        </div>
        <div className="space-y-1">
          <label htmlFor={`${id}-contrasena`} className="block text-sm font-medium">
            Contraseña
          </label>
          <input
            id={`${id}-contrasena`}
            name="contrasena"
            type="password"
            autoComplete={props.modo === "nueva" ? "new-password" : "current-password"}
            value={contrasena}
            onChange={(e) => {
              setContrasena(e.target.value);
            }}
            aria-invalid={errores.contrasena ? true : undefined}
            aria-describedby={errores.contrasena ? `${id}-contrasena-error` : undefined}
            className={claseCampo}
          />
          {errores.contrasena && (
            <p id={`${id}-contrasena-error`} className="text-sm text-red-700">
              {errores.contrasena}
            </p>
          )}
        </div>
        {props.antesDelBoton}
        {errores.general && (
          <p role="alert" className="text-sm text-red-700">
            {errores.general}
          </p>
        )}
        <button
          type="submit"
          disabled={props.enviando}
          className="w-full rounded-md bg-orange-700 px-4 py-2 font-medium text-white hover:bg-orange-800 focus:outline-none focus:ring-2 focus:ring-orange-700/40 disabled:opacity-60"
        >
          {props.enviando ? props.textoEnviando : props.textoBoton}
        </button>
      </form>
      {props.pie}
    </section>
  );
}
