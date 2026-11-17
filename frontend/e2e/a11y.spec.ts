import { CONTRASENA, crearReceta, expect, nickUnico, persona, registrar, revisarA11y, test } from "./fixtures/comun";

// Fase 9: accesibilidad (axe, WCAG 2.2 AA) y celular. Corre en escritorio (chromium) y a
// 375 px (proyecto movil). Cada pantalla principal, con datos y en sus estados, sin
// violaciones de axe ni scroll horizontal.

test("pantallas sin sesión: ingresar, registro, explorar y receta pública", async ({ page, browser }) => {
  // El SPA llega con los headers de seguridad de producción (frontend/seguridad.ts) y la API con los suyos.
  const doc = await page.goto("/ingresar");
  const h = doc?.headers() ?? {};
  expect(h["content-security-policy"]).toContain("script-src 'self';");
  expect(h["content-security-policy"]).not.toContain("unsafe-inline");
  expect(h["x-frame-options"]).toBe("DENY");
  expect(h["referrer-policy"]).toBe("no-referrer");
  expect(h["x-content-type-options"]).toBe("nosniff");
  const api = (await page.request.get("/api/v1/salud")).headers();
  expect(api["content-security-policy"]).toBe("default-src 'none'; frame-ancestors 'none'");
  expect(api["x-frame-options"]).toBe("DENY");
  await expect(page.getByRole("button", { name: "Ingresar" })).toBeVisible();
  await revisarA11y(page, "ingresar");
  // Con el error de credenciales a la vista.
  await page.getByLabel("Nick").fill("nadie_existe");
  await page.getByLabel("Contraseña").fill("una contraseña cualquiera");
  await page.getByRole("button", { name: "Ingresar" }).click();
  await expect(page.getByText("Nick o contraseña incorrectos.")).toBeVisible();
  await revisarA11y(page, "ingresar con error");

  await page.goto("/registro");
  await expect(page.getByRole("button", { name: "Crear cuenta" })).toBeVisible();
  await revisarA11y(page, "registro");

  const ana = await persona(browser, "a11ya");
  const marca = nickUnico("k");
  const url = await crearReceta(ana.page, `Chipa ${marca}`, { publica: true });

  await page.goto(`/explorar?q=${encodeURIComponent(`chipa ${marca}`)}`);
  await expect(page.getByRole("link", { name: new RegExp(`Chipa ${marca}`) })).toBeVisible();
  await revisarA11y(page, "explorar sin sesión");
  await page.goto(url);
  await expect(page.getByRole("heading", { name: `Chipa ${marca}` })).toBeVisible();
  await revisarA11y(page, "receta pública sin sesión");
  await page.goto(`/@${ana.nick}`);
  await expect(page.getByRole("heading", { name: `@${ana.nick}` })).toBeVisible();
  await revisarA11y(page, "perfil sin sesión");
  await page.goto("/recetas/no-existe");
  await revisarA11y(page, "receta inexistente");
  expect(ana.problemas).toEqual([]);
});

test("pantallas con sesión: mis recetas, editor, detalle, explorar, tags, colecciones, perfil y cuenta", async ({ page, browser }) => {
  const marca = nickUnico("k");
  const nick = await registrar(page, "a11y");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await revisarA11y(page, "mis recetas vacía");

  const bechamel = await crearReceta(page, `Bechamel ${marca}`, { publica: true });

  // Editor con todo: ingrediente, paso con la lista de [[ abierta, tags y foto.
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(`Salsa ${marca}`);
  await page.getByLabel("Nombre del ingrediente 1", { exact: true }).fill("Leche");
  await page.getByLabel("Tags", { exact: true }).fill(`salsa-${marca}`);
  await page.getByLabel("Tags", { exact: true }).press("Enter");
  await page.getByLabel("Agregar fotos").setInputFiles(new URL("./fixtures/foto.jpg", import.meta.url).pathname);
  await expect(page.getByRole("list", { name: "Fotos de la receta" }).getByText("Portada")).toBeVisible();
  await page.getByLabel("Descripción de la foto 1").fill("Salsa en la olla");
  await page.getByRole("button", { name: "Agregar paso" }).click();
  const paso = page.getByLabel("Paso 1", { exact: true });
  await paso.pressSequentially(`Sumar la [[Bechamel ${marca}`);
  const opcion = page.getByRole("listbox", { name: "Recetas para usar" }).getByRole("option", { name: new RegExp(`^Bechamel ${marca}`) });
  await expect(opcion).toBeVisible();
  await revisarA11y(page, "editor con la lista de [[ abierta");
  await opcion.click();
  // Con errores de validación a la vista (cantidad inválida).
  await page.getByLabel("Cantidad del ingrediente 1", { exact: true }).fill("mucho");
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page.getByRole("alert").first()).toBeVisible();
  await revisarA11y(page, "editor con errores");
  await page.getByLabel("Cantidad del ingrediente 1", { exact: true }).fill("½");
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("img", { name: "Salsa en la olla" })).toBeVisible();
  await revisarA11y(page, "detalle propio con foto y referencia");
  await page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(page.getByTestId("visibilidad")).toHaveText("Pública");
  const salsa = page.url();

  await page.goto(bechamel);
  await expect(page.getByRole("link", { name: `Salsa ${marca}` })).toBeVisible();
  await revisarA11y(page, "detalle con «Usada en»");

  await page.goto("/");
  await expect(page.getByRole("link", { name: new RegExp(`Salsa ${marca}`) })).toBeVisible();
  await revisarA11y(page, "mis recetas con datos");
  await page.goto(`/?q=${encodeURIComponent("zzzz nada")}`);
  await revisarA11y(page, "mis recetas sin resultados");

  await page.goto(`/explorar?q=${encodeURIComponent(`salsa ${marca}`)}`);
  await expect(page.getByRole("link", { name: new RegExp(`Salsa ${marca}`) })).toBeVisible();
  await revisarA11y(page, "explorar recetas");
  await page.goto(`/explorar?tab=usuarios&q=${encodeURIComponent(nick)}`);
  await expect(page.getByRole("link", { name: `@${nick}` }).last()).toBeVisible();
  await revisarA11y(page, "explorar usuarios");
  await page.goto(`/tags/salsa-${marca}`);
  await expect(page.getByRole("link", { name: new RegExp(`Salsa ${marca}`) }).first()).toBeVisible();
  await revisarA11y(page, "tag");

  // Colecciones: diálogo, lista y detalle (con una no disponible).
  const beto = await persona(browser, "a11yb");
  const privadaDeBeto = await crearReceta(beto.page, `Sopa ${marca}`, { publica: true });
  await page.goto(salsa);
  await page.getByRole("button", { name: "Agregar a colección" }).click();
  const dialogo = page.getByRole("dialog");
  await expect(dialogo).toBeVisible();
  await revisarA11y(page, "diálogo de colecciones vacío");
  await dialogo.getByLabel("Nueva colección").fill(`Favoritas ${marca}`);
  await dialogo.getByRole("button", { name: "Crear y agregar" }).click();
  await expect(dialogo.getByRole("checkbox", { name: new RegExp(`Favoritas ${marca}`) })).toBeChecked();
  await revisarA11y(page, "diálogo de colecciones");
  await dialogo.getByRole("button", { name: "Cerrar" }).click();
  await page.goto(privadaDeBeto);
  await page.getByRole("button", { name: "Agregar a colección" }).click();
  // El tilde es optimista: se espera la respuesta para que el goto de después no corte el POST.
  const agregada = page.waitForResponse((r) => r.request().method() === "POST" && /\/colecciones\/[^/]+\/recetas$/.test(r.url()));
  await page.getByRole("dialog").getByRole("checkbox", { name: new RegExp(`Favoritas ${marca}`) }).check();
  expect((await agregada).ok()).toBe(true);
  await expect(page.getByRole("dialog").getByRole("checkbox", { name: new RegExp(`Favoritas ${marca}`) })).toBeChecked();
  await page.getByRole("dialog").getByRole("button", { name: "Cerrar" }).click();
  await beto.page.goto(privadaDeBeto);
  await beto.page.getByRole("button", { name: "Hacer privada" }).click();
  await expect(beto.page.getByTestId("visibilidad")).toHaveText("Privada");

  await page.goto("/colecciones");
  await expect(page.getByRole("link", { name: `Favoritas ${marca}` })).toBeVisible();
  await revisarA11y(page, "mis colecciones");
  await page.getByRole("link", { name: `Favoritas ${marca}` }).click();
  await expect(page.getByText("Receta no disponible")).toBeVisible();
  await revisarA11y(page, "detalle de colección con una no disponible");

  await page.goto(`/@${nick}`);
  await expect(page.getByRole("heading", { name: `@${nick}` })).toBeVisible();
  await revisarA11y(page, "perfil propio");

  // Cuenta: cada paso del borrado, sin confirmar el último.
  await page.goto("/cuenta");
  await revisarA11y(page, "cuenta");
  await page.getByRole("button", { name: "Eliminar mi cuenta" }).click();
  await revisarA11y(page, "eliminar cuenta: pregunta");
  await page.getByRole("radio", { name: /Sí, que sigan disponibles/ }).check();
  await page.getByRole("button", { name: "Continuar" }).click();
  await revisarA11y(page, "eliminar cuenta: contraseña");
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Continuar" }).click();
  await expect(page.getByRole("button", { name: "Eliminar mi cuenta definitivamente" })).toBeVisible();
  await revisarA11y(page, "eliminar cuenta: confirmación");
  expect(beto.problemas).toEqual([]);
});

test("con el teclado: saltar al contenido, menú, ingresar y crear una receta sin mouse", async ({ page, browser }) => {
  // Una cuenta creada aparte para ingresar con el teclado.
  const otra = await persona(browser, "tecla");
  await otra.page.close();

  await page.goto("/ingresar");
  // Hasta que /auth/yo responde, la ruta de invitados muestra "Cargando…" sin el formulario:
  // con carga, el Tab llegaba antes que el formulario.
  await expect(page.getByLabel("Nick")).toBeVisible();
  await page.keyboard.press("Tab");
  const saltar = page.getByRole("link", { name: "Saltar al contenido" });
  await expect(saltar).toBeFocused();
  await expect(saltar).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(page.locator("#contenido")).toBeFocused();

  // Desde el contenido, Tab llega al nick, a la contraseña y al botón.
  await page.keyboard.press("Tab");
  await expect(page.getByLabel("Nick")).toBeFocused();
  await page.keyboard.type(otra.nick);
  await page.keyboard.press("Tab");
  await expect(page.getByLabel("Contraseña")).toBeFocused();
  await page.keyboard.type(CONTRASENA);
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("nick-actual")).toHaveText(`@${otra.nick}`);

  // Foco visible: el elemento enfocado con Tab tiene contorno.
  await page.keyboard.press("Tab");
  const enfocado = page.locator(":focus");
  await expect(enfocado).toHaveCount(1);
  const contorno = await enfocado.evaluate((el) => {
    const g = (globalThis as unknown as { getComputedStyle: (e: unknown) => { outlineStyle: string; outlineWidth: string } }).getComputedStyle(el);
    return `${g.outlineStyle} ${g.outlineWidth}`;
  });
  expect(contorno).not.toMatch(/^none/);

  // El menú se recorre con Tab hasta "Explorar" y Enter navega; el foco pasa al contenido.
  for (let i = 0; i < 10 && !(await page.getByRole("link", { name: "Explorar" }).evaluate((el) => el === (globalThis as unknown as { document: { activeElement: unknown } }).document.activeElement)); i++) {
    await page.keyboard.press("Tab");
  }
  await expect(page.getByRole("link", { name: "Explorar" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/explorar/);
  await expect(page.locator("#contenido")).toBeFocused();

  // Crear una receta solo con el teclado.
  const nombre = `Teclado ${nickUnico("r")}`;
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).focus();
  await page.keyboard.type(nombre);
  await page.getByLabel("Nombre del ingrediente 1", { exact: true }).focus();
  await page.keyboard.type("Agua");
  await page.getByRole("button", { name: "Guardar" }).focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { name: nombre })).toBeVisible();
  // El selector de porciones funciona con el teclado.
  const antes = Number(await page.getByTestId("porciones").textContent());
  await page.getByRole("button", { name: "Más porciones" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("porciones")).toHaveText(String(antes + 1));
});
