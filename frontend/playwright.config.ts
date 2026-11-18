import { tmpdir } from "node:os";
import { join } from "node:path";

import { defineConfig, devices } from "@playwright/test";

// Los e2e corren contra el backend real, en una base aparte (recetario_e2e) para
// no ensuciar la de desarrollo: `make test-e2e` la recrea y la migra antes.
// Se levantan una API y un front propios en otros puertos (:8081 y :5174) y
// nunca se reutilizan servidores ya abiertos: una API de dev en :8080 apunta a
// la base de desarrollo. El front es el build de producción servido por
// `vite preview`, con la CSP real (frontend/seguridad.ts, Fase 9).
//
// La API corre con LIMITES_DESACTIVADOS=1 (solo se acepta en dev) para que el
// límite de registros por IP no rompa corridas repetidas.
// Algunos specs (salud) mockean la API con page.route para probar estados.
const PUERTO_API = 8081;
const PUERTO_WEB = 5174;
const BASE_E2E = "postgres://recetario:recetario@localhost:5432/recetario_e2e?sslmode=disable";
// Las fotos de los e2e van a un directorio temporal (la base se recrea en cada corrida).
const MEDIA_E2E = join(tmpdir(), "recetario-media-e2e");

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: "list",
  use: {
    baseURL: `http://localhost:${String(PUERTO_WEB)}`,
    trace: "on-first-retry",
  },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    // Celular de 375 px (Fase 9): accesibilidad, punta a punta y secciones (Fase 10) también en ese ancho.
    {
      name: "movil",
      testMatch: /(a11y|punta-a-punta|secciones)\.spec\.ts$/,
      use: { ...devices["Desktop Chrome"], viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 },
    },
  ],
  webServer: [
    {
      command: "go run ./cmd/server",
      cwd: "../backend",
      url: `http://localhost:${String(PUERTO_API)}/api/v1/salud`,
      reuseExistingServer: false,
      timeout: 120_000,
      env: {
        // A propósito no se lee DATABASE_URL (el Makefile exporta la de desarrollo).
        DATABASE_URL: process.env.E2E_DATABASE_URL ?? BASE_E2E,
        HTTP_ADDR: `:${String(PUERTO_API)}`,
        ORIGENES_PERMITIDOS: `http://localhost:${String(PUERTO_WEB)}`,
        ENTORNO: "dev",
        LIMITES_DESACTIVADOS: "1",
        MEDIA_DIR: MEDIA_E2E,
        LOG_NIVEL: "warn",
      },
    },
    {
      command: `npm run build && npx vite preview --port ${String(PUERTO_WEB)}`,
      url: `http://localhost:${String(PUERTO_WEB)}`,
      reuseExistingServer: false,
      timeout: 120_000,
      env: { API_PROXY: `http://localhost:${String(PUERTO_API)}` },
    },
  ],
});
