// Headers de seguridad del SPA (ARQUITECTURA §15). Una sola definición: los usa
// vite.config.ts en `vite preview` (el build de producción, donde corren los e2e) y es
// la referencia para el servidor que sirva el SPA en el despliegue.
//
// La API pone los suyos (backend/internal/plataforma/http: EncabezadosSeguridad).

const comunes = {
  "X-Frame-Options": "DENY",
  "Referrer-Policy": "no-referrer",
  "X-Content-Type-Options": "nosniff",
} as const;

// Producción: todo del mismo origen. Las fotos son /api/v1/media/… (mismo origen) y las
// vistas previas al subir son blob:. Los `style` de React (listas flotantes) se aplican
// por CSSOM y no necesitan 'unsafe-inline'.
const cspProduccion = [
  "default-src 'self'",
  "script-src 'self'",
  "style-src 'self'",
  "img-src 'self' blob: data:",
  "connect-src 'self'",
  "font-src 'self'",
  "object-src 'none'",
  "base-uri 'none'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join("; ");

// Desarrollo (`vite dev`): el preámbulo de React Refresh es un script en línea, Vite
// inyecta el CSS con <style> y el HMR usa un WebSocket. Solo en dev.
const cspDesarrollo = [
  "default-src 'self'",
  "script-src 'self' 'unsafe-inline'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' blob: data:",
  "connect-src 'self' ws:",
  "object-src 'none'",
  "base-uri 'none'",
  "frame-ancestors 'none'",
].join("; ");

export const encabezadosProduccion: Record<string, string> = {
  "Content-Security-Policy": cspProduccion,
  ...comunes,
};

export const encabezadosDesarrollo: Record<string, string> = {
  "Content-Security-Policy": cspDesarrollo,
  ...comunes,
};
