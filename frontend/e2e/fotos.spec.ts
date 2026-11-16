import { expect, test, type Page } from "@playwright/test";

// Criterios de aceptación de la Fase 4 (docs/PLAN.md) contra la API real.
// e2e/fixtures/foto.jpg: 400×200 (izquierda roja, derecha azul) con EXIF
// Orientation=6 y un IFD de GPS con el texto "GPS-SECRETO-RECETARIO".

const CONTRASENA = "una contraseña de prueba";

/** Lo que se lee de un <img> en el navegador (los e2e no cargan la lib DOM de TS). */
interface Imagen {
  naturalWidth: number;
  naturalHeight: number;
}
const ancho = (img: unknown) => (img as Imagen).naturalWidth;
const alto = (img: unknown) => (img as Imagen).naturalHeight;
const FOTO = new URL("./fixtures/foto.jpg", import.meta.url).pathname;

async function registrar(page: Page): Promise<string> {
  const nick = `fot_${Date.now().toString(36)}${Math.floor(Math.random() * 1e6).toString(36)}`;
  await page.goto("/registro");
  await page.getByLabel("Nick").fill(nick);
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByTestId("nick-actual")).toHaveText(`@${nick}`);
  return nick;
}

/** Crea una receta con la foto de prueba y devuelve el id de la receta y el mediaId. */
async function crearConFoto(page: Page, nombre: string): Promise<{ receta: string; media: string }> {
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(nombre);
  await page.getByLabel("Agregar fotos").setInputFiles(FOTO);
  const fotos = page.getByRole("list", { name: "Fotos de la receta" });
  await expect(fotos.getByText("Portada")).toBeVisible();
  await page.getByLabel("Descripción de la foto 1").fill("Recién salida");
  const src = (await fotos.getByRole("img").getAttribute("src")) ?? "";
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  return { receta: page.url().split("/").pop() ?? "", media: src.split("/")[4] ?? "" };
}

test("la foto se guarda sin EXIF, orientada, y la portada aparece en las tarjetas", async ({ page }) => {
  await registrar(page);
  const { media } = await crearConFoto(page, "Tarta con foto");

  // Detalle: la foto en tamaño pantalla, con la orientación EXIF aplicada (vertical).
  const grande = page.getByRole("img", { name: "Recién salida" });
  await expect(grande).toHaveAttribute("src", `/api/v1/media/${media}/pantalla`);
  await expect.poll(() => grande.evaluate(ancho)).toBe(200);
  expect(await grande.evaluate(alto)).toBe(400);

  // Lo que sirve el backend no tiene EXIF ni el GPS del original.
  const r = await page.request.get(`/api/v1/media/${media}/pantalla`);
  expect(r.status()).toBe(200);
  expect(r.headers()["cache-control"]).toBe("private, no-cache");
  const cuerpo = (await r.body()).toString("latin1");
  expect(cuerpo).not.toContain("GPS-SECRETO-RECETARIO");
  expect(cuerpo).not.toContain("Exif");

  // Aceptación: la portada aparece en las tarjetas de "Mis recetas".
  await page.goto("/");
  const tarjeta = page.getByRole("link", { name: /Tarta con foto/ });
  await expect(tarjeta.getByTestId("portada")).toHaveAttribute("src", `/api/v1/media/${media}/miniatura`);
  await expect.poll(() => tarjeta.getByTestId("portada").evaluate(ancho)).toBeGreaterThan(0);
});

test("una foto de una receta privada da 404 para otro usuario", async ({ page, browser }) => {
  await registrar(page);
  const { receta, media } = await crearConFoto(page, "Secreta con foto");
  expect((await page.request.get(`/api/v1/media/${media}/miniatura`)).status()).toBe(200);

  const otro = await browser.newContext();
  const pagOtro = await otro.newPage();
  await registrar(pagOtro);
  for (const tamano of ["miniatura", "pantalla"]) {
    expect((await pagOtro.request.get(`/api/v1/media/${media}/${tamano}`)).status()).toBe(404);
  }

  // Pública → la ve; vuelve a privada → 404 de nuevo.
  await page.goto(`/recetas/${receta}`);
  await page.getByRole("button", { name: "Hacer pública" }).click();
  await expect(page.getByTestId("visibilidad")).toHaveText("Pública");
  expect((await pagOtro.request.get(`/api/v1/media/${media}/pantalla`)).status()).toBe(200);
  await page.getByRole("button", { name: "Hacer privada" }).click();
  await expect(page.getByTestId("visibilidad")).toHaveText("Privada");
  expect((await pagOtro.request.get(`/api/v1/media/${media}/pantalla`)).status()).toBe(404);
  await otro.close();
});
