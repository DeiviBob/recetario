import { defineConfig, devices } from "@playwright/test";

// Los e2e corren contra el backend real: se levantan la API y Vite. La base
// tiene que estar arriba y migrada (`make test-e2e` hace db-up + migrate).
// Algunos specs (salud) mockean la API con page.route para probar estados.
//
// La API corre con LIMITES_DESACTIVADOS=1 (solo se acepta en dev) para que el
// límite de registros por IP no rompa corridas repetidas. Si ya tenés una API
// en :8080 sin esa variable, se reutiliza y puede responder 429.
export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: "list",
  use: {
    baseURL: "http://localhost:5173",
    trace: "on-first-retry",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      command: "go run ./cmd/server",
      cwd: "../backend",
      url: "http://localhost:8080/api/v1/salud",
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
      env: {
        DATABASE_URL:
          process.env.DATABASE_URL ?? "postgres://recetario:recetario@localhost:5432/recetario?sslmode=disable",
        ENTORNO: "dev",
        LIMITES_DESACTIVADOS: "1",
        LOG_NIVEL: "warn",
      },
    },
    {
      command: "npm run dev",
      url: "http://localhost:5173",
      reuseExistingServer: !process.env.CI,
      timeout: 60_000,
    },
  ],
});
