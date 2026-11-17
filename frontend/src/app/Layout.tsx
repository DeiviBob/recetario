import { Link, NavLink, Outlet, useNavigate } from "react-router";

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
      <div className="ml-auto flex items-center gap-4 text-sm">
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
    <div className="ml-auto flex items-center gap-4 text-sm">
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

export function Layout() {
  return (
    <div className="min-h-dvh bg-stone-50 text-stone-900">
      <header className="border-b border-stone-200 bg-white">
        <nav aria-label="Principal" className="mx-auto flex max-w-4xl items-center gap-6 px-4 py-3">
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
      <main className="mx-auto max-w-4xl px-4 py-8">
        <Outlet />
      </main>
      <footer className="mx-auto max-w-4xl px-4 pb-6">
        <EstadoApi />
      </footer>
    </div>
  );
}
