import { CONTRASENA, FOTO, expect, persona, revisarA11y, test } from "./fixtures/comun";

// Criterio de la Fase 9 (docs/PLAN.md), todo por la interfaz y contra la API real, en
// escritorio y a 375 px: Ana se registra → crea una receta con una referencia y una foto →
// la hace pública → Beto la busca, la abre y la agrega a su colección → Ana borra la cuenta
// conservando las públicas → Beto la sigue viendo, de @anonimo, con su foto.

const ancho = (img: unknown) => (img as { naturalWidth: number }).naturalWidth;

test("de punta a punta: registro → receta con referencia y foto → pública → otra persona la busca y la colecciona → borrar la cuenta conservando públicas", async ({ browser }) => {
  const marca = `k${Date.now().toString(36)}`;
  const bechamel = `Bechamel ${marca}`;
  const salsa = `Salsa crema ${marca}`;

  // Ana se registra y crea la base (pública: así Beto ve el enlace).
  const ana = await persona(browser, "ana");
  await ana.page.goto("/recetas/nueva");
  await ana.page.getByLabel("Nombre", { exact: true }).fill(bechamel);
  await ana.page.getByLabel("Nombre del ingrediente 1", { exact: true }).fill("Leche");
  await ana.page.getByRole("button", { name: "Guardar" }).click();
  await expect(ana.page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  await ana.page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(ana.page.getByTestId("visibilidad")).toHaveText("Pública");

  // La salsa: ingrediente, foto y un paso que usa la bechamel con [[.
  await ana.page.goto("/recetas/nueva");
  await ana.page.getByLabel("Nombre", { exact: true }).fill(salsa);
  await ana.page.getByLabel("Nombre del ingrediente 1", { exact: true }).fill("Crema");
  await ana.page.getByLabel("Cantidad del ingrediente 1", { exact: true }).fill("200");
  await ana.page.getByLabel("Agregar fotos").setInputFiles(FOTO);
  await expect(ana.page.getByRole("list", { name: "Fotos de la receta" }).getByText("Portada")).toBeVisible();
  await ana.page.getByLabel("Descripción de la foto 1").fill("Salsa servida");
  await ana.page.getByRole("button", { name: "Agregar paso" }).click();
  const paso = ana.page.getByLabel("Paso 1", { exact: true });
  await paso.pressSequentially(`Calentar la [[${bechamel}`);
  const opcion = ana.page.getByRole("listbox", { name: "Recetas para usar" }).getByRole("option", { name: new RegExp(`^${bechamel}`) });
  await expect(opcion).toBeVisible();
  await opcion.click();
  await paso.pressSequentially(" y sumar la crema.");
  await ana.page.getByRole("button", { name: "Guardar" }).click();
  await expect(ana.page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  const urlSalsa = ana.page.url();
  await ana.page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(ana.page.getByTestId("visibilidad")).toHaveText("Pública");
  await expect(ana.page.getByRole("region", { name: "Esta receta usa" }).getByRole("link", { name: bechamel })).toBeVisible();
  await revisarA11y(ana.page, "detalle de la salsa (Ana)");

  // Beto la busca en Explorar y la abre.
  const beto = await persona(browser, "beto");
  await beto.page.getByRole("link", { name: "Explorar" }).click();
  await beto.page.getByLabel("Buscar recetas públicas").fill(`salsa crema ${marca}`);
  const resultado = beto.page.getByRole("list", { name: "Recetas encontradas" }).getByRole("link", { name: new RegExp(salsa) });
  await expect(resultado).toBeVisible();
  await expect(beto.page.getByRole("list", { name: "Recetas encontradas" })).toContainText(`@${ana.nick}`);
  await revisarA11y(beto.page, "resultados de búsqueda (Beto)");
  await resultado.click();
  await expect(beto.page).toHaveURL(urlSalsa);
  await expect(beto.page.getByRole("heading", { name: salsa })).toBeVisible();
  await expect(beto.page.getByRole("region", { name: "Esta receta usa" }).getByRole("link", { name: bechamel })).toBeVisible();
  await expect.poll(() => beto.page.getByRole("img", { name: "Salsa servida" }).evaluate(ancho)).toBeGreaterThan(0);

  // La agrega a una colección nueva.
  await beto.page.getByRole("button", { name: "Agregar a colección" }).click();
  const dialogo = beto.page.getByRole("dialog", { name: `Agregar «${salsa}» a una colección` });
  await dialogo.getByLabel("Nueva colección").fill(`Para el domingo ${marca}`);
  await dialogo.getByRole("button", { name: "Crear y agregar" }).click();
  await expect(dialogo.getByRole("checkbox", { name: new RegExp(`Para el domingo ${marca}`) })).toBeChecked();
  await revisarA11y(beto.page, "diálogo de colecciones (Beto)");
  await dialogo.getByRole("button", { name: "Cerrar" }).click();
  await expect(dialogo).toHaveCount(0);
  await expect(beto.page.getByRole("button", { name: "Agregar a colección" })).toBeFocused();

  // Ana borra la cuenta conservando las públicas.
  await ana.page.getByRole("link", { name: "Cuenta" }).click();
  await ana.page.getByRole("button", { name: "Eliminar mi cuenta" }).click();
  await ana.page.getByRole("radio", { name: /Sí, que sigan disponibles/ }).check();
  await ana.page.getByRole("button", { name: "Continuar" }).click();
  await ana.page.getByLabel("Contraseña").fill(CONTRASENA);
  await ana.page.getByRole("button", { name: "Continuar" }).click();
  await ana.page.getByRole("button", { name: "Eliminar mi cuenta definitivamente" }).click();
  await expect(ana.page.getByRole("heading", { name: "Tu cuenta fue eliminada" })).toBeVisible();
  await revisarA11y(ana.page, "cuenta eliminada");

  // Beto: en su colección sigue, de @anonimo y sin enlace a un perfil.
  await beto.page.goto("/colecciones");
  await beto.page.getByRole("link", { name: `Para el domingo ${marca}` }).click();
  const items = beto.page.getByRole("list", { name: "Recetas de la colección" });
  await expect(items.getByRole("link", { name: salsa })).toBeVisible();
  await expect(items.getByText(/@anonimo/)).toBeVisible();
  await expect(items.getByRole("link", { name: "@anonimo" })).toHaveCount(0);
  await revisarA11y(beto.page, "colección con una receta de @anonimo");

  // En la búsqueda y en el detalle, igual; la referencia y la foto siguen.
  await beto.page.goto(`/explorar?q=${encodeURIComponent(`salsa crema ${marca}`)}`);
  await expect(beto.page.getByRole("list", { name: "Recetas encontradas" }).getByRole("link", { name: new RegExp(salsa) })).toBeVisible();
  await expect(beto.page.getByRole("list", { name: "Recetas encontradas" })).toContainText("@anonimo");
  await expect(beto.page.getByText(`@${ana.nick}`)).toHaveCount(0);
  await beto.page.goto(urlSalsa);
  await expect(beto.page.getByText("por @anonimo")).toBeVisible();
  await expect(beto.page.getByRole("link", { name: "@anonimo" })).toHaveCount(0);
  await expect(beto.page.getByRole("region", { name: "Esta receta usa" }).getByRole("link", { name: bechamel })).toBeVisible();
  await expect.poll(() => beto.page.getByRole("img", { name: "Salsa servida" }).evaluate(ancho)).toBeGreaterThan(0);
  await revisarA11y(beto.page, "detalle de una receta de @anonimo");

  // Ana no puede volver a ingresar.
  await ana.page.goto("/ingresar");
  await ana.page.getByLabel("Nick").fill(ana.nick);
  await ana.page.getByLabel("Contraseña").fill(CONTRASENA);
  await ana.page.getByRole("button", { name: "Ingresar" }).click();
  await expect(ana.page.getByText("Nick o contraseña incorrectos.")).toBeVisible();

  expect(ana.problemas).toEqual([]);
  expect(beto.problemas).toEqual([]);
});
