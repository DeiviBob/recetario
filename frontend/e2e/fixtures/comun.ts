import AxeBuilder from "@axe-core/playwright";
import { expect, test as base, type Browser, type BrowserContext, type Page } from "@playwright/test";

// Utilidades compartidas por los e2e de la Fase 9 (accesibilidad, celular, punta a punta).

export const CONTRASENA = "una contraseña de prueba";
export const FOTO = new URL("./foto.jpg", import.meta.url).pathname;

export function nickUnico(prefijo: string): string {
  return `${prefijo}_${Date.now().toString(36)}${Math.floor(Math.random() * 1e6).toString(36)}`;
}

/**
 * Junta las violaciones de CSP que el navegador informa en la consola y los errores de
 * JavaScript sin atrapar: con la CSP real (vite preview) cualquiera de las dos rompe la app.
 */
export function vigilar(context: BrowserContext): string[] {
  const problemas: string[] = [];
  context.on("console", (m) => {
    if (m.type() === "error" && /Content Security Policy/i.test(m.text())) problemas.push(`CSP: ${m.text()}`);
  });
  context.on("weberror", (e) => problemas.push(`JS: ${e.error().message}`));
  return problemas;
}

/** `test` con el contexto vigilado: falla si hubo violaciones de CSP o errores de JS. */
export const test = base.extend<{ vigilado: undefined }>({
  vigilado: [
    async ({ context }, usar) => {
      const problemas = vigilar(context);
      await usar(undefined);
      expect(problemas, "violaciones de CSP o errores de JS").toEqual([]);
    },
    { auto: true },
  ],
});
export { expect };

export interface Persona {
  page: Page;
  nick: string;
  problemas: string[];
}

/** Abre un contexto nuevo (otra persona, otro navegador) y registra una cuenta. */
export async function persona(browser: Browser, prefijo: string, opciones?: Parameters<Browser["newContext"]>[0]): Promise<Persona> {
  const context = await browser.newContext(opciones);
  const problemas = vigilar(context);
  const page = await context.newPage();
  const nick = await registrar(page, prefijo);
  return { page, nick, problemas };
}

export async function registrar(page: Page, prefijo: string): Promise<string> {
  const nick = nickUnico(prefijo);
  await page.goto("/registro");
  await page.getByLabel("Nick").fill(nick);
  await page.getByLabel("Contraseña").fill(CONTRASENA);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await expect(page.getByTestId("nick-actual")).toHaveText(`@${nick}`);
  return nick;
}

/**
 * axe con WCAG 2.2 AA (incluye 2.0 y 2.1): cero violaciones. `donde` nombra la pantalla
 * en el mensaje. Además, en cualquier ancho, la página no se desplaza de costado.
 */
export async function revisarA11y(page: Page, donde: string): Promise<void> {
  const r = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  const resumen = r.violations.map((v) => `${v.id} (${v.impact ?? "?"}): ${v.help}\n  ${v.nodes.map((n) => n.target.join(" ")).join("\n  ")}`);
  expect(resumen, `axe en ${donde}`).toEqual([]);
  await sinScrollHorizontal(page, donde);
}

export async function sinScrollHorizontal(page: Page, donde: string): Promise<void> {
  // tsconfig.node no trae los tipos del DOM: se describe lo que se lee.
  const { ancho, visible } = await page.evaluate(() => {
    const raiz = (globalThis as unknown as { document: { documentElement: { scrollWidth: number; clientWidth: number } } })
      .document.documentElement;
    return { ancho: raiz.scrollWidth, visible: raiz.clientWidth };
  });
  expect(ancho, `scroll horizontal en ${donde}`).toBeLessThanOrEqual(visible);
}

/** Crea una receta con un ingrediente (y opcionalmente una foto) y devuelve su URL. */
export async function crearReceta(page: Page, nombre: string, opciones: { foto?: string; publica?: boolean } = {}): Promise<string> {
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill(nombre);
  await page.getByLabel("Nombre del ingrediente 1", { exact: true }).fill("Harina");
  if (opciones.foto) {
    await page.getByLabel("Agregar fotos").setInputFiles(FOTO);
    await expect(page.getByRole("list", { name: "Fotos de la receta" }).getByText("Portada")).toBeVisible();
    await page.getByLabel("Descripción de la foto 1").fill(opciones.foto);
  }
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  if (opciones.publica) {
    await page.getByRole("button", { name: "Hacer pública" }).click();
    await expect(page.getByTestId("visibilidad")).toHaveText("Pública");
  }
  return page.url();
}
