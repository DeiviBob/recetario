import { expect, test, type Browser, type Page } from "@playwright/test";

// Criterios de aceptación de la Fase 6 (docs/PLAN.md) contra la API real, con dos
// personas en contextos separados (cada una con su sesión). La base e2e es compartida:
// los nombres llevan una marca única de esta corrida.

const CONTRASENA = "una contraseña de prueba";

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

async function crearReceta(page: Page, nombre: string, publica: boolean): Promise<string> {
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(nombre);
  await page.getByLabel("Nombre del ingrediente 1", { exact: true }).fill("Agua");
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  if (publica) {
    await page.getByRole("button", { name: "Hacer pública" }).click();
    await expect(page.getByTestId("visibilidad")).toHaveText("Pública");
  }
  return page.url();
}

test("perfil y colecciones: solo lo público; la colección privada ajena da 404; lo que deja de verse queda «no disponible»", async ({ browser }) => {
  const marca = `c${Date.now().toString(36)}`;
  const ana = await persona(browser, "ana");
  const beto = await persona(browser, "beto");

  // Ana: una receta pública y una privada; una colección pública y una privada.
  const urlPublica = await crearReceta(ana.page, `Chipa ${marca}`, true);
  await crearReceta(ana.page, `Secreto ${marca}`, false);
  await ana.page.goto("/colecciones");
  for (const nombre of [`Pública de Ana ${marca}`, `Privada de Ana ${marca}`]) {
    await ana.page.getByLabel("Nombre de la colección nueva").fill(nombre);
    await ana.page.getByRole("button", { name: "Crear colección" }).click();
    await expect(ana.page.getByRole("link", { name: nombre })).toBeVisible();
  }
  await ana.page.getByRole("link", { name: `Privada de Ana ${marca}` }).click();
  await expect(ana.page).toHaveURL(/\/colecciones\/[0-9a-f-]{36}$/);
  const urlColPrivada = ana.page.url();
  await ana.page.goto("/colecciones");
  await ana.page.getByRole("link", { name: `Pública de Ana ${marca}` }).click();
  await ana.page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(ana.page.getByTestId("visibilidad")).toHaveText("Pública");

  // Beto llega al perfil de Ana desde /explorar: ve solo lo público.
  await beto.page.goto(`/explorar?tab=usuarios&q=${ana.nick}`);
  await beto.page.getByRole("link", { name: `@${ana.nick}` }).click();
  await expect(beto.page.getByRole("heading", { name: `@${ana.nick}` })).toBeVisible();
  const recetas = beto.page.getByRole("list", { name: "Recetas públicas" });
  await expect(recetas.getByRole("link", { name: `Chipa ${marca}` })).toBeVisible();
  await expect(beto.page.getByText(`Secreto ${marca}`)).toHaveCount(0);
  await beto.page.getByRole("tab", { name: /Colecciones/ }).click();
  const cols = beto.page.getByRole("list", { name: "Colecciones públicas" });
  await expect(cols.getByRole("link", { name: `Pública de Ana ${marca}` })).toBeVisible();
  await expect(beto.page.getByText(`Privada de Ana ${marca}`)).toHaveCount(0);

  // La colección privada de Ana no existe para Beto.
  await beto.page.goto(urlColPrivada);
  await expect(beto.page.getByRole("heading", { name: "Colección no disponible" })).toBeVisible();
  await expect(beto.page.getByText(`Privada de Ana ${marca}`)).toHaveCount(0);

  // Beto guarda la chipa de Ana en una colección nueva desde el detalle.
  await beto.page.goto(urlPublica);
  await beto.page.getByRole("button", { name: "Agregar a colección" }).click();
  const dialogo = beto.page.getByRole("dialog", { name: `Agregar «Chipa ${marca}» a una colección` });
  await dialogo.getByLabel("Nueva colección").fill(`Favoritas de Beto ${marca}`);
  await dialogo.getByRole("button", { name: "Crear y agregar" }).click();
  await expect(dialogo.getByRole("checkbox", { name: new RegExp(`Favoritas de Beto ${marca}`) })).toBeChecked();
  await dialogo.getByRole("button", { name: "Cerrar" }).click();

  await beto.page.goto("/colecciones");
  await beto.page.getByRole("link", { name: `Favoritas de Beto ${marca}` }).click();
  const items = beto.page.getByRole("list", { name: "Recetas de la colección" });
  await expect(items.getByRole("link", { name: `Chipa ${marca}` })).toBeVisible();
  const urlColBeto = beto.page.url();

  // Ana pasa la chipa a privada: en la colección de Beto queda «Receta no disponible», sin el nombre.
  await ana.page.goto(urlPublica);
  await ana.page.getByRole("button", { name: "Hacer privada" }).click();
  await expect(ana.page.getByTestId("visibilidad")).toHaveText("Privada");
  await beto.page.goto(urlColBeto);
  await expect(items.getByText("Receta no disponible")).toBeVisible();
  await expect(beto.page.getByText(`Chipa ${marca}`)).toHaveCount(0);
  await items.getByRole("button", { name: "Quitar" }).click();
  await expect(beto.page.getByText("Todavía no hay recetas en esta colección.")).toBeVisible();

  // La colección de Beto es privada: Ana recibe «no disponible».
  await ana.page.goto(urlColBeto);
  await expect(ana.page.getByRole("heading", { name: "Colección no disponible" })).toBeVisible();
});
