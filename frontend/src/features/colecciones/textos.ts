/** "1 receta", "3 recetas". */
export function cantidadDeRecetas(n: number): string {
  return n === 1 ? "1 receta" : `${String(n)} recetas`;
}
