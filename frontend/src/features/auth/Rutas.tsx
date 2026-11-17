import { Navigate, Outlet, useLocation } from "react-router";

import { useYo } from "./useYo";

function Cargando() {
  return <p className="text-stone-600">Cargando…</p>;
}

function ErrorDeSesion({ reintentar }: { reintentar: () => void }) {
  return (
    <div role="alert" className="space-y-2">
      <p className="text-red-700">No pudimos conectar con el servidor. Probá de nuevo en un rato.</p>
      <button type="button" onClick={reintentar} className="text-orange-700 underline">
        Reintentar
      </button>
    </div>
  );
}

/** Solo con sesión: si no hay, manda a /ingresar y vuelve después. */
export function RutaProtegida() {
  const yo = useYo();
  const ubicacion = useLocation();
  if (yo.isPending) return <Cargando />;
  if (yo.isError)
    return (
      <ErrorDeSesion
        reintentar={() => {
          void yo.refetch();
        }}
      />
    );
  if (yo.data === null) {
    const volver = encodeURIComponent(ubicacion.pathname + ubicacion.search);
    return <Navigate to={`/ingresar?volver=${volver}`} replace />;
  }
  return <Outlet />;
}

/** Ingreso y registro: con sesión ya iniciada no tiene sentido mostrarlos. */
export function RutaSoloInvitados() {
  const yo = useYo();
  if (yo.isPending) return <Cargando />;
  if (yo.data) return <Navigate to="/" replace />;
  return <Outlet />;
}
