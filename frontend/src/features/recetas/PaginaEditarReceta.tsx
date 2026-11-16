import { useState } from "react";
import { useParams } from "react-router";

import { useYo } from "../auth/useYo";
import { borradorDesdeReceta } from "./editor/borrador";
import { EditorReceta } from "./editor/EditorReceta";
import { useActualizarReceta, useReceta } from "./api";
import { Cargando, ErrorReceta } from "./Estados";

export function PaginaEditarReceta() {
  const { id = "" } = useParams();
  const receta = useReceta(id);
  const yo = useYo();
  const actualizar = useActualizarReceta(id);
  // Se incrementa al recargar después de un conflicto: reinicia el editor con lo del servidor.
  const [reinicios, setReinicios] = useState(0);

  if (receta.isPending) return <Cargando />;
  if (receta.isError)
    return <ErrorReceta error={receta.error} reintentar={() => { void receta.refetch(); }} />;
  const r = receta.data;
  if (yo.data?.id !== r.usuarioId) {
    return (
      <p role="alert" className="text-stone-700">
        Esta receta no es tuya: no la podés editar.
      </p>
    );
  }

  return (
    <EditorReceta key={`${r.id}-${String(reinicios)}`} titulo={`Editar: ${r.nombre}`}
      inicial={borradorDesdeReceta(r)} version={r.version} volverA={`/recetas/${r.id}`} recetaId={r.id}
      guardar={(entrada, version) => actualizar.mutateAsync({ entrada, version: version ?? r.version })}
      onRecargar={async () => {
        await receta.refetch();
        setReinicios((n) => n + 1);
      }} />
  );
}
