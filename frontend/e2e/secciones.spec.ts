import { expect, registrar, revisarA11y, test } from "./fixtures/comun";
import type { Page } from "@playwright/test";

// Fase 10: secciones dentro de la receta y cantidades con rango, todo por la interfaz.
// Corre en escritorio y a 375 px.

const ING = "ingredientes";
const PASOS = "pasos";

async function agregarSeccion(page: Page, lista: string, numero: number, titulo: string) {
  const fieldset = page.getByRole("group", { name: lista === ING ? "Ingredientes" : "Pasos" });
  await fieldset.getByRole("button", { name: "Agregar sección" }).click();
  const campo = page.getByLabel(`Título de la sección ${String(numero)} de ${lista}`, { exact: true });
  await expect(campo).toBeFocused();
  await campo.fill(titulo);
}

async function ingrediente(page: Page, n: number, nombre: string, cantidad: string, unidad?: string) {
  await page.getByLabel(`Nombre del ingrediente ${String(n)}`, { exact: true }).fill(nombre);
  await page.getByLabel(`Cantidad del ingrediente ${String(n)}`, { exact: true }).fill(cantidad);
  if (unidad) await page.getByLabel(`Unidad del ingrediente ${String(n)}`, { exact: true }).selectOption(unidad);
}

test("receta con 3 secciones de ingredientes, 2 de pasos y un rango", async ({ page }) => {
  await registrar(page, "secc");
  await page.goto("/recetas/nueva");
  await page.getByLabel("Nombre", { exact: true }).fill("Tarta de verduras");
  await page.getByLabel("Porciones", { exact: true }).fill("4");

  // Ingredientes: la fila vacía inicial se usa en la primera sección (se sube el título).
  await agregarSeccion(page, ING, 1, "Para la masa");
  await page.getByRole("button", { name: "Subir sección 1 de ingredientes" }).click();
  await page.getByRole("button", { name: "Quitar ingrediente 2" }).click();
  await ingrediente(page, 1, "Harina", "250", "g");
  await page.getByRole("button", { name: "Agregar ingrediente" }).click();
  await ingrediente(page, 2, "Manteca", "100", "g");
  await agregarSeccion(page, ING, 2, "Para el relleno");
  await ingrediente(page, 3, "Acelga", "1", "atado");
  await page.getByRole("button", { name: "Agregar ingrediente" }).click();
  await ingrediente(page, 4, "Huevos", "3");
  await agregarSeccion(page, ING, 3, "Para pintar");
  await ingrediente(page, 5, "Leche", "60-70", "ml");

  // Pasos: la sección se agrega solo con el teclado.
  await page.getByLabel("Paso 1", { exact: true }).fill("Mezclar la harina con la manteca.");
  const pasos = page.getByRole("group", { name: "Pasos" });
  await pasos.getByRole("button", { name: "Agregar sección" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByLabel("Título de la sección 1 de pasos", { exact: true })).toBeFocused();
  await page.keyboard.type("La masa");
  await page.getByRole("button", { name: "Subir sección 1 de pasos" }).click();
  await page.getByLabel("Paso 2", { exact: true }).fill("Dejar reposar 30 minutos.");
  await agregarSeccion(page, PASOS, 2, "Armado");
  await page.getByLabel("Paso 3", { exact: true }).fill("Saltear la acelga.");
  await pasos.getByRole("button", { name: "Agregar paso" }).click();
  await page.getByLabel("Paso 4", { exact: true }).fill("Armar y hornear.");
  await revisarA11y(page, "editor con secciones");

  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);

  // Detalle: títulos, grupos y pasos numerados de corrido.
  const ingredientes = page.getByRole("region", { name: "Ingredientes" });
  await expect(ingredientes.getByRole("heading", { level: 3 })).toHaveText(["Para la masa", "Para el relleno", "Para pintar"]);
  await expect(page.getByTestId("ingrediente")).toHaveText([
    "250 g Harina", "100 g Manteca", "1 atado Acelga", "3 Huevos", "60–70 ml Leche",
  ]);
  const detallePasos = page.getByRole("region", { name: "Pasos" });
  await expect(detallePasos.getByRole("heading", { level: 3 })).toHaveText(["La masa", "Armado"]);
  await expect(detallePasos.locator("ol").nth(1)).toHaveAttribute("start", "3");
  await revisarA11y(page, "detalle con secciones");

  // −/+ escala también el rango.
  for (let i = 0; i < 4; i++) await page.getByRole("button", { name: "Más porciones" }).click();
  await expect(page.getByTestId("porciones")).toHaveText("8");
  await expect(page.getByTestId("ingrediente").last()).toHaveText("120–140 ml Leche");
  await expect(page.getByTestId("ingrediente").first()).toHaveText("500 g Harina");

  // Editar: renombrar una sección y quitar otra (sus ítems pasan a la anterior).
  await page.getByRole("link", { name: "Editar" }).click();
  await page.getByLabel("Título de la sección 3 de ingredientes", { exact: true }).fill("Para el glaseado");
  await page.getByRole("button", { name: "Quitar sección 2 de ingredientes" }).click();
  await expect(page.getByLabel("Título de la sección 1 de ingredientes", { exact: true })).toBeFocused();
  await expect(page.getByLabel("Cantidad del ingrediente 5", { exact: true })).toHaveValue("60-70");
  await page.getByRole("button", { name: "Guardar" }).click();
  await expect(page).toHaveURL(/\/recetas\/[0-9a-f-]{36}$/);
  await expect(ingredientes.getByRole("heading", { level: 3 })).toHaveText(["Para la masa", "Para el glaseado"]);
  await expect(ingredientes.getByRole("list").first().getByTestId("ingrediente")).toHaveText([
    "250 g Harina", "100 g Manteca", "1 atado Acelga", "3 Huevos",
  ]);
  await expect(detallePasos.getByRole("heading", { level: 3 })).toHaveText(["La masa", "Armado"]);
});
