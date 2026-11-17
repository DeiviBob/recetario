import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { apiFalsa, problema, renderizarApp, SIN_SESION } from "../../test/app";

afterEach(() => {
  vi.restoreAllMocks();
});

const YO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "david_93" };
const PERFIL = { status: 200, cuerpo: { nick: "ana", esSistema: false, recetasPublicas: 1, coleccionesPublicas: 1 } };
const RECETAS = {
  status: 200,
  cuerpo: {
    siguienteCursor: null,
    recetas: [{ id: "0193f0a2-0000-7000-8000-000000000001", nombre: "Chipa", visibilidad: "publica", porcionesBase: 4, tags: [], portada: null, actualizadaEn: "2026-11-16T10:00:00Z" }],
  },
};
const COLECCIONES = {
  status: 200,
  cuerpo: {
    siguienteCursor: null,
    colecciones: [{
      id: "0193c0c0-0000-7000-8000-000000000001", usuarioId: "0193b2a4-0000-7000-8000-000000000002", autor: { nick: "ana" },
      nombre: "Para compartir", descripcion: "Las de siempre", visibilidad: "publica", cantidadRecetas: 3,
      creadaEn: "2026-11-16T10:00:00Z", actualizadaEn: "2026-11-16T10:00:00Z", version: 2,
    }],
  },
};

describe("/@nick", () => {
  it("muestra el nick, lo público con sus cantidades y pestañas en la URL", async () => {
    const llamadas = apiFalsa({
      "GET /auth/yo": SIN_SESION,
      "GET /usuarios/ana": PERFIL,
      "GET /usuarios/ana/recetas": RECETAS,
      "GET /usuarios/ana/colecciones": COLECCIONES,
    });
    const { router } = renderizarApp("/@Ana");
    expect(await screen.findByRole("heading", { name: "@ana" })).toBeInTheDocument();
    expect(screen.queryByText("Cuenta oficial")).not.toBeInTheDocument();
    const recetas = await screen.findByRole("list", { name: "Recetas públicas" });
    expect(within(recetas).getByRole("link", { name: /Chipa/ })).toHaveAttribute("href", "/recetas/0193f0a2-0000-7000-8000-000000000001");
    // En un perfil no hace falta la etiqueta: todo es público.
    expect(within(recetas).queryByTestId("visibilidad")).not.toBeInTheDocument();
    expect(llamadas.some((l) => l.clave === "GET /usuarios/ana/colecciones")).toBe(false);

    await userEvent.click(screen.getByRole("tab", { name: "Colecciones (1)" }));
    expect(router.state.location.search).toBe("?tab=colecciones");
    const cols = await screen.findByRole("list", { name: "Colecciones públicas" });
    expect(within(cols).getByRole("link", { name: "Para compartir" })).toHaveAttribute("href", "/colecciones/0193c0c0-0000-7000-8000-000000000001");
    expect(within(cols).getByText("3 recetas")).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Recetas (1)" })).toHaveAttribute("aria-selected", "false");
  });

  it("cuenta de sistema: muestra \"Cuenta oficial\" junto al nick", async () => {
    apiFalsa({
      "GET /auth/yo": SIN_SESION,
      "GET /usuarios/recetario": { status: 200, cuerpo: { nick: "recetario", esSistema: true, recetasPublicas: 1, coleccionesPublicas: 0 } },
      "GET /usuarios/recetario/recetas": RECETAS,
    });
    renderizarApp("/@recetario");
    const titulo = await screen.findByRole("heading", { name: "@recetario" });
    expect(within(titulo.parentElement as HTMLElement).getByText("Cuenta oficial")).toBeInTheDocument();
  });

  it("vacío: lo dice en cada pestaña", async () => {
    apiFalsa({
      "GET /auth/yo": SIN_SESION,
      "GET /usuarios/ana": { status: 200, cuerpo: { nick: "ana", esSistema: false, recetasPublicas: 0, coleccionesPublicas: 0 } },
      "GET /usuarios/ana/recetas": { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
      "GET /usuarios/ana/colecciones": { status: 200, cuerpo: { colecciones: [], siguienteCursor: null } },
    });
    renderizarApp("/@ana?tab=colecciones");
    expect(await screen.findByText("@ana todavía no tiene colecciones públicas.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("tab", { name: "Recetas (0)" }));
    expect(await screen.findByText("@ana todavía no publicó recetas.")).toBeInTheDocument();
  });

  it("mi propio perfil avisa que es lo que ven otras personas", async () => {
    apiFalsa({
      "GET /auth/yo": { status: 200, cuerpo: YO },
      "GET /usuarios/david_93": { status: 200, cuerpo: { nick: YO.nick, esSistema: false, recetasPublicas: 0, coleccionesPublicas: 0 } },
      "GET /usuarios/david_93/recetas": { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
    });
    renderizarApp("/@david_93");
    expect(await screen.findByText(/Así ven tu perfil otras personas/)).toBeInTheDocument();
    // El nick del menú enlaza al perfil.
    expect(screen.getByTestId("nick-actual")).toHaveAttribute("href", "/@david_93");
  });

  it("un perfil inexistente (404)", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION, "GET /usuarios/nadie": problema(404, "no_encontrado") });
    renderizarApp("/@nadie");
    expect(await screen.findByRole("heading", { name: "Este perfil no existe" })).toBeInTheDocument();
  });

  it("error del servidor: ofrece reintentar (después de los reintentos automáticos de un 5xx)", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION, "GET /usuarios/ana": problema(503, "servicio_no_disponible") });
    renderizarApp("/@ana");
    expect(await screen.findByRole("button", { name: "Reintentar" }, { timeout: 6000 })).toBeInTheDocument();
  }, 10_000);

  it("una ruta sin '@' no es un perfil", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION });
    renderizarApp("/ana");
    expect(await screen.findByRole("heading", { name: "No encontramos esta página" })).toBeInTheDocument();
  });
});
