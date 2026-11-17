import { useEffect, useRef } from "react";
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router";

import { useSalir } from "../features/auth/useAuth";
import { EstadoApi } from "../features/salud/EstadoApi";
import { useYo } from "../features/auth/useYo";
import { mostrarNick } from "../shared/reglas/nick";

function MenuUsuario() {
  const yo = useYo();
  const salir = useSalir();
  const navegar = useNavigate();

  if (yo.isPending || yo.isError) return null;
  if (!yo.data) {
    return (
      <div className="ml-auto flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
        <Link to="/ingresar" className="text-stone-700 hover:text-orange-700">
          Ingresar
        </Link>
        <Link to="/registro" className="rounded-md bg-orange-700 px-3 py-1.5 font-medium text-white hover:bg-orange-800">
          Crear cuenta
        </Link>
      </div>
    );
  }
  return (
    <div className="ml-auto flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
      <Link to={`/@${yo.data.nick}`} className="font-medium hover:text-orange-700" data-testid="nick-actual">
        {mostrarNick(yo.data.nick)}
      </Link>
      <Link to="/cuenta" className="text-stone-700 hover:text-orange-700">
        Cuenta
      </Link>
      <button
        type="button"
        disabled={salir.isPending}
        onClick={() => {
          salir.mutate(undefined, {
            onSuccess: () => {
              void navegar("/ingresar", { replace: true });
            },
          });
        }}
        className="text-stone-700 underline hover:text-orange-700 disabled:opacity-60"
      >
        {salir.isPending ? "Cerrando sesión…" : "Cerrar sesión"}
      </button>
      {salir.isError && (
        <span role="alert" className="text-red-700">
          No pudimos cerrar la sesión.
        </span>
      )}
    </div>
  );
}

/** "Colecciones" solo con sesión (son personales). */
function EnlaceColecciones() {
  const yo = useYo();
  if (!yo.data) return null;
  return (
    <NavLink to="/colecciones"
      className={({ isActive }) => `text-sm ${isActive ? "font-semibold text-orange-800" : "text-stone-700 hover:text-orange-700"}`}>
      Colecciones
    </NavLink>
  );
}

/**
 * Al cambiar de pantalla, el foco va al contenido (lo anuncia el lector de pantalla y el
 * próximo Tab sigue desde ahí), salvo que la pantalla nueva ya haya puesto el foco en
 * algo suyo (un campo con autofoco). No corre en la primera carga.
 */
function useFocoAlNavegar() {
  const { pathname } = useLocation();
  const main = useRef<HTMLElement>(null);
  const anterior = useRef(pathname);
  useEffect(() => {
    if (anterior.current === pathname) return;
    anterior.current = pathname;
    const activo = document.activeElement;
    if (main.current && (!activo || !main.current.contains(activo) || activo === main.current)) {
      main.current.focus({ preventScroll: true });
    }
  }, [pathname]);
  return main;
}

export function Layout() {
  const main = useFocoAlNavegar();
  return (
    <div className="min-h-dvh bg-stone-50 text-stone-900">
      <a href="#contenido"
        className="sr-only rounded-md bg-white px-3 py-2 font-medium text-orange-800 shadow focus:not-sr-only focus:absolute focus:left-4 focus:top-2 focus:z-40">
        Saltar al contenido
      </a>
      <header className="border-b border-stone-200 bg-white">
        <nav aria-label="Principal" className="mx-auto flex max-w-4xl flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3">
          <NavLink to="/" className="text-lg font-bold text-orange-700">
            Recetario
          </NavLink>
          <NavLink to="/explorar"
            className={({ isActive }) => `text-sm ${isActive ? "font-semibold text-orange-800" : "text-stone-700 hover:text-orange-700"}`}>
            Explorar
          </NavLink>
          <EnlaceColecciones />
          <MenuUsuario />
        </nav>
      </header>
      <main id="contenido" ref={main} tabIndex={-1} className="mx-auto max-w-4xl px-4 py-8 focus:outline-none">
        <Outlet />
      </main>
      <footer className="mx-auto max-w-4xl px-4 pb-6">
        <EstadoApi />
      </footer>
    </div>
  );
}
