import { expect, test, type Browser, type Page } from "@playwright/test";

// Criterios de aceptación de la Fase 7 (docs/PLAN.md) contra la API real, con dos
// personas. Ana borra su cuenta conservando las públicas; Beto tenía sus recetas en una
// colección. La base e2e es compartida: los nombres llevan una marca única.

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

async function crearPublica(page: Page, nombre: string): Promise<string> {
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(nombre);
  await page.getByLabel("Nombre del ingrediente 1", { exact: true }).fill("Agua");
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  await page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(page.getByTestId("visibilidad")).toHaveText("Pública");
  return page.url();
}

async function agregarAColeccion(page: Page, url: string, nombre: string, coleccion: string, nueva: boolean) {
  await page.goto(url);
  await page.getByRole("button", { name: "Agregar a colección" }).click();
  const dialogo = page.getByRole("dialog", { name: `Agregar «${nombre}» a una colección` });
  if (nueva) {
    await dialogo.getByLabel("Nueva colección").fill(coleccion);
    await dialogo.getByRole("button", { name: "Crear y agregar" }).click();
  } else {
    // El tilde es optimista: se espera la respuesta para que el goto de después no corte el POST.
    const agregada = page.waitForResponse((r) => r.request().method() === "POST" && /\/colecciones\/[^/]+\/recetas$/.test(r.url()));
    await dialogo.getByRole("checkbox", { name: new RegExp(coleccion) }).check();
    expect((await agregada).ok()).toBe(true);
  }
  await expect(dialogo.getByRole("checkbox", { name: new RegExp(coleccion) })).toBeChecked();
  await dialogo.getByRole("button", { name: "Cerrar" }).click();
}

test("eliminar la cuenta conservando las públicas: siguen como @anonimo, la privada queda «no disponible» y no se puede volver a ingresar", async ({ browser }) => {
  const marca = `k${Date.now().toString(36)}`;
  const ana = await persona(browser, "ana");
  const beto = await persona(browser, "beto");

  // Ana: dos públicas. Beto las guarda en su colección; después Ana pasa una a privada.
  const urlChipa = await crearPublica(ana.page, `Chipa ${marca}`);
  const urlSopa = await crearPublica(ana.page, `Sopa ${marca}`);
  await agregarAColeccion(beto.page, urlChipa, `Chipa ${marca}`, `Favoritas ${marca}`, true);
  await agregarAColeccion(beto.page, urlSopa, `Sopa ${marca}`, `Favoritas ${marca}`, false);
  await ana.page.goto(urlSopa);
  await ana.page.getByRole("button", { name: "Hacer privada" }).click();
  await expect(ana.page.getByTestId("visibilidad")).toHaveText("Privada");

  // Ana elimina su cuenta: Sí → contraseña → confirmar.
  await ana.page.getByRole("link", { name: "Cuenta" }).click();
  await ana.page.getByRole("button", { name: "Eliminar mi cuenta" }).click();
  await ana.page.getByRole("radio", { name: /Sí, que sigan disponibles/ }).check();
  await ana.page.getByRole("button", { name: "Continuar" }).click();
  await ana.page.getByLabel("Contraseña").fill(CONTRASENA);
  await ana.page.getByRole("button", { name: "Continuar" }).click();
  await ana.page.getByRole("button", { name: "Eliminar mi cuenta definitivamente" }).click();
  await expect(ana.page.getByRole("heading", { name: "Tu cuenta fue eliminada" })).toBeVisible();
  await expect(ana.page.getByRole("link", { name: "Ingresar" })).toBeVisible();

  // Beto: la chipa sigue, de @anonimo (sin enlace a un perfil); la sopa, «no disponible».
  await beto.page.goto("/colecciones");
  await beto.page.getByRole("link", { name: `Favoritas ${marca}` }).click();
  const items = beto.page.getByRole("list", { name: "Recetas de la colección" });
  await expect(items.getByRole("link", { name: `Chipa ${marca}` })).toBeVisible();
  await expect(items.getByText(/@anonimo/)).toBeVisible();
  await expect(items.getByText("Receta no disponible")).toBeVisible();
  await expect(beto.page.getByText(`Sopa ${marca}`)).toHaveCount(0);

  await beto.page.goto(urlChipa);
  await expect(beto.page.getByRole("heading", { name: `Chipa ${marca}` })).toBeVisible();
  await expect(beto.page.getByText("por @anonimo")).toBeVisible();
  await expect(beto.page.getByRole("link", { name: "@anonimo" })).toHaveCount(0);

  // Sigue en la búsqueda pública, con @anonimo.
  await beto.page.goto(`/explorar?q=${encodeURIComponent(`chipa ${marca}`)}`);
  await expect(beto.page.getByRole("link", { name: new RegExp(`Chipa ${marca}`) })).toBeVisible();
  await expect(beto.page.getByText(/de @anonimo/)).toBeVisible();

  // Su perfil ya no existe, y Ana no puede volver a ingresar ni registrar el mismo nick.
  await beto.page.goto(`/@${ana.nick}`);
  await expect(beto.page.getByText(`No hay ninguna cuenta con el nick @${ana.nick}.`)).toBeVisible();
  await ana.page.goto("/ingresar");
  await ana.page.getByLabel("Nick").fill(ana.nick);
  await ana.page.getByLabel("Contraseña").fill(CONTRASENA);
  await ana.page.getByRole("button", { name: "Ingresar" }).click();
  await expect(ana.page.getByText("Nick o contraseña incorrectos.")).toBeVisible();
  await expect(ana.page).toHaveURL(/\/ingresar/);
  await ana.page.goto("/registro");
  await ana.page.getByLabel("Nick").fill(ana.nick);
  await ana.page.getByLabel("Contraseña").fill(CONTRASENA);
  await ana.page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(ana.page.getByText("Ese nick ya está en uso. Elegí otro.")).toBeVisible();
  await expect(ana.page).toHaveURL(/\/registro/);
});
