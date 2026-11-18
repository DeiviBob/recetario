import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Receta } from "../../api/cliente";
import { apiFalsa, renderizarApp } from "../../test/app";

afterEach(() => {
  vi.restoreAllMocks();
});

const YO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "david_93" };
const ID = "0193f0a2-7c1e-7b3a-9d2f-1a2b3c4d5e6f";
const VACIA = { status: 200, cuerpo: { recetas: [], siguienteCursor: null } };

type Ingrediente = Receta["ingredientes"][number];

function ing(n: number, nombre: string, seccion: string | null, cantidad: number | null, cantidadMax: number | null, unidad: string | null): Ingrediente {
  return {
    id: `0193f0a2-0000-7000-8000-0000000000a${String(n)}`, orden: n, nombre, cantidad, cantidadMax, unidad,
    nota: null, seccion, cantidadEscalada: cantidad, cantidadMaxEscalada: cantidadMax, cantidadMostrada: null,
  };
}

function tarta(): Receta {
  return {
    id: ID, usuarioId: YO.id, autor: { nick: YO.nick }, visibilidad: "privada",
    basadaEn: null, basadaEnResuelta: null,
    nombre: "Tarta de verduras", porcionesBase: 4, porcionesElegidas: 4,
    ingredientes: [
      ing(1, "Harina", "Para la masa", 250, null, "g"),
      ing(2, "Manteca", "Para la masa", 100, null, "g"),
      ing(3, "Acelga", "Para el relleno", 1, null, "atado"),
      ing(4, "Leche", "Para pintar", 60, 70, "ml"),
    ],
    pasos: [
      { id: "0193f0a2-0000-7000-8000-0000000000b1", orden: 0, texto: "Amasar.", seccion: "La masa" },
      { id: "0193f0a2-0000-7000-8000-0000000000b2", orden: 1, texto: "Reposar.", seccion: "La masa" },
      { id: "0193f0a2-0000-7000-8000-0000000000b3", orden: 2, texto: "Armar.", seccion: "Armado" },
    ],
    observaciones: [], fotos: [], tags: [], referencias: [], referenciasResueltas: {}, avisos: [],
    creadaEn: "2026-11-16T10:00:00Z", actualizadaEn: "2026-11-16T10:00:00Z", version: 1,
  };
}

function api(receta: Receta, extra: Parameters<typeof apiFalsa>[0] = {}) {
  return apiFalsa({
    "GET /auth/yo": { status: 200, cuerpo: YO },
    [`GET /recetas/${ID}`]: { status: 200, cuerpo: receta },
    [`GET /recetas/${ID}/usada-en`]: VACIA,
    "GET /mis/recetas": VACIA,
    "GET /mis/tags": { status: 200, cuerpo: { tags: [] } },
    ...extra,
  });
}

describe("detalle con secciones", () => {
  it("agrupa los ingredientes, numera los pasos de corrido y escala el rango", async () => {
    api(tarta());
    renderizarApp(`/recetas/${ID}`);
    expect(await screen.findByRole("heading", { name: "Tarta de verduras" })).toBeInTheDocument();
    const ingredientes = screen.getByRole("region", { name: "Ingredientes" });
    expect(within(ingredientes).getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual([
      "Para la masa", "Para el relleno", "Para pintar",
    ]);
    const listas = within(ingredientes).getAllByRole("list");
    expect(listas.map((l) => within(l).getAllByRole("listitem").length)).toEqual([2, 1, 1]);
    const textos = () => screen.getAllByTestId("ingrediente").map((li) => li.textContent);
    expect(textos()).toContain("60–70 ml Leche");

    const pasos = screen.getByRole("region", { name: "Pasos" });
    expect(within(pasos).getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual(["La masa", "Armado"]);
    const ols = within(pasos).getAllByRole("list");
    expect(ols.map((o) => o.getAttribute("start"))).toEqual([null, "3"]);

    await userEvent.click(screen.getByRole("button", { name: "Más porciones" }));
    await userEvent.click(screen.getByRole("button", { name: "Más porciones" }));
    await userEvent.click(screen.getByRole("button", { name: "Más porciones" }));
    await userEvent.click(screen.getByRole("button", { name: "Más porciones" }));
    expect(screen.getByTestId("porciones")).toHaveTextContent("8");
    expect(textos()).toContain("120–140 ml Leche");
  });

  it("sin secciones no hay títulos ni start: se ve como antes", async () => {
    const r = tarta();
    api({ ...r, ingredientes: r.ingredientes.map((i) => ({ ...i, seccion: null })), pasos: r.pasos.map((p) => ({ ...p, seccion: null })) });
    renderizarApp(`/recetas/${ID}`);
    expect(await screen.findByRole("heading", { name: "Tarta de verduras" })).toBeInTheDocument();
    expect(screen.queryAllByRole("heading", { level: 3 })).toHaveLength(0);
    const pasos = screen.getByRole("region", { name: "Pasos" });
    expect(within(pasos).getAllByRole("list")).toHaveLength(1);
    expect(within(pasos).getByRole("list")).not.toHaveAttribute("start");
  });
});

describe("editor con secciones", () => {
  it("carga los títulos, agrega una sección con el teclado y la manda en cada ítem", async () => {
    const llamadas = api(tarta(), { [`PUT /recetas/${ID}`]: { status: 200, cuerpo: tarta() } });
    renderizarApp(`/recetas/${ID}/editar`);
    const u = userEvent.setup();
    expect(await screen.findByLabelText("Título de la sección 1 de ingredientes")).toHaveValue("Para la masa");
    expect(screen.getByLabelText("Título de la sección 3 de ingredientes")).toHaveValue("Para pintar");
    expect(screen.getByLabelText("Cantidad del ingrediente 4")).toHaveValue("60-70");
    // Los pasos se numeran de corrido aunque haya títulos en el medio.
    expect(screen.getByLabelText("Paso 3")).toHaveValue("Armar.");

    // Agregar sección con el teclado: el foco va al título nuevo.
    const botones = screen.getAllByRole("button", { name: "Agregar sección" });
    botones[0]?.focus();
    await u.keyboard("{Enter}");
    const nuevo = screen.getByLabelText("Título de la sección 4 de ingredientes");
    await waitFor(() => {
      expect(nuevo).toHaveFocus();
    });
    await u.keyboard("Para decorar");
    await u.type(screen.getByLabelText("Nombre del ingrediente 5"), "Sésamo");

    // Quitar "Para el relleno": la acelga pasa a "Para la masa"; el foco, al título anterior.
    await u.click(screen.getByRole("button", { name: "Quitar sección 2 de ingredientes" }));
    await waitFor(() => {
      expect(screen.getByLabelText("Título de la sección 1 de ingredientes")).toHaveFocus();
    });
    await u.click(screen.getByRole("button", { name: "Guardar" }));

    await waitFor(() => {
      expect(llamadas.some((l) => l.clave === `PUT /recetas/${ID}`)).toBe(true);
    });
    const cuerpo = llamadas.find((l) => l.clave === `PUT /recetas/${ID}`)?.cuerpo as {
      ingredientes: { nombre: string; seccion: string | null; cantidad: number | null; cantidadMax: number | null }[];
      pasos: { seccion: string | null }[];
    };
    expect(cuerpo.ingredientes.map((i) => [i.nombre, i.seccion])).toEqual([
      ["Harina", "Para la masa"], ["Manteca", "Para la masa"], ["Acelga", "Para la masa"],
      ["Leche", "Para pintar"], ["Sésamo", "Para decorar"],
    ]);
    expect(cuerpo.ingredientes[3]).toMatchObject({ cantidad: 60, cantidadMax: 70 });
    expect(cuerpo.pasos.map((p) => p.seccion)).toEqual(["La masa", "La masa", "Armado"]);
  });

  it("valida el rango antes de enviar", async () => {
    const llamadas = api(tarta());
    renderizarApp(`/recetas/${ID}/editar`);
    const u = userEvent.setup();
    const cantidad = await screen.findByLabelText("Cantidad del ingrediente 4");
    await u.clear(cantidad);
    await u.type(cantidad, "70-60");
    await u.click(screen.getByRole("button", { name: "Guardar" }));
    expect(await screen.findByText(/el máximo tiene que ser mayor que el mínimo/u)).toBeInTheDocument();
    expect(cantidad).toHaveAttribute("aria-invalid", "true");
    expect(llamadas.some((l) => l.clave === `PUT /recetas/${ID}`)).toBe(false);
  });
});
