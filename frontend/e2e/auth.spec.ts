import { expect, test } from "@playwright/test";

// Contra el backend real (ver playwright.config.ts). Nick único por corrida.
function nickUnico(): string {
  const sufijo = Date.now().toString(36) + Math.floor(Math.random() * 1e4).toString(36);
  return `E2e_${sufijo}`;
}

const CONTRASENA = "una contraseña de prueba";

test("registro → cerrar sesión → ingreso", async ({ page, context }) => {
  const nick = nickUnico();
  const esperado = `@${nick.toLowerCase()}`;

  // Registro (con @ y mayúsculas: se guarda en minúsculas y sin @).
  await page.goto("/registro");
  await expect(page.getByRole("note")).toContainText("si la olvidás, no se puede recuperar la cuenta");
  await page.getByLabel("Nick").fill(`@${nick}`);
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByTestId("nick-actual")).toHaveText(esperado);
  await expect(page).toHaveURL("/");

  // La cookie de sesión no es accesible desde JS.
  const sesion = (await context.cookies()).find((c) => c.name === "sesion");
  expect(sesion?.httpOnly).toBe(true);
  expect(sesion?.sameSite).toBe("Lax");
  expect(sesion?.path).toBe("/api");
  const cookiesVisiblesDesdeJS = await page.evaluate<string>("document.cookie");
  expect(cookiesVisiblesDesdeJS).not.toContain("sesion=");

  // Sigue logueado al recargar.
  await page.reload();
  await expect(page.getByTestId("nick-actual")).toHaveText(esperado);

  // Cerrar sesión.
  await page.getByRole("button", { name: "Cerrar sesión" }).click();
  await expect(page.getByRole("heading", { name: "Ingresar" })).toBeVisible();
  await page.goto("/");
  await expect(page).toHaveURL(/\/ingresar\?volver=%2F$/);

  // Ingreso con una contraseña mala y después con la buena.
  await page.getByLabel("Nick").fill(nick.toLowerCase());
  await page.getByLabel("Contraseña").fill("otra contraseña");
  await page.getByRole("button", { name: "Ingresar" }).click();
  await expect(page.getByRole("alert")).toHaveText("Nick o contraseña incorrectos.");

  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Ingresar" }).click();
  await expect(page.getByTestId("nick-actual")).toHaveText(esperado);
  await expect(page).toHaveURL("/");
});

test("nick repetido y reservado", async ({ page }) => {
  const nick = nickUnico();
  await page.goto("/registro");
  await page.getByLabel("Nick").fill(nick);
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByTestId("nick-actual")).toBeVisible();
  await page.getByRole("button", { name: "Cerrar sesión" }).click();
  // Esperar a que la salida termine: si el goto corta el POST /auth/salida en vuelo, la
  // sesión sigue viva y /registro (solo invitados) redirige a "/" (falló 1 de 5 con 8 workers).
  await expect(page.getByRole("heading", { name: "Ingresar" })).toBeVisible();

  await page.goto("/registro");
  await page.getByLabel("Nick").fill(nick.toUpperCase());
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByText("Ese nick ya está en uso. Elegí otro.")).toBeVisible();

  // La cuenta de sistema existe pero no se registra desde la web (ARQUITECTURA §13.38).
  await page.getByLabel("Nick").fill("@Recetario");
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByText("Ese nick está reservado. Elegí otro.")).toBeVisible();
  await expect(page.getByText("Ese nick ya está en uso. Elegí otro.")).not.toBeVisible();

  await page.getByLabel("Nick").fill("@anonimo");
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByText("Ese nick está reservado. Elegí otro.")).toBeVisible();
});
