import { expect, test } from "@playwright/test";

test("la página de inicio muestra OK cuando la API responde", async ({ page }) => {
  await page.route("**/api/v1/salud", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: '{"estado":"ok"}' }),
  );
  await page.goto("/");
  await expect(page.getByRole("link", { name: "Recetario" })).toBeVisible();
  await expect(page.getByTestId("estado-salud")).toHaveText("OK");
});
