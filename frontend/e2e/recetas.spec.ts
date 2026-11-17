import { expect, test, type Page } from "@playwright/test";

// Criterios de aceptación de la Fase 2 (docs/PLAN.md) contra la API real.

const CONTRASENA = "una contraseña de prueba";

function nickUnico(): string {
  const sufijo = Date.now().toString(36) + Math.floor(Math.random() * 1e6).toString(36);
  return `rec_${sufijo}`;
}

async function registrar(page: Page): Promise<string> {
  const nick = nickUnico();
  await page.goto("/registro");
  await page.getByLabel("Nick").fill(nick);
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByTestId("nick-actual")).toHaveText(`@${nick}`);
  return nick;
}

interface Ingrediente {
  nombre: string;
  cantidad?: string;
  unidad?: string;
  nota?: string;
}

async function crearReceta(
  page: Page,
  datos: { nombre: string; porciones: string; ingredientes: Ingrediente[]; pasos: string[]; observaciones?: string[]; tags: string },
): Promise<string> {
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(datos.nombre);
  await page.getByLabel("Porciones", { exact: true }).fill(datos.porciones);
  for (const [i, ing] of datos.ingredientes.entries()) {
    const n = String(i + 1);
    if (i > 0) await page.getByRole("button", { name: "Agregar ingrediente" }).click();
    await page.getByLabel(`Nombre del ingrediente ${n}`, { exact: true }).fill(ing.nombre);
    if (ing.cantidad) await page.getByLabel(`Cantidad del ingrediente ${n}`, { exact: true }).fill(ing.cantidad);
    if (ing.unidad) await page.getByLabel(`Unidad del ingrediente ${n}`, { exact: true }).selectOption(ing.unidad);
    if (ing.nota) await page.getByLabel(`Nota del ingrediente ${n}`, { exact: true }).fill(ing.nota);
  }
  for (const [i, paso] of datos.pasos.entries()) {
    if (i > 0) await page.getByRole("button", { name: "Agregar paso" }).click();
    await page.getByLabel(`Paso ${String(i + 1)}`, { exact: true }).fill(paso);
  }
  for (const [i, obs] of (datos.observaciones ?? []).entries()) {
    await page.getByRole("button", { name: "Agregar observación" }).click();
    await page.getByLabel(`Observación ${String(i + 1)}`, { exact: true }).fill(obs);
  }
  await page.getByLabel("Tags", { exact: true }).fill(datos.tags);
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  return page.url().split("/").pop() ?? "";
}

const SALSA_CREMA = {
  nombre: "Salsa crema",
  porciones: "4",
  ingredientes: [
    { nombre: "Bechamel", cantidad: "500", unidad: "ml", nota: "Ver [[a1b2c3|bechamel]]" },
    { nombre: "Crema de leche", cantidad: "200", unidad: "ml" },
    { nombre: "Sal y pimienta", nota: "a gusto" },
  ],
  pasos: ["Calentar la [[a1b2c3|bechamel]] a fuego bajo.", "Agregar la crema y mezclar 2 minutos."],
  observaciones: ["Va muy bien con pastas rellenas."],
  tags: "salsa, crema, pastas",
};

test("el ejemplo del spec se crea privado, se lee y escala a 2 porciones", async ({ page }) => {
  await registrar(page);
  const id = await crearReceta(page, SALSA_CREMA);

  await expect(page.getByRole("heading", { name: "Salsa crema" })).toBeVisible();
  await expect(page.getByTestId("visibilidad")).toHaveText("Privada");
  await expect(page.getByText("#salsa")).toBeVisible();
  const ingredientes = page.getByTestId("ingrediente");
  await expect(ingredientes).toHaveText(["500 ml Bechamel — Ver [[a1b2c3|bechamel]]", "200 ml Crema de leche", "Sal y pimienta — a gusto"]);

  await page.getByRole("button", { name: "Menos porciones" }).click();
  await page.getByRole("button", { name: "Menos porciones" }).click();
  await expect(page.getByTestId("porciones")).toHaveText("2");
  await expect(ingredientes).toHaveText(["250 ml Bechamel — Ver [[a1b2c3|bechamel]]", "100 ml Crema de leche", "Sal y pimienta — a gusto"]);

  // La API da lo mismo para ?porciones=2, sin tocar lo guardado.
  const r = await page.request.get(`/api/v1/recetas/${id}?porciones=2`);
  expect(r.status()).toBe(200);
  const receta = (await r.json()) as {
    visibilidad: string;
    ingredientes: { cantidad: number | null; cantidadMostrada: string | null }[];
  };
  expect(receta.visibilidad).toBe("privada");
  expect(receta.ingredientes.map((i) => i.cantidadMostrada)).toEqual(["250 ml", "100 ml", null]);
  expect(receta.ingredientes.map((i) => i.cantidad)).toEqual([500, 200, null]);

  // Aparece en "Mis recetas".
  await page.goto("/");
  await expect(page.getByRole("link", { name: /Salsa crema/ })).toBeVisible();
});

test("tags normalizados, sin repetir y hasta 20", async ({ page }) => {
  await registrar(page);
  await crearReceta(page, {
    nombre: "Chipa",
    porciones: "6",
    ingredientes: [{ nombre: "Almidón de mandioca", cantidad: "½", unidad: "kg" }],
    pasos: ["Mezclar y hornear."],
    tags: "Cocina Paraguaya, #Salsa, salsa",
  });
  await expect(page.getByRole("list", { name: "Tags" }).getByRole("listitem")).toHaveText(["#cocina-paraguaya", "#salsa"]);
  await expect(page.getByTestId("ingrediente")).toHaveText(["0,5 kg Almidón de mandioca"]);

  // 21 tags: el editor avisa antes de enviar…
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill("Muchos tags");
  // Uno por uno con Enter, y se espera a ver los 21 chips antes de guardar. Que el texto
  // pendiente se agregue al guardar lo cubren el Vitest «parsea ½, agrega el tag pendiente al
  // guardar…», el primer bloque de este test (fill + Guardar) y listas-flotantes.spec.ts.
  const tags = page.getByLabel("Tags", { exact: true });
  for (let i = 0; i < 21; i++) {
    await tags.fill(`t${String(i)}`);
    await tags.press("Enter");
  }
  await expect(page.getByRole("list", { name: "Tags de la receta" }).getByRole("listitem")).toHaveCount(21);
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page.getByText("Podés poner hasta 20 tags.")).toBeVisible();

  // …y la API responde 422 demasiados_tags.
  const r = await page.request.post("/api/v1/recetas", {
    data: {
      nombre: "Muchos tags", porcionesBase: 1, ingredientes: [], pasos: [], observaciones: [], fotos: [],
      tags: Array.from({ length: 21 }, (_, i) => `t${String(i)}`),
    },
  });
  expect(r.status()).toBe(422);
  const p = (await r.json()) as { errores: { campo: string; codigo: string }[] };
  expect(p.errores).toContainEqual({ campo: "tags", codigo: "demasiados_tags" });
});

test("dos ediciones con la misma versión: la segunda recibe el aviso y puede guardar igual", async ({ page, context }) => {
  await registrar(page);
  const id = await crearReceta(page, SALSA_CREMA);

  const otraPestana = await context.newPage();
  await page.goto(`/recetas/${id}/editar`);
  await otraPestana.goto(`/recetas/${id}/editar`);
  // Las dos pestañas tienen que haber leído la versión 1 antes de que la primera guarde
  // (si no, la segunda puede cargar la versión 2 y no hay conflicto).
  await expect(page.getByLabel("Nombre", { exact: true })).toHaveValue("Salsa crema");
  await expect(otraPestana.getByLabel("Nombre", { exact: true })).toHaveValue("Salsa crema");

  await page.getByLabel("Nombre", { exact: true }).fill("Salsa crema (pestaña 1)");
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(`/recetas/${id}`);

  await otraPestana.getByLabel("Nombre", { exact: true }).fill("Salsa crema (pestaña 2)");
  await otraPestana.getByRole("button", { name: "Guardar" }).click();
  const aviso = otraPestana.getByRole("alertdialog");
  await expect(aviso).toContainText("Otro dispositivo guardó cambios en esta receta");

  // La API devolvió 409 conflicto_version: lo confirma un PUT con la versión vieja.
  const viejo = await otraPestana.request.put(`/api/v1/recetas/${id}`, {
    data: { nombre: "x", porcionesBase: 1, ingredientes: [], pasos: [], observaciones: [], fotos: [], tags: [], version: 1 },
  });
  expect(viejo.status()).toBe(409);
  expect(((await viejo.json()) as { codigo: string; detalle: { versionActual: number } }).detalle.versionActual).toBe(2);

  await aviso.getByRole("button", { name: "Guardar igual" }).click();
  await expect(otraPestana).toHaveURL(`/recetas/${id}`);
  await expect(otraPestana.getByRole("heading", { name: "Salsa crema (pestaña 2)" })).toBeVisible();
  const final = (await (await otraPestana.request.get(`/api/v1/recetas/${id}`)).json()) as { version: number; nombre: string };
  expect(final).toMatchObject({ version: 3, nombre: "Salsa crema (pestaña 2)" });
});

test("otra persona no puede leer ni editar una receta privada ajena", async ({ page, browser }) => {
  await registrar(page);
  const id = await crearReceta(page, SALSA_CREMA);

  const otro = await browser.newContext();
  const pagOtro = await otro.newPage();
  await registrar(pagOtro);
  await pagOtro.goto(`/recetas/${id}`);
  await expect(pagOtro.getByText("Esta receta no existe o no está disponible.")).toBeVisible();
  await expect(pagOtro.getByText("Salsa crema")).toHaveCount(0);

  const editar = { nombre: "Robada", porcionesBase: 1, ingredientes: [], pasos: [], observaciones: [], fotos: [], tags: [], version: 1 };
  expect((await pagOtro.request.get(`/api/v1/recetas/${id}`)).status()).toBe(404);
  expect((await pagOtro.request.put(`/api/v1/recetas/${id}`, { data: editar })).status()).toBe(404);
  expect((await pagOtro.request.delete(`/api/v1/recetas/${id}`)).status()).toBe(404);

  // Pública: la puede leer, pero no editar (403).
  await page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(page.getByTestId("visibilidad")).toHaveText("Pública");
  await pagOtro.reload();
  await expect(pagOtro.getByRole("heading", { name: "Salsa crema" })).toBeVisible();
  await expect(pagOtro.getByRole("link", { name: "Editar" })).toHaveCount(0);
  const r = await pagOtro.request.put(`/api/v1/recetas/${id}`, { data: { ...editar, version: 2 } });
  expect(r.status()).toBe(403);
  await otro.close();
});
