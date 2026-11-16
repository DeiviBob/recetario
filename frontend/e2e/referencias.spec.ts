import { expect, test, type Page } from "@playwright/test";

// Criterios de aceptación de la Fase 3 (docs/PLAN.md) contra la API real.

const CONTRASENA = "una contraseña de prueba";

async function registrar(page: Page): Promise<string> {
  const nick = `ref_${Date.now().toString(36)}${Math.floor(Math.random() * 1e6).toString(36)}`;
  await page.goto("/registro");
  await page.getByLabel("Nick").fill(nick);
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByTestId("nick-actual")).toHaveText(`@${nick}`);
  return nick;
}

/** Crea una receta con un paso. Si `usa`, el paso termina con una referencia elegida con [[. */
async function crear(page: Page, nombre: string, paso: string, usa?: string): Promise<string> {
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(nombre);
  await page.getByRole("button", { name: "Agregar paso" }).click();
  const campo = page.getByLabel("Paso 1", { exact: true });
  await campo.fill(paso);
  if (usa) await referenciar(page, campo, usa);
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  return page.url().split("/").pop() ?? "";
}

/** Escribe `[[` + el nombre al final del campo y elige la receta de la lista. */
async function referenciar(page: Page, campo: ReturnType<Page["getByLabel"]>, nombre: string) {
  await campo.press("End");
  await campo.pressSequentially(` [[${nombre}`);
  const opcion = page.getByRole("listbox", { name: "Recetas para usar" }).getByRole("option", { name: new RegExp(`^${nombre}`) });
  await expect(opcion).toBeVisible();
  await opcion.click();
}

async function editarPaso(page: Page, id: string, paso: string, usa?: string) {
  await page.goto(`/recetas/${id}/editar`);
  const campo = page.getByLabel("Paso 1", { exact: true });
  await campo.fill(paso);
  if (usa) await referenciar(page, campo, usa);
  await page.getByRole("button", { name: "Guardar" }).click();
}

test("salsa crema → bechamel: la bechamel muestra «Usada en: Salsa crema»", async ({ page }) => {
  await registrar(page);
  const bech = await crear(page, "Bechamel", "Hacer un roux con manteca y harina.");
  const salsa = await crear(page, "Salsa crema", "Calentar la", "Bechamel");

  // En la salsa: enlace en el paso y "Esta receta usa".
  await expect(page.getByRole("listitem").filter({ hasText: "Calentar la Bechamel" })).toBeVisible();
  const enlace = page.getByRole("main").getByRole("link", { name: "Bechamel" }).first();
  await expect(enlace).toHaveAttribute("href", `/recetas/${bech}`);
  await expect(page.getByRole("region", { name: "Esta receta usa" })).toContainText("Bechamel");

  await enlace.click();
  await expect(page).toHaveURL(`/recetas/${bech}`);
  const usadaEn = page.getByRole("region", { name: "Usada en" });
  await expect(usadaEn.getByRole("link", { name: "Salsa crema" })).toHaveAttribute("href", `/recetas/${salsa}`);

  // R7: borrarla pide confirmación con la lista; con "Borrar igual" se borra.
  page.on("dialog", (d) => void d.accept());
  await page.getByRole("button", { name: "Borrar" }).click();
  const dialogo = page.getByRole("alertdialog", { name: "«Bechamel» se usa en otras recetas" });
  await expect(dialogo.getByRole("link", { name: "Salsa crema" })).toBeVisible();
  await dialogo.getByRole("button", { name: "Borrar igual" }).click();
  await expect(page).toHaveURL("/");
  await page.goto(`/recetas/${salsa}`);
  await expect(page.getByText("(receta no disponible)")).toBeVisible();
});

test("referenciarse a sí misma → error; A↔B se guarda con aviso", async ({ page }) => {
  await registrar(page);
  const a = await crear(page, "Receta A", "Paso de A.");

  await editarPaso(page, a, `Usar [[${a}|esta misma]]`);
  await expect(page.getByText("Una receta no puede usarse a sí misma.")).toBeVisible();
  await expect(page).toHaveURL(`/recetas/${a}/editar`);

  const b = await crear(page, "Receta B", "Usar", "Receta A");
  await editarPaso(page, a, "Usar", "Receta B");
  await expect(page).toHaveURL(`/recetas/${a}`);
  await expect(page.getByText("Se guardó, pero esta receta forma un ciclo:")).toBeVisible();
  await expect(page.getByText("Receta A → Receta B → Receta A.")).toBeVisible();
  await expect(page.getByRole("region", { name: "Usada en" }).getByRole("link", { name: "Receta B" }))
    .toHaveAttribute("href", `/recetas/${b}`);
});

test("la bechamel de otra persona pasa a privada → «receta no disponible» en la salsa crema", async ({ page, browser }) => {
  // Dueña de la bechamel: la crea y la hace pública.
  await registrar(page);
  const bech = await crear(page, "Bechamel de la casa", "Roux.");
  await page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(page.getByTestId("visibilidad")).toHaveText("Pública");

  // Otra persona la usa en su salsa crema (privada).
  const otro = await browser.newContext();
  const pagOtro = await otro.newPage();
  await registrar(pagOtro);
  const salsa = await crear(pagOtro, "Salsa crema", "Calentar la", "Bechamel de la casa");
  await expect(pagOtro.getByRole("main").getByRole("link", { name: "Bechamel de la casa" }).first()).toBeVisible();

  // Pasarla a privada pide confirmación: la salsa es de otra persona (y no la puede ver).
  await page.goto(`/recetas/${bech}`);
  await page.getByRole("button", { name: "Hacer privada" }).click();
  const dialogo = page.getByRole("alertdialog");
  await expect(dialogo).toContainText("dejarán de verla");
  await expect(dialogo).toContainText("También la usa 1 receta que no podés ver.");
  await dialogo.getByRole("button", { name: "Hacerla privada igual" }).click();
  await expect(page.getByTestId("visibilidad")).toHaveText("Privada");

  await pagOtro.goto(`/recetas/${salsa}`);
  const paso = pagOtro.getByRole("listitem").filter({ hasText: "Calentar la" });
  await expect(paso).toContainText("Bechamel de la casa (receta no disponible)");
  await expect(paso.getByRole("link")).toHaveCount(0);
  await expect(pagOtro.getByRole("region", { name: "Esta receta usa" })).toContainText("Receta no disponible");
  // Y la salsa se puede seguir editando y guardando.
  await pagOtro.goto(`/recetas/${salsa}/editar`);
  await pagOtro.getByLabel("Nombre", { exact: true }).fill("Salsa crema rica");
  await pagOtro.getByRole("button", { name: "Guardar" }).click();
  await expect(pagOtro.getByRole("heading", { name: "Salsa crema rica" })).toBeVisible();
  await otro.close();
});
