import { useState } from "react";

import { borradorVacio } from "./editor/borrador";
import { EditorReceta } from "./editor/EditorReceta";
import { useCrearReceta } from "./api";

export function PaginaNuevaReceta() {
  const crear = useCrearReceta();
  const [inicial] = useState(borradorVacio);
  return (
    <EditorReceta titulo="Nueva receta" inicial={inicial} volverA="/"
      guardar={(entrada) => crear.mutateAsync(entrada)} />
  );
}
