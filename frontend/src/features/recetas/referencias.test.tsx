import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Receta } from "../../api/cliente";
import { apiFalsa, problema, problemaConDetalle, renderizarApp } from "../../test/app";

afterEach(() => {
  vi.restoreAllMocks();
});

const YO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "david_93" };
const SALSA = "0193f0a2-7c1e-7b3a-9d2f-1a2b3c4d5e6f";
const BECH = "0193f0a2-0000-7000-8000-00000000be01";
const OCULTA = "0193f0a2-0000-7000-8000-00000000dead";
const CON_SESION = { status: 200, cuerpo: YO };
const VACIA = { status: 200, cuerpo: { recetas: [], siguienteCursor: null } };

function receta(cambios: Partial<Receta> = {}): Receta {
  return {
    id: SALSA,
    usuarioId: YO.id,
    autor: { nick: YO.nick },
    visibilidad: "publica",
    basadaEn: null, basadaEnResuelta: null,
    nombre: "Salsa crema",
    porcionesBase: 4,
    porcionesElegidas: 4,
    ingredientes: [{
      id: "0193f0a2-0000-7000-8000-0000000000a1", orden: 0, nombre: "Bechamel", cantidad: 500, cantidadMax: null, unidad: "ml",
      nota: `Ver [[${BECH}|la bechamel]]`, seccion: null, cantidadEscalada: 500, cantidadMaxEscalada: null,
      cantidadMostrada: "500 ml",
    }],
    pasos: [
      { id: "0193f0a2-0000-7000-8000-0000000000b1", orden: 0, texto: `Calentar la [[${BECH}|bechamel]] a fuego bajo.`, seccion: null },
      { id: "0193f0a2-0000-7000-8000-0000000000b2", orden: 1, texto: `Agregar el [[${OCULTA}|caldo de la abuela]].`, seccion: null },
    ],
    observaciones: [],
    fotos: [],
    tags: [],
    referencias: [BECH, OCULTA],
    referenciasResueltas: { [BECH]: { disponible: true, nombre: "Bechamel" }, [OCULTA]: { disponible: false } },
    avisos: [],
    creadaEn: "2026-11-16T10:00:00Z",
    actualizadaEn: "2026-11-16T10:00:00Z",
    version: 3,
    ...cambios,
  };
}

function usadaEn(n: number, desde = 1, siguiente: string | null = null) {
  return {
    status: 200,
    cuerpo: {
      recetas: Array.from({ length: n }, (_, i) => ({
        id: `0193f0a2-0000-7000-8000-${String(desde + i).padStart(12, "0")}`,
        nombre: `Lasaña ${String(desde + i)}`,
        autor: { nick: "otra" },
      })),
      siguienteCursor: siguiente,
    },
  };
}

describe("detalle: referencias", () => {
  it("pinta enlaces, «receta no disponible» sin nombre y «Esta receta usa»", async () => {
    apiFalsa({ "GET /auth/yo": CON_SESION, [`GET /recetas/${SALSA}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${SALSA}/usada-en`]: VACIA });
    renderizarApp(`/recetas/${SALSA}`);
    expect(await screen.findByRole("heading", { name: "Salsa crema" })).toBeInTheDocument();

    const enlace = screen.getByRole("link", { name: "bechamel" });
    expect(enlace).toHaveAttribute("href", `/recetas/${BECH}`);
    expect(screen.getByRole("link", { name: "la bechamel" })).toHaveAttribute("href", `/recetas/${BECH}`);
    // R8: el texto del autor queda, sin enlace, con la marca.
    const paso2 = screen.getByText(/Agregar el/).closest("li");
    expect(paso2).toHaveTextContent("Agregar el caldo de la abuela (receta no disponible).");
    expect(within(paso2 as HTMLElement).queryByRole("link")).not.toBeInTheDocument();

    const usa = screen.getByRole("region", { name: "Esta receta usa" });
    expect(within(usa).getByRole("link", { name: "Bechamel" })).toHaveAttribute("href", `/recetas/${BECH}`);
    expect(within(usa).getByText("Receta no disponible")).toBeInTheDocument();
    // Sin recetas que la usen, no hay sección "Usada en".
    expect(screen.queryByRole("region", { name: "Usada en" })).not.toBeInTheDocument();
  });

  it("«Usada en» con autor y «Ver más» por cursor", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${SALSA}`]: { status: 200, cuerpo: receta({ referencias: [], referenciasResueltas: {} }) },
      [`GET /recetas/${SALSA}/usada-en`]: (req) =>
        new URL(req.url).searchParams.get("cursor") === "c2" ? usadaEn(1, 3) : usadaEn(2, 1, "c2"),
    });
    renderizarApp(`/recetas/${SALSA}`);
    const seccion = await screen.findByRole("region", { name: "Usada en" });
    expect(within(seccion).getByRole("link", { name: "Lasaña 1" })).toBeInTheDocument();
    expect(within(seccion).getAllByText("de @otra")).toHaveLength(2);
    await userEvent.click(within(seccion).getByRole("button", { name: "Ver más" }));
    expect(await within(seccion).findByRole("link", { name: "Lasaña 3" })).toBeInTheDocument();
    expect(within(seccion).queryByRole("button", { name: "Ver más" })).not.toBeInTheDocument();
  });

  it("«Usada en» con error muestra reintentar", async () => {
    let fallar = true;
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${SALSA}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${SALSA}/usada-en`]: () => (fallar ? problema(500, "error_interno") : usadaEn(1)),
    });
    renderizarApp(`/recetas/${SALSA}`);
    const seccion = await screen.findByRole("region", { name: "Usada en" });
    expect(within(seccion).getByRole("alert")).toBeInTheDocument();
    fallar = false;
    await userEvent.click(within(seccion).getByRole("button", { name: "Reintentar" }));
    expect(await within(seccion).findByRole("link", { name: "Lasaña 1" })).toBeInTheDocument();
  });

  it("muestra el aviso de ciclo que manda el editor", async () => {
    const aviso = { codigo: "ciclo_referencias" as const, ocultas: 1, recetas: [
      { id: SALSA, nombre: "Salsa crema" }, { id: BECH, nombre: "Bechamel" }, { id: SALSA, nombre: "Salsa crema" },
    ] };
    const guardada = receta({ version: 4, avisos: [aviso] });
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${SALSA}`]: { status: 200, cuerpo: receta() },
      [`PUT /recetas/${SALSA}`]: { status: 200, cuerpo: guardada },
      [`GET /recetas/${SALSA}/usada-en`]: VACIA,
      "GET /mis/recetas": VACIA,
    });
    const { router } = renderizarApp(`/recetas/${SALSA}/editar`);
    await userEvent.click(await screen.findByRole("button", { name: "Guardar" }));
    const estado = (await screen.findByText("Se guardó, pero esta receta forma un ciclo:")).closest("[role=status]");
    expect(estado).toHaveTextContent("Se guardó, pero esta receta forma un ciclo:");
    expect(estado).toHaveTextContent("Salsa crema → Bechamel → Salsa crema (pasa también por 1 receta que no podés ver).");
    expect(router.state.location.pathname).toBe(`/recetas/${SALSA}`);
  });
});

describe("detalle: confirmación cuando otras recetas la usan", () => {
  const enUso = problemaConDetalle(409, "receta_en_uso", {
    usadaEn: [{ id: BECH, nombre: "Lasaña de @otra" }], visibles: 1, ocultas: 2,
  });

  it("borrar: 409 receta_en_uso → lista y «Borrar igual» confirma", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(true);
    const llamadas = apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${SALSA}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${SALSA}/usada-en`]: usadaEn(1),
      [`DELETE /recetas/${SALSA}`]: (req) =>
        new URL(req.url).searchParams.get("confirmar") === "true" ? { status: 204 } : enUso,
      "GET /mis/recetas": VACIA,
    });
    const { router } = renderizarApp(`/recetas/${SALSA}`);
    await userEvent.click(await screen.findByRole("button", { name: "Borrar" }));
    const dialogo = await screen.findByRole("alertdialog", { name: "«Salsa crema» se usa en otras recetas" });
    expect(dialogo).toHaveTextContent("va a aparecer como «receta no disponible»");
    expect(within(dialogo).getByRole("link", { name: "Lasaña de @otra" })).toBeInTheDocument();
    expect(dialogo).toHaveTextContent("También la usan 2 recetas que no podés ver.");
    expect(screen.queryByText("Otras recetas usan esta receta.")).not.toBeInTheDocument();

    await userEvent.click(within(dialogo).getByRole("button", { name: "Borrar igual" }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/");
    });
    const borrados = llamadas.filter((l) => l.clave === `DELETE /recetas/${SALSA}`);
    expect(borrados).toHaveLength(2);
  });

  it("borrar: «Cancelar» cierra sin borrar", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(true);
    const llamadas = apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${SALSA}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${SALSA}/usada-en`]: usadaEn(1),
      [`DELETE /recetas/${SALSA}`]: enUso,
    });
    renderizarApp(`/recetas/${SALSA}`);
    await userEvent.click(await screen.findByRole("button", { name: "Borrar" }));
    await userEvent.click(await screen.findByRole("button", { name: "Cancelar" }));
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(llamadas.filter((l) => l.clave === `DELETE /recetas/${SALSA}`)).toHaveLength(1);
  });

  it("hacer privada: 409 receta_en_uso → «Dejarán de verla» y confirma con la versión", async () => {
    const urls: string[] = [];
    const llamadas = apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${SALSA}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${SALSA}/usada-en`]: usadaEn(1),
      [`PUT /recetas/${SALSA}/visibilidad`]: (req) => {
        urls.push(req.url);
        return new URL(req.url).searchParams.get("confirmar") === "true"
          ? { status: 200, cuerpo: receta({ visibilidad: "privada", version: 4 }) }
          : problemaConDetalle(409, "receta_en_uso", { usadaEn: [], visibles: 0, ocultas: 1 });
      },
    });
    renderizarApp(`/recetas/${SALSA}`);
    await userEvent.click(await screen.findByRole("button", { name: "Hacer privada" }));
    const dialogo = await screen.findByRole("alertdialog");
    expect(dialogo).toHaveTextContent("dejarán de verla");
    expect(dialogo).toHaveTextContent("También la usa 1 receta que no podés ver.");
    await userEvent.click(within(dialogo).getByRole("button", { name: "Hacerla privada igual" }));
    expect(await screen.findByRole("button", { name: "Hacer pública" })).toBeInTheDocument();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(urls.map((u) => new URL(u).searchParams.get("confirmar"))).toEqual([null, "true"]);
    const cuerpos = llamadas.filter((l) => l.clave === `PUT /recetas/${SALSA}/visibilidad`).map((l) => l.cuerpo);
    expect(cuerpos).toEqual([{ visibilidad: "privada", version: 3 }, { visibilidad: "privada", version: 3 }]);
  });
});

describe("editor: autocompletado de [[", () => {
  const nueva = { status: 201, cuerpo: receta({ id: SALSA }) };
  const sugerencias = {
    status: 200,
    cuerpo: { recetas: [
      { id: BECH, nombre: "Bechamel [clásica]", autor: { nick: YO.nick }, esMia: true },
      { id: OCULTA, nombre: "Bechamel vegana", autor: { nick: "otra" }, esMia: false },
    ] },
  };

  it("al escribir [[ busca, se elige con flechas y Enter inserta [[id|nombre]]", async () => {
    const pedidos: URL[] = [];
    const llamadas = apiFalsa({
      "GET /auth/yo": CON_SESION,
      "GET /recetas/referenciables": (req) => {
        pedidos.push(new URL(req.url));
        return sugerencias;
      },
      "POST /recetas": nueva,
      [`GET /recetas/${SALSA}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${SALSA}/usada-en`]: VACIA,
      "GET /mis/recetas": VACIA,
    });
    renderizarApp("/recetas/nueva");
    await userEvent.type(await screen.findByLabelText("Nombre"), "Salsa crema");
    await userEvent.click(screen.getByRole("button", { name: "Agregar paso" }));
    const paso = screen.getByLabelText("Paso 1");
    // En user-event "[[" escribe un "[" literal.
    await userEvent.type(paso, "Calentar la [[[[bech");

    const lista = await screen.findByRole("listbox", { name: "Recetas para usar" });
    expect(within(lista).getAllByRole("option")).toHaveLength(2);
    expect(within(lista).getByRole("option", { name: /Bechamel vegana · @otra/ })).toBeInTheDocument();
    await waitFor(() => {
      expect(pedidos.at(-1)?.searchParams.get("q")).toBe("bech");
    });
    expect(paso).toHaveAttribute("aria-activedescendant", within(lista).getAllByRole("option")[0]?.id);

    await userEvent.keyboard("{ArrowDown}{ArrowUp}{Enter}");
    expect(paso).toHaveValue(`Calentar la [[${BECH}|Bechamel clásica]]`);
    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
    expect(screen.getByText("Usa: Bechamel clásica")).toBeInTheDocument();
    await userEvent.type(paso, " a fuego bajo.");
    expect(paso).toHaveValue(`Calentar la [[${BECH}|Bechamel clásica]] a fuego bajo.`);

    await userEvent.click(screen.getByRole("button", { name: "Guardar" }));
    await waitFor(() => {
      expect(llamadas.find((l) => l.clave === "POST /recetas")).toBeDefined();
    });
    const cuerpo = llamadas.find((l) => l.clave === "POST /recetas")?.cuerpo as { pasos: { texto: string }[] };
    expect(cuerpo.pasos[0]?.texto).toBe(`Calentar la [[${BECH}|Bechamel clásica]] a fuego bajo.`);
  });

  it("Escape cierra la lista; al editar no se sugiere a sí misma (excluir)", async () => {
    const pedidos: URL[] = [];
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${SALSA}`]: { status: 200, cuerpo: receta() },
      "GET /mis/tags": { status: 200, cuerpo: { tags: [] } },
      "GET /recetas/referenciables": (req) => {
        pedidos.push(new URL(req.url));
        return { status: 200, cuerpo: { recetas: [] } };
      },
    });
    renderizarApp(`/recetas/${SALSA}/editar`);
    const obs = await screen.findByLabelText("Nota del ingrediente 1");
    await userEvent.clear(obs);
    await userEvent.type(obs, "[[[[xy");
    expect(await screen.findByText(/No hay recetas con ese nombre\./)).toBeInTheDocument();
    expect(screen.getByText(/Escribí 3 letras o más/)).toBeInTheDocument();
    await waitFor(() => {
      expect(pedidos.at(-1)?.searchParams.get("excluir")).toBe(SALSA);
    });
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByText(/No hay recetas con ese nombre/)).not.toBeInTheDocument();
    expect(obs).toHaveValue("[[xy");
  });

  it("422 referencia_invalida se muestra en el paso", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      "POST /recetas": problema(422, "validacion", [{ campo: "pasos[0].texto", codigo: "referencia_invalida" }]),
    });
    renderizarApp("/recetas/nueva");
    await userEvent.type(await screen.findByLabelText("Nombre"), "X");
    await userEvent.click(screen.getByRole("button", { name: "Agregar paso" }));
    await userEvent.type(screen.getByLabelText("Paso 1"), `Ver [[[[${BECH}|b]]`);
    await userEvent.click(screen.getByRole("button", { name: "Guardar" }));
    expect(await screen.findByText(/Usa una receta que no existe o que no podés ver/)).toBeInTheDocument();
    expect(screen.getByLabelText("Paso 1")).toHaveAttribute("aria-invalid", "true");
  });
});
