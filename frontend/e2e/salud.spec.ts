import { expect, test } from "@playwright/test";

test("el pie muestra OK cuando la API responde", async ({ page }) => {
  // "/" pide sesión y lista mis recetas: se simulan para probar solo el estado de salud.
  await page.route("**/api/v1/auth/yo", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: '{"id":"0193b2a4-0000-7000-8000-000000000001","nick":"prueba"}',
    }),
  );
  await page.route("**/api/v1/mis/recetas*", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: '{"recetas":[],"siguienteCursor":null}' }),
  );
  await page.route("**/api/v1/salud", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: '{"estado":"ok"}' }),
  );
  await page.goto("/");
  await expect(page.getByRole("link", { name: "Recetario" })).toBeVisible();
  await expect(page.getByTestId("estado-salud")).toHaveText("OK");
});
