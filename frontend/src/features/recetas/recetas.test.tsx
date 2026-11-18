import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Receta } from "../../api/cliente";
import { apiFalsa, problema, problemaConDetalle, renderizarApp, SIN_SESION } from "../../test/app";

afterEach(() => {
  vi.restoreAllMocks();
});

const YO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "david_93" };
const OTRO = { id: "0193b2a4-0000-7000-8000-000000000002", nick: "otra" };
const ID = "0193f0a2-7c1e-7b3a-9d2f-1a2b3c4d5e6f";

function ejemplo(cambios: Partial<Receta> = {}): Receta {
  const ing = (id: string, orden: number, nombre: string, cantidad: number | null, unidad: string | null, nota: string | null) => ({
    id, orden, nombre, cantidad, cantidadMax: null, unidad, nota, seccion: null, cantidadEscalada: cantidad,
    cantidadMaxEscalada: null,
    cantidadMostrada: cantidad === null ? null : `${String(cantidad)} ${unidad ?? ""}`.trim(),
  });
  return {
    id: ID,
    usuarioId: YO.id,
    autor: { nick: YO.nick },
    visibilidad: "privada",
    basadaEn: null, basadaEnResuelta: null,
    nombre: "Salsa crema",
    porcionesBase: 4,
    porcionesElegidas: 4,
    ingredientes: [
      ing("0193f0a2-0000-7000-8000-0000000000a1", 0, "Bechamel", 500, "ml", "Ver [[a1b2c3|bechamel]]"),
      ing("0193f0a2-0000-7000-8000-0000000000a2", 1, "Crema de leche", 200, "ml", null),
      ing("0193f0a2-0000-7000-8000-0000000000a3", 2, "Sal y pimienta", null, null, "a gusto"),
    ],
    pasos: [
      { id: "0193f0a2-0000-7000-8000-0000000000b1", orden: 0, texto: "Calentar la [[a1b2c3|bechamel]] a fuego bajo.", seccion: null },
      { id: "0193f0a2-0000-7000-8000-0000000000b2", orden: 1, texto: "Agregar la crema y mezclar 2 minutos.", seccion: null },
    ],
    observaciones: [{ id: "0193f0a2-0000-7000-8000-0000000000c1", texto: "Va muy bien con pastas rellenas." }],
    fotos: [],
    tags: ["salsa", "crema", "pastas"],
    referencias: [],
    referenciasResueltas: {},
    avisos: [],
    creadaEn: "2026-11-16T10:00:00Z",
    actualizadaEn: "2026-11-16T10:00:00Z",
    version: 1,
    ...cambios,
  };
}

const CON_SESION = { status: 200, cuerpo: YO };
const VACIA = { status: 200, cuerpo: { recetas: [], siguienteCursor: null } };

/** apiFalsa + "Usada en" vacío para la receta de ejemplo (el detalle siempre lo pide). */
function apiRecetas(respuestas: Parameters<typeof apiFalsa>[0]) {
  return apiFalsa({ [`GET /recetas/${ID}/usada-en`]: VACIA, ...respuestas });
}

function resumen(n: number) {
  return {
    id: `0193f0a2-0000-7000-8000-${String(n).padStart(12, "0")}`,
    nombre: `Receta ${String(n)}`,
    visibilidad: n % 2 === 0 ? "publica" : "privada",
    porcionesBase: 2,
    tags: ["salsa"],
    actualizadaEn: "2026-11-16T10:00:00Z",
  };
}

describe("mis recetas", () => {
  it("muestra el estado vacío con un enlace para crear", async () => {
    apiRecetas({ "GET /auth/yo": CON_SESION, "GET /mis/recetas": VACIA });
    renderizarApp("/");
    expect(await screen.findByText("Todavía no tenés recetas.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Crear tu primera receta" })).toHaveAttribute("href", "/recetas/nueva");
  });

  it("lista y pagina con el cursor", async () => {
    const llamadas = apiRecetas({
      "GET /auth/yo": CON_SESION,
      "GET /mis/recetas": (req) => {
        const cursor = new URL(req.url).searchParams.get("cursor");
        return cursor === null
          ? { status: 200, cuerpo: { recetas: [resumen(1), resumen(2)], siguienteCursor: "c2" } }
          : { status: 200, cuerpo: { recetas: [resumen(3)], siguienteCursor: null } };
      },
    });
    renderizarApp("/");
    expect(await screen.findByText("Receta 1")).toBeInTheDocument();
    expect(screen.getAllByTestId("visibilidad").map((e) => e.textContent)).toEqual(["Privada", "Pública"]);
    await userEvent.click(screen.getByRole("button", { name: "Cargar más" }));
    expect(await screen.findByText("Receta 3")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Cargar más" })).not.toBeInTheDocument();
    expect(llamadas.filter((l) => l.clave === "GET /mis/recetas")).toHaveLength(2);
  });

  it("muestra un error con reintentar", async () => {
    apiRecetas({ "GET /auth/yo": CON_SESION, "GET /mis/recetas": problema(503, "servicio_no_disponible") });
    renderizarApp("/");
    const alerta = await screen.findByRole("alert");
    expect(alerta).toHaveTextContent("No pudimos conectar");
    expect(within(alerta).getByRole("button", { name: "Reintentar" })).toBeInTheDocument();
  });
});

describe("detalle", () => {
  it("escala con − / + sin pedir nada al servidor", async () => {
    const llamadas = apiRecetas({ "GET /auth/yo": CON_SESION, [`GET /recetas/${ID}`]: { status: 200, cuerpo: ejemplo() } });
    renderizarApp(`/recetas/${ID}`);
    expect(await screen.findByRole("heading", { name: "Salsa crema" })).toBeInTheDocument();
    const textos = () => screen.getAllByTestId("ingrediente").map((li) => li.textContent);
    expect(textos()).toEqual([
      "500 ml Bechamel — Ver [[a1b2c3|bechamel]]",
      "200 ml Crema de leche",
      "Sal y pimienta — a gusto",
    ]);
    const menos = screen.getByRole("button", { name: "Menos porciones" });
    await userEvent.click(menos);
    await userEvent.click(menos);
    expect(screen.getByTestId("porciones")).toHaveTextContent("2");
    expect(textos()).toEqual([
      "250 ml Bechamel — Ver [[a1b2c3|bechamel]]",
      "100 ml Crema de leche",
      "Sal y pimienta — a gusto",
    ]);
    await userEvent.click(screen.getByRole("button", { name: "Volver a 4" }));
    expect(screen.getByTestId("porciones")).toHaveTextContent("4");
    expect(screen.getByText("#salsa")).toBeInTheDocument();
    expect(screen.getByText((_, el) => el?.tagName === "P" && el.textContent === "por @david_93")).toBeInTheDocument();
    expect(llamadas.filter((l) => l.clave === `GET /recetas/${ID}`)).toHaveLength(1);
  });

  it("no baja de 1 porción", async () => {
    apiRecetas({ "GET /auth/yo": CON_SESION, [`GET /recetas/${ID}`]: { status: 200, cuerpo: ejemplo({ porcionesBase: 1 }) } });
    renderizarApp(`/recetas/${ID}`);
    expect(await screen.findByRole("button", { name: "Menos porciones" })).toBeDisabled();
  });

  it("404 → no disponible, sin datos", async () => {
    apiRecetas({ "GET /auth/yo": CON_SESION, [`GET /recetas/${ID}`]: problema(404, "no_encontrado") });
    renderizarApp(`/recetas/${ID}`);
    expect(await screen.findByText("Esta receta no existe o no está disponible.")).toBeInTheDocument();
  });

  it("sin sesión se puede ver una pública, sin acciones", async () => {
    apiRecetas({ "GET /auth/yo": SIN_SESION, [`GET /recetas/${ID}`]: { status: 200, cuerpo: ejemplo({ visibilidad: "publica" }) } });
    renderizarApp(`/recetas/${ID}`);
    expect(await screen.findByRole("heading", { name: "Salsa crema" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Editar" })).not.toBeInTheDocument();
  });

  it("otra persona no ve las acciones del dueño", async () => {
    apiRecetas({
      "GET /auth/yo": { status: 200, cuerpo: OTRO },
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: ejemplo({ visibilidad: "publica" }) },
    });
    renderizarApp(`/recetas/${ID}`);
    expect(await screen.findByRole("heading", { name: "Salsa crema" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Hacer privada" })).not.toBeInTheDocument();
  });

  it("cambia la visibilidad mandando la versión", async () => {
    const llamadas = apiRecetas({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: ejemplo({ version: 3 }) },
      [`PUT /recetas/${ID}/visibilidad`]: { status: 200, cuerpo: ejemplo({ version: 4, visibilidad: "publica" }) },
    });
    renderizarApp(`/recetas/${ID}`);
    await userEvent.click(await screen.findByRole("button", { name: "Hacer pública" }));
    expect(await screen.findByRole("button", { name: "Hacer privada" })).toBeInTheDocument();
    expect(screen.getByTestId("visibilidad")).toHaveTextContent("Pública");
    expect(llamadas.find((l) => l.clave === `PUT /recetas/${ID}/visibilidad`)?.cuerpo).toEqual({ visibilidad: "publica", version: 3 });
  });

  it("borra después de confirmar y vuelve a mis recetas", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(true);
    apiRecetas({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: ejemplo() },
      [`DELETE /recetas/${ID}`]: { status: 204 },
      "GET /mis/recetas": VACIA,
    });
    const { router } = renderizarApp(`/recetas/${ID}`);
    await userEvent.click(await screen.findByRole("button", { name: "Borrar" }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/");
    });
  });
});

describe("editor: nueva receta", () => {
  it("parsea ½, agrega el tag pendiente al guardar y abre la receta", async () => {
    const llamadas = apiRecetas({
      "GET /auth/yo": CON_SESION,
      "GET /mis/tags": { status: 200, cuerpo: { tags: [] } },
      "POST /recetas": { status: 201, cuerpo: ejemplo() },
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: ejemplo() },
    });
    const { router } = renderizarApp("/recetas/nueva");
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Nombre"), "Salsa crema");
    await u.clear(screen.getByLabelText("Porciones"));
    await u.type(screen.getByLabelText("Porciones"), "4");
    await u.type(screen.getByLabelText("Nombre del ingrediente 1"), "Harina");
    await u.type(screen.getByLabelText("Cantidad del ingrediente 1"), "½");
    await u.selectOptions(screen.getByLabelText("Unidad del ingrediente 1"), "taza");
    await u.click(screen.getByRole("button", { name: "Agregar ingrediente" }));
    await u.type(screen.getByLabelText("Nombre del ingrediente 2"), "Hojas");
    await u.type(screen.getByLabelText("Cantidad del ingrediente 2"), "1,5");
    await u.selectOptions(screen.getByLabelText("Unidad del ingrediente 2"), "otra…");
    await u.type(screen.getByLabelText("Otra unidad del ingrediente 2"), "manojo");
    await u.type(screen.getByLabelText("Paso 1"), "Mezclar.");
    await u.type(screen.getByLabelText("Tags"), "Cocina Paraguaya");
    // Sin Enter ni blur: el tag pendiente se agrega igual al guardar.
    await u.click(screen.getByRole("button", { name: "Guardar" }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/recetas/${ID}`);
    });
    expect(llamadas.find((l) => l.clave === "POST /recetas")?.cuerpo).toEqual({
      nombre: "Salsa crema",
      porcionesBase: 4,
      ingredientes: [
        { nombre: "Harina", cantidad: 0.5, cantidadMax: null, unidad: "taza", nota: null, seccion: null },
        { nombre: "Hojas", cantidad: 1.5, cantidadMax: null, unidad: "manojo", nota: null, seccion: null },
      ],
      pasos: [{ texto: "Mezclar.", seccion: null }],
      observaciones: [],
      fotos: [],
      tags: ["cocina-paraguaya"],
    });
    // Después de guardar no aparece el aviso de cambios sin guardar.
    expect(screen.queryByText("Tenés cambios sin guardar. ¿Salir igual?")).not.toBeInTheDocument();
  });

  it("valida antes de enviar", async () => {
    const llamadas = apiRecetas({ "GET /auth/yo": CON_SESION });
    renderizarApp("/recetas/nueva");
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Cantidad del ingrediente 1"), "a gusto");
    await u.click(screen.getByRole("button", { name: "Guardar" }));
    // Falta el nombre de la receta y el del ingrediente (la fila tiene cantidad).
    expect(screen.getAllByText("Escribí un nombre.")).toHaveLength(2);
    expect(screen.getByLabelText("Nombre")).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByLabelText("Cantidad del ingrediente 1")).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByText(/Escribí un número mayor que 0/)).toBeInTheDocument();
    expect(llamadas.some((l) => l.clave === "POST /recetas")).toBe(false);
  });

  it("muestra los errores 422 del servidor en su campo", async () => {
    apiRecetas({
      "GET /auth/yo": CON_SESION,
      "POST /recetas": problema(422, "validacion", [{ campo: "ingredientes[0].nombre", codigo: "muy_largo" }]),
    });
    renderizarApp("/recetas/nueva");
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Nombre"), "Algo");
    await u.type(screen.getByLabelText("Nombre del ingrediente 1"), "Harina");
    await u.click(screen.getByRole("button", { name: "Guardar" }));
    expect(await screen.findByText("Es demasiado largo.")).toBeInTheDocument();
    expect(screen.getByLabelText("Nombre del ingrediente 1")).toHaveAttribute("aria-invalid", "true");
  });

  it("avisa cuando se llegó al tope de recetas", async () => {
    apiRecetas({
      "GET /auth/yo": CON_SESION,
      "POST /recetas": problema(422, "validacion", [{ campo: "recetas", codigo: "demasiadas_recetas" }]),
    });
    renderizarApp("/recetas/nueva");
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Nombre"), "La 5001");
    await u.click(screen.getByRole("button", { name: "Guardar" }));
    expect(await screen.findByText(/Llegaste al máximo de 5\.000 recetas/)).toBeInTheDocument();
  });
});

describe("editor: tags", () => {
  it("agrega con Enter y al salir del campo, y sugiere los que ya usé", async () => {
    apiRecetas({
      "GET /auth/yo": CON_SESION,
      "GET /mis/tags": (req) => {
        const prefijo = new URL(req.url).searchParams.get("prefijo") ?? "";
        return { status: 200, cuerpo: { tags: ["salsa", "sopa"].filter((t) => t.startsWith(prefijo)) } };
      },
    });
    renderizarApp("/recetas/nueva");
    const u = userEvent.setup();
    const campo = await screen.findByLabelText("Tags");
    await u.type(campo, "#Salsa{Enter}");
    const chips = () => within(screen.getByRole("list", { name: "Tags de la receta" })).getAllByRole("listitem").map((li) => li.textContent);
    expect(chips()).toEqual(["#salsa✕"]);

    await u.type(campo, "Cocina Paraguaya");
    // Mientras escribo se ve cómo va a quedar (sin ser todavía un tag).
    expect(screen.getByTestId("tag-previo")).toHaveTextContent("#cocina-paraguaya");
    await u.tab(); // blur
    expect(screen.queryByTestId("tag-previo")).not.toBeInTheDocument();
    expect(chips()).toEqual(["#salsa✕", "#cocina-paraguaya✕"]);

    await u.click(campo);
    await u.type(campo, "so");
    await u.click(await screen.findByRole("button", { name: "#sopa" }));
    expect(chips()).toEqual(["#salsa✕", "#cocina-paraguaya✕", "#sopa✕"]);
    // La sugerencia no deja agregado el texto a medio escribir ("so").
    expect(chips()).not.toContain("#so✕");

    await u.click(screen.getByRole("button", { name: "Quitar #salsa" }));
    expect(chips()).toEqual(["#cocina-paraguaya✕", "#sopa✕"]);
  });

  it("las sugerencias flotan, se cierran con Escape y vuelven al escribir", async () => {
    apiRecetas({
      "GET /auth/yo": CON_SESION,
      "GET /mis/tags": { status: 200, cuerpo: { tags: ["salsa", "sopa"] } },
    });
    renderizarApp("/recetas/nueva");
    const u = userEvent.setup();
    const campo = await screen.findByLabelText("Tags");
    await u.type(campo, "s");
    const lista = await screen.findByTestId("lista-tags");
    // Flotante: no ocupa lugar en la página (abrirla o cerrarla no mueve "Guardar").
    expect(lista.className).toMatch(/\babsolute\b/);
    expect(lista).toHaveAttribute("data-lado", "abajo");

    await u.keyboard("{Escape}");
    expect(screen.queryByTestId("lista-tags")).not.toBeInTheDocument();
    // Escape no agrega ni borra lo escrito; el campo sigue enfocado.
    expect(campo).toHaveValue("s");
    expect(campo).toHaveFocus();

    await u.type(campo, "o");
    expect(await screen.findByTestId("lista-tags")).toBeInTheDocument();
    await u.tab(); // clic afuera / salir del campo también las cierra
    expect(screen.queryByTestId("lista-tags")).not.toBeInTheDocument();
  });
});

describe("editor: edición", () => {
  function editar(respuestasPut: Parameters<typeof apiFalsa>[0][string], recetaServidor: () => Receta = () => ejemplo()) {
    return apiRecetas({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ID}`]: () => ({ status: 200, cuerpo: recetaServidor() }),
      [`PUT /recetas/${ID}`]: respuestasPut,
      "GET /mis/recetas": VACIA,
      "GET /mis/tags": { status: 200, cuerpo: { tags: [] } },
    });
  }

  it("carga la receta, conserva los ids y manda la versión", async () => {
    const llamadas = editar({ status: 200, cuerpo: ejemplo({ version: 2, nombre: "Salsa crema suave" }) });
    const { router } = renderizarApp(`/recetas/${ID}/editar`);
    const u = userEvent.setup();
    const nombre = await screen.findByLabelText("Nombre");
    expect(nombre).toHaveValue("Salsa crema");
    expect(screen.getByLabelText("Cantidad del ingrediente 1")).toHaveValue("500");
    await u.clear(nombre);
    await u.type(nombre, "Salsa crema suave");
    await u.click(screen.getByRole("button", { name: "Guardar" }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/recetas/${ID}`);
    });
    const cuerpo = llamadas.find((l) => l.clave === `PUT /recetas/${ID}`)?.cuerpo as Record<string, unknown>;
    expect(cuerpo.version).toBe(1);
    expect(cuerpo.nombre).toBe("Salsa crema suave");
    expect((cuerpo.ingredientes as { id?: string }[])[0]?.id).toBe("0193f0a2-0000-7000-8000-0000000000a1");
  });

  it("409: guardar igual reenvía con versionActual", async () => {
    let puts = 0;
    const llamadas = editar(() => {
      puts += 1;
      return puts === 1
        ? problemaConDetalle(409, "conflicto_version", { versionActual: 5 })
        : { status: 200, cuerpo: ejemplo({ version: 6, nombre: "Mía" }) };
    });
    const { router } = renderizarApp(`/recetas/${ID}/editar`);
    const u = userEvent.setup();
    const nombre = await screen.findByLabelText("Nombre");
    await u.clear(nombre);
    await u.type(nombre, "Mía");
    await u.click(screen.getByRole("button", { name: "Guardar" }));
    const aviso = await screen.findByRole("alertdialog");
    expect(aviso).toHaveTextContent("Otro dispositivo guardó cambios en esta receta");
    expect(aviso).toHaveTextContent("perdés los cambios que hiciste acá");
    await u.click(within(aviso).getByRole("button", { name: "Guardar igual" }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/recetas/${ID}`);
    });
    const versiones = llamadas.filter((l) => l.clave === `PUT /recetas/${ID}`).map((l) => (l.cuerpo as { version: number }).version);
    expect(versiones).toEqual([1, 5]);
  });

  it("409: recargar trae la versión del servidor y descarta mis cambios", async () => {
    let enServidor = ejemplo();
    const llamadas = editar(problemaConDetalle(409, "conflicto_version", { versionActual: 2 }), () => enServidor);
    renderizarApp(`/recetas/${ID}/editar`);
    const u = userEvent.setup();
    const nombre = await screen.findByLabelText("Nombre");
    await u.clear(nombre);
    await u.type(nombre, "Mis cambios");
    enServidor = ejemplo({ version: 2, nombre: "Lo del otro dispositivo" });
    await u.click(screen.getByRole("button", { name: "Guardar" }));
    await u.click(await screen.findByRole("button", { name: "Recargar (perder mis cambios)" }));
    await waitFor(() => {
      expect(screen.getByLabelText("Nombre")).toHaveValue("Lo del otro dispositivo");
    });
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(llamadas.filter((l) => l.clave === `PUT /recetas/${ID}`)).toHaveLength(1);
  });
});

describe("editor: cambios sin guardar", () => {
  function editar() {
    apiRecetas({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: ejemplo() },
      "GET /mis/tags": { status: 200, cuerpo: { tags: [] } },
    });
    return renderizarApp(`/recetas/${ID}/editar`);
  }

  function beforeunloadCancelado(): boolean {
    const e = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(e);
    return e.defaultPrevented;
  }

  it("sin cambios sale directo y no frena el cierre de la pestaña", async () => {
    const { router } = editar();
    await screen.findByLabelText("Nombre");
    expect(beforeunloadCancelado()).toBe(false);
    await userEvent.click(screen.getByRole("link", { name: "Cancelar" }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/recetas/${ID}`);
    });
  });

  it("con cambios avisa al navegar y al cerrar la pestaña", async () => {
    const { router } = editar();
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Nombre"), " (editada)");
    expect(beforeunloadCancelado()).toBe(true);

    await u.click(screen.getByRole("link", { name: "Cancelar" }));
    const dialogo = await screen.findByRole("alertdialog");
    expect(dialogo).toHaveTextContent("Tenés cambios sin guardar. ¿Salir igual?");
    await u.click(within(dialogo).getByRole("button", { name: "Seguir editando" }));
    expect(router.state.location.pathname).toBe(`/recetas/${ID}/editar`);
    expect(screen.getByLabelText("Nombre")).toHaveValue("Salsa crema (editada)");

    await u.click(screen.getByRole("link", { name: "Cancelar" }));
    await u.click(within(await screen.findByRole("alertdialog")).getByRole("button", { name: "Salir sin guardar" }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/recetas/${ID}`);
    });
  });

  it("volver a dejarlo como estaba ya no avisa", async () => {
    editar();
    const u = userEvent.setup();
    const nombre = await screen.findByLabelText("Nombre");
    await u.type(nombre, "x");
    expect(beforeunloadCancelado()).toBe(true);
    await u.type(nombre, "{Backspace}");
    expect(beforeunloadCancelado()).toBe(false);
  });
});
