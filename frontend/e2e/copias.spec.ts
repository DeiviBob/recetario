import { expect, test, type Browser, type Page } from "@playwright/test";

// Criterios de aceptación de la Fase 8 (docs/PLAN.md) contra la API real: Beto guarda una
// copia de la receta pública de Ana (con foto), ve "Basada en … de @ana" y su copia de la
// foto; cuando Ana la pasa a privada, la copia dice "Basada en una receta no disponible".

const CONTRASENA = "una contraseña de prueba";
const FOTO = new URL("./fixtures/foto.jpg", import.meta.url).pathname;
const ancho = (img: unknown) => (img as { naturalWidth: number }).naturalWidth;

async function persona(browser: Browser, prefijo: string): Promise<{ page: Page; nick: string }> {
  const page = await (await browser.newContext()).newPage();
  const nick = `${prefijo}_${Date.now().toString(36)}${Math.floor(Math.random() * 1e6).toString(36)}`;
  await page.goto("/registro");
  await page.getByLabel("Nick").fill(nick);
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByTestId("nick-actual")).toHaveText(`@${nick}`);
  return { page, nick };
}

test("copia de una pública ajena: privada, con su foto y «Basada en»; si la original se oculta, «no disponible»", async ({ browser }) => {
  const marca = `k${Date.now().toString(36)}`;
  const ana = await persona(browser, "ana");
  const beto = await persona(browser, "beto");

  // Ana: receta pública con foto.
  const nombre = `Tarta ${marca}`;
  await ana.page.goto("/recetas/nueva");
  await ana.page.getByLabel("Nombre", { exact: true }).fill(nombre);
  await ana.page.getByLabel("Nombre del ingrediente 1", { exact: true }).fill("Harina");
  await ana.page.getByLabel("Agregar fotos").setInputFiles(FOTO);
  await expect(ana.page.getByRole("list", { name: "Fotos de la receta" }).getByText("Portada")).toBeVisible();
  await ana.page.getByLabel("Descripción de la foto 1").fill("Recién salida");
  await ana.page.getByRole("button", { name: "Guardar" }).click();
  await expect(ana.page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  const urlOriginal = ana.page.url();
  await ana.page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(ana.page.getByTestId("visibilidad")).toHaveText("Pública");
  // En la propia no se ofrece copiar.
  await expect(ana.page.getByRole("button", { name: "Guardar una copia" })).toHaveCount(0);
  const srcOriginal = await ana.page.getByRole("img", { name: "Recién salida" }).getAttribute("src");

  // Beto la abre y guarda una copia: se abre la copia, privada y suya.
  await beto.page.goto(urlOriginal);
  await beto.page.getByRole("button", { name: "Guardar una copia" }).click();
  await expect(beto.page).not.toHaveURL(urlOriginal);
  await expect(beto.page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  const urlCopia = beto.page.url();
  await expect(beto.page.getByRole("heading", { name: nombre })).toBeVisible();
  await expect(beto.page.getByTestId("visibilidad")).toHaveText("Privada");
  await expect(beto.page.getByTestId("basada-en")).toHaveText(`Basada en ${nombre} de @${ana.nick}`);
  await expect(beto.page.getByTestId("basada-en").getByRole("link", { name: nombre })).toHaveAttribute("href", new URL(urlOriginal).pathname);
  await expect(beto.page.getByRole("link", { name: "Editar" })).toBeVisible();

  // La foto de la copia es otra (otro mediaId) y se ve.
  const foto = beto.page.getByRole("img", { name: "Recién salida" });
  const srcCopia = await foto.getAttribute("src");
  expect(srcCopia).toMatch(/^\/api\/v1\/media\/[0-9a-f-]{36}\/pantalla$/);
  expect(srcCopia).not.toBe(srcOriginal);
  await expect.poll(() => foto.evaluate(ancho)).toBeGreaterThan(0);
  // Es privada de Beto: Ana no ve la copia ni su foto.
  expect((await ana.page.request.get(urlCopia.replace(/.*\/recetas\//, "/api/v1/recetas/"))).status()).toBe(404);
  expect((await ana.page.request.get(srcCopia ?? "")).status()).toBe(404);

  // Ana la pasa a privada: la copia ya no dice cuál era ni de quién.
  await ana.page.goto(urlOriginal);
  await ana.page.getByRole("button", { name: "Hacer privada" }).click();
  await expect(ana.page.getByTestId("visibilidad")).toHaveText("Privada");
  await beto.page.goto(urlCopia);
  await expect(beto.page.getByTestId("basada-en")).toHaveText("Basada en una receta no disponible");
  await expect(beto.page.getByTestId("basada-en").getByRole("link")).toHaveCount(0);
  await expect(beto.page.getByText(`@${ana.nick}`)).toHaveCount(0);
  // La copia conserva su foto.
  await expect.poll(() => beto.page.getByRole("img", { name: "Recién salida" }).evaluate(ancho)).toBeGreaterThan(0);
});
