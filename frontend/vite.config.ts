/// <reference types="vitest/config" />
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

import { encabezadosDesarrollo, encabezadosProduccion } from "./seguridad.ts";

// La API sirve bajo /api/v1; se reenvía tal cual (sin reescribir la ruta).
// Los e2e levantan su propia API en otro puerto (API_PROXY, ver playwright.config.ts).
const proxy = { "/api": process.env.API_PROXY ?? "http://localhost:8080" };

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    strictPort: true,
    proxy,
    headers: encabezadosDesarrollo,
  },
  // `vite preview` sirve el build de producción con la CSP real: ahí corren los e2e.
  preview: {
    strictPort: true,
    proxy,
    headers: encabezadosProduccion,
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    include: ["src/**/*.test.{ts,tsx}"],
    css: false,
  },
});
