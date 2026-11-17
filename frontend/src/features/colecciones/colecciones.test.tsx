import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Coleccion, ItemColeccion, Receta } from "../../api/cliente";
import { apiFalsa, problema, problemaConDetalle, renderizarApp, SIN_SESION, type RespuestaFalsa } from "../../test/app";

afterEach(() => {
  vi.restoreAllMocks();
});

const YO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "david_93" };
const OTRA = { id: "0193b2a4-0000-7000-8000-000000000002", nick: "ana" };
const CON_SESION = { status: 200, cuerpo: YO };
const COL = "0193c0c0-0000-7000-8000-000000000001";
const REC = (n: number) => `0193f0a2-0000-7000-8000-${String(n).padStart(12, "0")}`;

function coleccion(cambios: Partial<Coleccion> = {}): Coleccion {
  return {
    id: COL,
    usuarioId: YO.id,
    autor: { nick: YO.nick },
    nombre: "Para el finde",
    descripcion: null,
    visibilidad: "privada",
    cantidadRecetas: 2,
    creadaEn: "2026-11-16T10:00:00Z",
    actualizadaEn: "2026-11-16T10:00:00Z",
    version: 1,
    ...cambios,
  };
}

function disponible(n: number, nombre: string, autor = OTRA.nick): ItemColeccion {
  return { disponible: true, recetaId: REC(n), receta: { id: REC(n), nombre, autor: { nick: autor }, porcionesBase: 4, tags: [], portada: null } };
}

function items(lista: ItemColeccion[], siguienteCursor: string | null = null): RespuestaFalsa {
  return { status: 200, cuerpo: { recetas: lista, siguienteCursor } };
}

describe("/colecciones/:id", () => {
  it("una colección privada ajena (404) se ve como no disponible, sin datos", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /colecciones/${COL}`]: problema(404, "no_encontrado"),
      [`GET /colecciones/${COL}/recetas`]: problema(404, "no_encontrado"),
    });
    renderizarApp(`/colecciones/${COL}`);
    expect(await screen.findByRole("heading", { name: "Colección no disponible" })).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent("Esta colección no existe o no está disponible.");
  });

  it("una pública ajena: las recetas visibles con enlace, las otras «no disponible» sin nombre ni acciones", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /colecciones/${COL}`]: { status: 200, cuerpo: coleccion({ usuarioId: OTRA.id, autor: { nick: OTRA.nick }, visibilidad: "publica" }) },
      [`GET /colecciones/${COL}/recetas`]: items([disponible(1, "Chipa"), { disponible: false }]),
    });
    renderizarApp(`/colecciones/${COL}`);
    expect(await screen.findByRole("heading", { name: "Para el finde" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "@ana" })).toHaveAttribute("href", "/@ana");
    const lista = await screen.findByRole("list", { name: "Recetas de la colección" });
    const [visible, oculta] = within(lista).getAllByRole("listitem");
    if (!visible || !oculta) throw new Error("se esperaban dos ítems");
    expect(within(visible).getByRole("link", { name: "Chipa" })).toHaveAttribute("href", `/recetas/${REC(1)}`);
    expect(oculta).toHaveTextContent("Receta no disponible");
    expect(within(oculta).queryByRole("link")).not.toBeInTheDocument();
    // No es mía: nada para editar, quitar ni reordenar.
    expect(screen.queryByRole("button", { name: /Quitar|Subir|Bajar|Editar|Borrar/ })).not.toBeInTheDocument();
  });

  it("sin sesión se puede ver una colección pública", async () => {
    apiFalsa({
      "GET /auth/yo": SIN_SESION,
      [`GET /colecciones/${COL}`]: { status: 200, cuerpo: coleccion({ usuarioId: OTRA.id, autor: { nick: OTRA.nick }, visibilidad: "publica" }) },
      [`GET /colecciones/${COL}/recetas`]: items([disponible(1, "Chipa")]),
    });
    renderizarApp(`/colecciones/${COL}`);
    expect(await screen.findByRole("link", { name: "Chipa" })).toBeInTheDocument();
  });

  it("el dueño puede quitar una receta no disponible", async () => {
    let quitada = false;
    const llamadas = apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /colecciones/${COL}`]: { status: 200, cuerpo: coleccion() },
      [`GET /colecciones/${COL}/recetas`]: () => items(quitada ? [disponible(1, "Chipa")] : [disponible(1, "Chipa"), { disponible: false, recetaId: REC(2) }]),
      [`DELETE /colecciones/${COL}/recetas/${REC(2)}`]: () => {
        quitada = true;
        return { status: 204 };
      },
    });
    renderizarApp(`/colecciones/${COL}`);
    const lista = await screen.findByRole("list", { name: "Recetas de la colección" });
    await userEvent.click(within(lista).getByRole("button", { name: "Quitar" }));
    await waitFor(() => { expect(within(lista).getAllByRole("listitem")).toHaveLength(1); });
    expect(llamadas.some((l) => l.clave === `DELETE /colecciones/${COL}/recetas/${REC(2)}`)).toBe(true);
  });

  it("el dueño sube y baja recetas (posición en toda la colección)", async () => {
    const movidas: unknown[] = [];
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /colecciones/${COL}`]: { status: 200, cuerpo: coleccion({ cantidadRecetas: 3 }) },
      [`GET /colecciones/${COL}/recetas`]: items([disponible(1, "Uno"), disponible(2, "Dos"), disponible(3, "Tres")]),
      [`PUT /colecciones/${COL}/orden`]: async (req) => {
        movidas.push(await req.json());
        return { status: 204 };
      },
    });
    renderizarApp(`/colecciones/${COL}`);
    await screen.findByRole("link", { name: "Dos" });
    expect(screen.getByRole("button", { name: "Subir «Uno»" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Bajar «Tres»" })).toBeDisabled();
    await userEvent.click(screen.getByRole("button", { name: "Subir «Dos»" }));
    await userEvent.click(screen.getByRole("button", { name: "Bajar «Dos»" }));
    await waitFor(() => {
      expect(movidas).toEqual([{ recetaId: REC(2), posicion: 0 }, { recetaId: REC(2), posicion: 2 }]);
    });
  });

  it("el dueño edita nombre y visibilidad; un 409 ofrece recargar", async () => {
    const enviados: unknown[] = [];
    let actual = coleccion();
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /colecciones/${COL}`]: () => ({ status: 200, cuerpo: actual }),
      [`GET /colecciones/${COL}/recetas`]: items([]),
      [`PUT /colecciones/${COL}`]: async (req) => {
        enviados.push(await req.json());
        if (enviados.length > 1) return problemaConDetalle(409, "conflicto_version", { versionActual: 5 });
        actual = coleccion({ visibilidad: "publica", version: 2 });
        return { status: 200, cuerpo: actual };
      },
    });
    renderizarApp(`/colecciones/${COL}`);
    expect(await screen.findByText("Todavía no hay recetas en esta colección.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Hacer pública" }));
    expect(await screen.findByText("Pública")).toBeInTheDocument();
    expect(enviados[0]).toEqual({ nombre: "Para el finde", descripcion: null, visibilidad: "publica", version: 1 });
    // Una pública avisa que las recetas privadas solo las ve el dueño.
    expect(screen.getByText(/Las recetas privadas que agregues solo las ves vos/)).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Editar" }));
    const nombre = screen.getByLabelText("Nombre");
    await userEvent.clear(nombre);
    await userEvent.type(nombre, "Finde largo");
    await userEvent.click(screen.getByRole("button", { name: "Guardar" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Otro dispositivo guardó cambios en esta colección.");
    expect(enviados[1]).toMatchObject({ nombre: "Finde largo", version: 2 });
    expect(screen.getByRole("button", { name: "Recargar" })).toBeInTheDocument();
  });
});

describe("/colecciones", () => {
  it("lista mis colecciones y crea una nueva (privada)", async () => {
    let creada = false;
    const llamadas = apiFalsa({
      "GET /auth/yo": CON_SESION,
      "GET /mis/colecciones": () => ({
        status: 200,
        cuerpo: { colecciones: creada ? [coleccion({ id: REC(9), nombre: "Postres", cantidadRecetas: 0 }), coleccion()] : [coleccion()], siguienteCursor: null },
      }),
      "POST /colecciones": () => {
        creada = true;
        return { status: 201, cuerpo: coleccion({ id: REC(9), nombre: "Postres", cantidadRecetas: 0 }) };
      },
    });
    renderizarApp("/colecciones");
    expect(await screen.findByRole("link", { name: /Para el finde/ })).toHaveAttribute("href", `/colecciones/${COL}`);
    expect(screen.getByText("2 recetas")).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Nombre de la colección nueva"), "  Postres ");
    await userEvent.click(screen.getByRole("button", { name: "Crear colección" }));
    expect(await screen.findByRole("link", { name: /Postres/ })).toBeInTheDocument();
    expect(llamadas.find((l) => l.clave === "POST /colecciones")?.cuerpo).toEqual({ nombre: "Postres" });
  });

  it("vacía: invita a crear la primera", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      "GET /mis/colecciones": { status: 200, cuerpo: { colecciones: [], siguienteCursor: null } },
    });
    renderizarApp("/colecciones");
    expect(await screen.findByText("Todavía no tenés colecciones.")).toBeInTheDocument();
  });

  it("muestra el error del tope de colecciones", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      "GET /mis/colecciones": { status: 200, cuerpo: { colecciones: [coleccion()], siguienteCursor: null } },
      "POST /colecciones": problema(422, "validacion", [{ campo: "colecciones", codigo: "demasiados_elementos" }]),
    });
    renderizarApp("/colecciones");
    await userEvent.type(await screen.findByLabelText("Nombre de la colección nueva"), "Una más");
    await userEvent.click(screen.getByRole("button", { name: "Crear colección" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Podés tener hasta 100 colecciones.");
  });
});

// --- "Agregar a colección" desde el detalle de una receta ---------------------

const RECETA_ID = REC(50);

function receta(cambios: Partial<Receta> = {}): Receta {
  return {
    id: RECETA_ID, usuarioId: OTRA.id, autor: { nick: OTRA.nick }, visibilidad: "publica", basadaEn: null, basadaEnResuelta: null,
    nombre: "Chipa guasu", porcionesBase: 4, porcionesElegidas: 4, ingredientes: [], pasos: [], observaciones: [],
    fotos: [], tags: [], referencias: [], referenciasResueltas: {}, avisos: [],
    creadaEn: "2026-11-16T10:00:00Z", actualizadaEn: "2026-11-16T10:00:00Z", version: 1, ...cambios,
  };
}

const USADA_EN_VACIA = { [`GET /recetas/${RECETA_ID}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } } };

describe("Agregar a colección", () => {
  it("muestra en cuáles ya está, agrega, quita y crea una nueva en el momento", async () => {
    const OTRA_COL = REC(70);
    const NUEVA = REC(71);
    const llamadas = apiFalsa({
      ...USADA_EN_VACIA,
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${RECETA_ID}`]: { status: 200, cuerpo: receta() },
      "GET /mis/colecciones": (req) => {
        const q = new URL(req.url).searchParams;
        expect(q.get("receta")).toBe(RECETA_ID);
        expect(q.get("limite")).toBe("100");
        return { status: 200, cuerpo: { siguienteCursor: null, colecciones: [
          coleccion({ contieneReceta: true }),
          coleccion({ id: OTRA_COL, nombre: "Postres", visibilidad: "publica", contieneReceta: false }),
        ] } };
      },
      [`DELETE /colecciones/${COL}/recetas/${RECETA_ID}`]: { status: 204 },
      [`POST /colecciones/${OTRA_COL}/recetas`]: { status: 201 },
      "POST /colecciones": { status: 201, cuerpo: coleccion({ id: NUEVA, nombre: "Para mamá", cantidadRecetas: 0 }) },
      [`POST /colecciones/${NUEVA}/recetas`]: { status: 201 },
    });
    renderizarApp(`/recetas/${RECETA_ID}`);
    const boton = await screen.findByRole("button", { name: "Agregar a colección" });
    await userEvent.click(boton);
    const dialogo = await screen.findByRole("dialog", { name: "Agregar «Chipa guasu» a una colección" });
    const finde = await within(dialogo).findByRole("checkbox", { name: /Para el finde/ });
    const postres = within(dialogo).getByRole("checkbox", { name: /Postres/ });
    expect(finde).toBeChecked();
    expect(postres).not.toBeChecked();

    await userEvent.click(postres);
    await waitFor(() => { expect(postres).toBeChecked(); });
    await userEvent.click(finde);
    await waitFor(() => { expect(finde).not.toBeChecked(); });
    expect(llamadas.find((l) => l.clave === `POST /colecciones/${OTRA_COL}/recetas`)?.cuerpo).toEqual({ recetaId: RECETA_ID });
    expect(llamadas.some((l) => l.clave === `DELETE /colecciones/${COL}/recetas/${RECETA_ID}`)).toBe(true);

    await userEvent.type(within(dialogo).getByLabelText("Nueva colección"), "Para mamá");
    await userEvent.click(within(dialogo).getByRole("button", { name: "Crear y agregar" }));
    expect(await within(dialogo).findByRole("checkbox", { name: /Para mamá/ })).toBeChecked();
    expect(llamadas.find((l) => l.clave === `POST /colecciones/${NUEVA}/recetas`)?.cuerpo).toEqual({ recetaId: RECETA_ID });

    await userEvent.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(boton).toHaveFocus();
  });

  it("si falla agregar, vuelve atrás la casilla y avisa en esa fila", async () => {
    apiFalsa({
      ...USADA_EN_VACIA,
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${RECETA_ID}`]: { status: 200, cuerpo: receta() },
      "GET /mis/colecciones": { status: 200, cuerpo: { siguienteCursor: null, colecciones: [coleccion({ contieneReceta: false })] } },
      [`POST /colecciones/${COL}/recetas`]: problema(422, "validacion", [{ campo: "recetas", codigo: "demasiados_elementos" }]),
    });
    renderizarApp(`/recetas/${RECETA_ID}`);
    await userEvent.click(await screen.findByRole("button", { name: "Agregar a colección" }));
    const casilla = await screen.findByRole("checkbox", { name: /Para el finde/ });
    await userEvent.click(casilla);
    expect(await screen.findByRole("alert")).toHaveTextContent("Una colección puede tener hasta 500 recetas.");
    expect(casilla).not.toBeChecked();
  });

  it("sin colecciones: lo dice y deja crear la primera", async () => {
    apiFalsa({
      ...USADA_EN_VACIA,
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${RECETA_ID}`]: { status: 200, cuerpo: receta() },
      "GET /mis/colecciones": { status: 200, cuerpo: { siguienteCursor: null, colecciones: [] } },
    });
    renderizarApp(`/recetas/${RECETA_ID}`);
    await userEvent.click(await screen.findByRole("button", { name: "Agregar a colección" }));
    expect(await screen.findByText("Todavía no tenés colecciones.")).toBeInTheDocument();
    expect(screen.getByLabelText("Nueva colección")).toBeInTheDocument();
  });

  it("sin sesión invita a ingresar en lugar del botón", async () => {
    apiFalsa({
      ...USADA_EN_VACIA,
      "GET /auth/yo": SIN_SESION,
      [`GET /recetas/${RECETA_ID}`]: { status: 200, cuerpo: receta() },
    });
    renderizarApp(`/recetas/${RECETA_ID}`);
    expect(await screen.findByRole("link", { name: "Ingresá para guardarla en una colección" }))
      .toHaveAttribute("href", `/ingresar?volver=${encodeURIComponent(`/recetas/${RECETA_ID}`)}`);
    expect(screen.queryByRole("button", { name: "Agregar a colección" })).not.toBeInTheDocument();
    // El autor enlaza a su perfil.
    expect(screen.getByRole("link", { name: "@ana" })).toHaveAttribute("href", "/@ana");
  });
});
