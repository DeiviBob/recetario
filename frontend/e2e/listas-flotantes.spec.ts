import { expect, test, type Locator, type Page } from "@playwright/test";

// Regresión: las listas que se abren debajo de un campo del editor (sugerencias de tags y
// autocompletado de [[) flotan. Antes, el cuadro de sugerencias de tags empujaba "Guardar":
// el mousedown del clic sacaba el foco del campo, el cuadro se cerraba, el botón subía y el
// clic se perdía (fallaba a veces recetas.spec.ts › "tags normalizados"; ARQUITECTURA §14).

const CONTRASENA = "una contraseña de prueba";

async function registrar(page: Page): Promise<void> {
  const nick = `flo_${Date.now().toString(36)}${Math.floor(Math.random() * 1e6).toString(36)}`;
  await page.goto("/registro");
  await page.getByLabel("Nick").fill(nick);
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByTestId("nick-actual")).toHaveText(`@${nick}`);
}

/** Una receta con el tag "salsa": deja algo para sugerir en "Ya usaste" y en [[. */
async function recetaPrevia(page: Page, nombre: string): Promise<void> {
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(nombre);
  const tags = page.getByLabel("Tags", { exact: true });
  await tags.fill("salsa");
  await tags.press("Enter");
  await expect(page.getByRole("list", { name: "Tags de la receta" }).getByRole("listitem")).toHaveText(["#salsa✕"]);
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
}

/** Posición en el documento: escribir en un campo puede desplazar la ventana para mostrarlo. */
async function posicion(locator: Locator) {
  const caja = await locator.boundingBox();
  if (!caja) throw new Error("sin caja");
  const scrollY = Number(await locator.page().evaluate("window.scrollY"));
  return { x: caja.x, y: Math.round(caja.y + scrollY) };
}

/** Guardar con la lista abierta: un solo clic guarda (navega al detalle) y manda un solo POST. */
async function guardarEnUnClic(page: Page) {
  let posts = 0;
  page.on("request", (r) => {
    if (r.method() === "POST" && new URL(r.url()).pathname === "/api/v1/recetas") posts++;
  });
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  expect(posts).toBe(1);
}

test("tags: con «Ya usaste» abierto, Guardar no se mueve y guarda en el primer clic", async ({ page }) => {
  await registrar(page);
  await recetaPrevia(page, "Base");
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill("Con sugerencias abiertas");
  // Con un tag ya cargado la fila de chips existe: la vista previa de lo que se escribe cae
  // en esa fila. Así lo único que podría mover "Guardar" es la lista de sugerencias.
  const campo = page.getByLabel("Tags", { exact: true });
  await campo.fill("base");
  await campo.press("Enter");
  await expect(page.getByRole("list", { name: "Tags de la receta" }).getByRole("listitem")).toHaveText(["#base✕"]);
  const guardar = page.getByRole("button", { name: "Guardar" });
  const antes = await posicion(guardar);

  await campo.pressSequentially("sa");
  const lista = page.getByTestId("lista-tags");
  await expect(lista.getByRole("button", { name: "#salsa" })).toBeVisible();
  expect(await posicion(guardar)).toEqual(antes); // abrirla no movió nada

  await campo.press("Escape");
  await expect(lista).toHaveCount(0);
  expect(await posicion(guardar)).toEqual(antes); // cerrarla tampoco

  await campo.pressSequentially("l");
  await expect(lista).toBeVisible();
  await guardarEnUnClic(page);
  // El texto pendiente ("sal") se agregó al guardar.
  await expect(page.getByRole("list", { name: "Tags" }).getByRole("listitem")).toHaveText(["#base", "#sal"]);
});

test("tags: cerca del borde inferior la lista se abre hacia arriba, entera en pantalla", async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 600 });
  await registrar(page);
  await recetaPrevia(page, "Base");
  await page.goto("/recetas/nueva");
  const campo = page.getByLabel("Tags", { exact: true });
  // El campo queda pegado al borde inferior de la ventana.
  await campo.scrollIntoViewIfNeeded();
  const caja0 = await campo.boundingBox();
  if (!caja0) throw new Error("sin caja");
  await page.mouse.move(400, 300);
  await page.mouse.wheel(0, caja0.y + caja0.height - 600 + 4);
  await expect.poll(async () => {
    const c = await campo.boundingBox();
    return c ? Math.round(600 - (c.y + c.height)) : -1;
  }).toBeLessThan(40);
  await campo.pressSequentially("sa");
  const lista = page.getByTestId("lista-tags");
  await expect(lista).toHaveAttribute("data-lado", "arriba");
  const caja = await lista.boundingBox();
  expect(caja).not.toBeNull();
  if (caja) {
    expect(caja.y).toBeGreaterThanOrEqual(0);
    expect(caja.y + caja.height).toBeLessThanOrEqual(600);
  }
  // Por encima del resto (z-index): un clic de prueba verifica que la sugerencia recibe el
  // clic (Playwright falla si otro elemento la tapa).
  await lista.getByRole("button", { name: "#salsa" }).click({ trial: true, timeout: 2000 });
});

test("[[: con la lista de recetas abierta, Guardar no se mueve y guarda en el primer clic", async ({ page }) => {
  await registrar(page);
  await recetaPrevia(page, "Bechamel flotante");
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill("Con [[ abierto");
  const guardar = page.getByRole("button", { name: "Guardar" });
  const antes = await posicion(guardar);

  const paso = page.getByLabel("Paso 1", { exact: true });
  await paso.pressSequentially("Mezclar [[Bech");
  const lista = page.getByTestId("lista-referencias");
  await expect(lista.getByRole("option", { name: /^Bechamel flotante/ })).toBeVisible();
  expect(await posicion(guardar)).toEqual(antes);

  await paso.press("Escape");
  await expect(lista).toHaveCount(0);
  expect(await posicion(guardar)).toEqual(antes);

  await paso.pressSequentially("a");
  await expect(lista).toBeVisible();
  // Clic afuera la cierra sin mover nada.
  await page.getByRole("heading", { name: "Nueva receta" }).click();
  await expect(lista).toHaveCount(0);
  expect(await posicion(guardar)).toEqual(antes);

  await paso.pressSequentially("m");
  await expect(lista).toBeVisible();
  await guardarEnUnClic(page);
  await expect(page.getByText("Mezclar [[Becham")).toBeVisible();
});
