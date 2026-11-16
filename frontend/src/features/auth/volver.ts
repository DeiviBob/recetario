/**
 * Destino después de ingresar. Solo rutas internas: `//otro.com` o
 * `https://…` llevarían fuera de la app (open redirect).
 */
export function destinoSeguro(volver: string | null): string {
  if (volver?.startsWith("/") && !volver.startsWith("//") && !volver.startsWith("/\\")) return volver;
  return "/";
}
