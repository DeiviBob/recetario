import { expect, test, type Page } from "@playwright/test";

// Criterios de aceptación de la Fase 5 (docs/PLAN.md) contra la API real. Los
// nombres llevan una marca única para reconocer las recetas de esta corrida entre
// las públicas de los otros specs (la base e2e es compartida).

const CONTRASENA = "una contraseña de prueba";

async function registrar(page: Page): Promise<string> {
  const nick = `bus_${Date.now().toString(36)}${Math.floor(Math.random() * 1e6).toString(36)}`;
  await page.goto("/registro");
  await page.getByLabel("Nick").fill(nick);
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByTestId("nick-actual")).toHaveText(`@${nick}`);
  return nick;
}

/** Crea una receta pública. */
async function crearPublica(page: Page, datos: { nombre: string; tags?: string; ingrediente?: string }) {
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(datos.nombre);
  await page.getByLabel("Nombre del ingrediente 1", { exact: true }).fill(datos.ingrediente ?? "Agua");
  if (datos.tags) await page.getByLabel("Tags", { exact: true }).fill(datos.tags);
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  await page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(page.getByTestId("visibilidad")).toHaveText("Pública");
}

/** Nombres de las recetas encontradas que tienen la marca, en orden. */
async function encontradas(page: Page, marca: string): Promise<string[]> {
  const lista = page.getByRole("list", { name: "Recetas encontradas" });
  await expect(lista).toBeVisible();
  const nombres = await lista.getByRole("heading").allTextContents();
  return nombres.filter((n) => n.includes(marca));
}

test("buscar «tomate»: nombre, después tag, después ingrediente", async ({ page }) => {
  await registrar(page);
  const marca = `m${Date.now().toString(36)}`;
  // Se crean en el orden inverso al esperado: el orden no sale de la fecha.
  await crearPublica(page, { nombre: `Guiso ${marca}`, ingrediente: "Tomate" });
  await crearPublica(page, { nombre: `Pizza ${marca}`, tags: "tomate" });
  await crearPublica(page, { nombre: `Salsa de tomate ${marca}` });

  await page.goto("/explorar");
  await page.getByLabel("Buscar recetas públicas").fill("tomate");
  await expect(page).toHaveURL(/\?q=tomate$/);
  await expect.poll(() => encontradas(page, marca)).toEqual([`Salsa de tomate ${marca}`, `Pizza ${marca}`, `Guiso ${marca}`]);
});

test("#limon encuentra #limón; LIMÓN también; el tag es tocable", async ({ page }) => {
  const nick = await registrar(page);
  const marca = `l${Date.now().toString(36)}`;
  await crearPublica(page, { nombre: `Tarta ${marca}`, tags: "limón" });

  for (const q of ["#limon", "LIMÓN"]) {
    await page.goto(`/explorar?q=${encodeURIComponent(q)}`);
    await expect.poll(() => encontradas(page, marca)).toEqual([`Tarta ${marca}`]);
  }
  // Tocar el tag abre /tags/limón con mis recetas («Tuyas»).
  await page.getByRole("link", { name: `Tarta ${marca}` }).click();
  await page.getByRole("link", { name: "#limón" }).click();
  await expect(page).toHaveURL(/\/tags\/lim(%C3%B3|ó)n$/);
  await expect(page.getByRole("region", { name: "Tuyas" }).getByRole("link", { name: `Tarta ${marca}` })).toBeVisible();

  // Usuarios: aparece mi nick y enlaza a mi perfil (Fase 6).
  await page.goto(`/explorar?tab=usuarios&q=${nick.slice(0, 10)}`);
  await page.getByRole("list", { name: "Usuarios encontrados" }).getByRole("link", { name: `@${nick}` }).click();
  await expect(page).toHaveURL(new RegExp(`/@${nick}$`));
  await expect(page.getByRole("heading", { name: `@${nick}` })).toBeVisible();
});

test("mis recetas: buscador y filtro por tag", async ({ page }) => {
  await registrar(page);
  const marca = `p${Date.now().toString(36)}`;
  await crearPublica(page, { nombre: `Budín ${marca}`, tags: "merienda" });
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(`Privada ${marca}`);
  await page.getByLabel("Nombre del ingrediente 1", { exact: true }).fill(`Ingrediente${marca}`);
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);

  await page.goto("/");
  await page.getByLabel("Buscar en mis recetas").fill(`ingrediente${marca}`);
  await expect(page.getByRole("heading", { name: `Privada ${marca}` })).toBeVisible();
  await expect(page.getByRole("heading", { name: `Budín ${marca}` })).toHaveCount(0);

  await page.goto("/?tag=merienda");
  await expect(page.getByRole("heading", { name: `Budín ${marca}` })).toBeVisible();
  await expect(page.getByRole("heading", { name: `Privada ${marca}` })).toHaveCount(0);
});
