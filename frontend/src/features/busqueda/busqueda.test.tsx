import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { ResultadoReceta } from "../../api/cliente";
import { apiFalsa, problema, problemaConDetalle, renderizarApp, SIN_SESION, type RespuestaFalsa } from "../../test/app";

afterEach(() => {
  vi.restoreAllMocks();
});

const YO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "david_93" };
const CON_SESION = { status: 200, cuerpo: YO };

function resultado(n: number, cambios: Partial<ResultadoReceta> = {}): ResultadoReceta {
  return {
    id: `0193f0a2-0000-7000-8000-${String(n).padStart(12, "0")}`,
    nombre: `Receta ${String(n)}`,
    autor: { nick: "otra" },
    porcionesBase: 4,
    tags: ["salsa"],
    portada: null,
    ...cambios,
  };
}

function pagina(recetas: ResultadoReceta[], extra: { pagina?: number; haySiguiente?: boolean; correccion?: string | null } = {}) {
  return { status: 200, cuerpo: { recetas, pagina: extra.pagina ?? 1, haySiguiente: extra.haySiguiente ?? false, correccion: extra.correccion ?? null } };
}

describe("/explorar", () => {
  it("espera 250 ms sin cambios antes de buscar y guarda la consulta en la URL", async () => {
    const consultas: string[] = [];
    apiFalsa({
      "GET /auth/yo": SIN_SESION,
      "GET /buscar/recetas": (req) => {
        consultas.push(new URL(req.url).searchParams.get("q") ?? "");
        return pagina([resultado(1, { nombre: "Salsa de tomate", tags: ["tomate", "salsa"] })]);
      },
    });
    const { router } = renderizarApp("/explorar");
    await userEvent.type(await screen.findByLabelText("Buscar recetas públicas"), "tomate");
    expect(await screen.findByRole("link", { name: "Salsa de tomate" })).toHaveAttribute("href", `/recetas/${resultado(1).id}`);
    // Una sola búsqueda, con el texto completo (no una por letra).
    expect(consultas).toEqual(["tomate"]);
    expect(router.state.location.search).toBe("?q=tomate");
    // Los tags son enlaces a /tags/:tag, fuera del enlace de la receta.
    const tag = screen.getByRole("link", { name: "#tomate" });
    expect(tag).toHaveAttribute("href", "/tags/tomate");
    expect(tag.closest("a")).toBe(tag);
    expect(screen.getByText("de @otra · 4 porciones")).toBeInTheDocument();
  });

  it("lee la consulta de la URL, pagina y muestra la corrección de tipeo", async () => {
    apiFalsa({
      "GET /auth/yo": SIN_SESION,
      "GET /buscar/recetas": (req) => {
        const p = Number(new URL(req.url).searchParams.get("pagina"));
        return p === 2
          ? pagina([resultado(21)], { pagina: 2, correccion: "tomate" })
          : pagina(Array.from({ length: 20 }, (_, i) => resultado(i + 1)), { haySiguiente: true, correccion: "tomate" });
      },
    });
    const { router } = renderizarApp("/explorar?q=tomte");
    expect(await screen.findByText(/Mostrando resultados para/)).toHaveTextContent("No encontramos «tomte». Mostrando resultados para «tomate».");
    expect(within(screen.getByRole("list", { name: "Recetas encontradas" })).getAllByRole("article")).toHaveLength(20);
    await userEvent.click(screen.getByRole("button", { name: "Siguiente" }));
    expect(await screen.findByRole("link", { name: "Receta 21" })).toBeInTheDocument();
    expect(router.state.location.search).toBe("?q=tomte&pagina=2");
    expect(screen.getByRole("button", { name: "Siguiente" })).toBeDisabled();
  });

  it("estados: consulta corta, sin resultados y demasiadas búsquedas", async () => {
    let respuesta: RespuestaFalsa = pagina([]);
    apiFalsa({ "GET /auth/yo": SIN_SESION, "GET /buscar/recetas": () => respuesta });
    renderizarApp("/explorar");
    expect(await screen.findByText(/Escribí lo que buscás/)).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Buscar recetas públicas"), "xq");
    expect(await screen.findByText("No encontramos recetas públicas para «xq».")).toBeInTheDocument();
    respuesta = problema(429, "demasiados_intentos");
    await userEvent.type(screen.getByLabelText("Buscar recetas públicas"), "z");
    expect(await screen.findByRole("alert")).toHaveTextContent("Hiciste muchas búsquedas seguidas");
  });

  it("pestaña Usuarios: busca por nick y cada uno enlaza a su perfil", async () => {
    const llamadas = apiFalsa({
      "GET /auth/yo": SIN_SESION,
      "GET /buscar/recetas": pagina([]),
      "GET /buscar/usuarios": { status: 200, cuerpo: { usuarios: [{ nick: "maria_gonzalez" }, { nick: "mariano_83" }] } },
    });
    const { router } = renderizarApp("/explorar?q=mari");
    await userEvent.click(await screen.findByRole("tab", { name: "Usuarios" }));
    expect(screen.getByRole("tab", { name: "Usuarios" })).toHaveAttribute("aria-selected", "true");
    const lista = await screen.findByRole("list", { name: "Usuarios encontrados" });
    // Cada usuario enlaza a su perfil público (Fase 6).
    expect(within(lista).getByRole("link", { name: "@maria_gonzalez" })).toHaveAttribute("href", "/@maria_gonzalez");
    expect(router.state.location.search).toBe("?q=mari&tab=usuarios");
    expect(llamadas.some((l) => l.clave === "GET /buscar/usuarios")).toBe(true);
  });
});

describe("/tags/:tag", () => {
  it("con sesión: «Tuyas» (mis recetas con ese tag) y «Públicas» de otras personas", async () => {
    const tags: string[] = [];
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      "GET /mis/recetas": (req) => {
        tags.push(new URL(req.url).searchParams.get("tag") ?? "");
        return { status: 200, cuerpo: { siguienteCursor: null, recetas: [
          { id: resultado(9).id, nombre: "Mi tarta", visibilidad: "publica", porcionesBase: 2, tags: ["limón"], portada: null, actualizadaEn: "2026-11-16T10:00:00Z" },
        ] } };
      },
      "GET /buscar/recetas": (req) => {
        expect(new URL(req.url).searchParams.get("q")).toBe("#limón");
        return pagina([resultado(9, { nombre: "Mi tarta", autor: { nick: YO.nick } }), resultado(2, { nombre: "Mousse ajena" })]);
      },
    });
    renderizarApp("/tags/Lim%C3%B3n");
    expect(await screen.findByRole("heading", { name: "#limón" })).toBeInTheDocument();
    const tuyas = await screen.findByRole("region", { name: "Tuyas" });
    expect(await within(tuyas).findByRole("link", { name: "Mi tarta" })).toBeInTheDocument();
    const publicas = screen.getByRole("region", { name: "Públicas" });
    expect(await within(publicas).findByRole("link", { name: "Mousse ajena" })).toBeInTheDocument();
    // La pública propia no se repite en «Públicas».
    expect(within(publicas).queryByRole("link", { name: "Mi tarta" })).not.toBeInTheDocument();
    expect(tags).toEqual(["limón"]);
  });

  it("sin sesión: solo las públicas", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION, "GET /buscar/recetas": pagina([resultado(3)]) });
    renderizarApp("/tags/salsa");
    expect(await screen.findByRole("link", { name: "Receta 3" })).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Tuyas" })).not.toBeInTheDocument();
  });
});

describe("mis recetas: buscador y filtro por tag", () => {
  const resumen = (n: number, nombre: string) => ({
    id: resultado(n).id, nombre, visibilidad: "privada", porcionesBase: 2, tags: ["salsa"], portada: null,
    actualizadaEn: "2026-11-16T10:00:00Z",
  });

  it("busca en mis recetas con debounce y muestra el vacío propio de una búsqueda", async () => {
    const qs: (string | null)[] = [];
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      "GET /mis/recetas": (req) => {
        const q = new URL(req.url).searchParams.get("q");
        qs.push(q);
        if (q === "zzz") return { status: 200, cuerpo: { recetas: [], siguienteCursor: null } };
        return { status: 200, cuerpo: { recetas: [resumen(1, q ? "Salsa de tomate" : "Guiso")], siguienteCursor: null } };
      },
    });
    const { router } = renderizarApp("/");
    expect(await screen.findByRole("heading", { name: "Guiso" })).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Buscar en mis recetas"), "salsa");
    expect(await screen.findByRole("heading", { name: "Salsa de tomate" })).toBeInTheDocument();
    expect(qs).toEqual([null, "salsa"]);
    expect(router.state.location.search).toBe("?q=salsa");
    // El tag de la tarjeta es un enlace aparte (no dentro del de la receta).
    const tag = screen.getByRole("link", { name: "#salsa" });
    expect(tag).toHaveAttribute("href", "/tags/salsa");
    expect(tag.parentElement?.closest("a")).toBeNull();

    await userEvent.clear(screen.getByLabelText("Buscar en mis recetas"));
    await userEvent.type(screen.getByLabelText("Buscar en mis recetas"), "zzz");
    expect(await screen.findByText("No hay recetas tuyas que coincidan.")).toBeInTheDocument();
    expect(screen.queryByText("Todavía no tenés recetas.")).not.toBeInTheDocument();
  });

  it("?tag= filtra y se puede quitar", async () => {
    const tags: (string | null)[] = [];
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      "GET /mis/recetas": (req) => {
        tags.push(new URL(req.url).searchParams.get("tag"));
        return { status: 200, cuerpo: { recetas: [resumen(1, "Con salsa")], siguienteCursor: null } };
      },
    });
    const { router } = renderizarApp("/?tag=salsa");
    expect(await screen.findByText("Filtrando por")).toBeInTheDocument();
    expect(screen.getByLabelText("Buscar en mis recetas")).toBeDisabled();
    await userEvent.click(screen.getByRole("button", { name: "Quitar filtro" }));
    await waitFor(() => { expect(router.state.location.search).toBe(""); });
    await waitFor(() => { expect(tags).toEqual(["salsa", null]); });
  });

  it("422 de la búsqueda se muestra con su mensaje", async () => {
    apiFalsa({ "GET /auth/yo": CON_SESION, "GET /mis/recetas": problema(503, "tiempo_agotado") });
    renderizarApp("/?q=salsa");
    expect(await screen.findByRole("alert")).toHaveTextContent("La búsqueda tardó demasiado");
  });
});

describe("receta en uso: tope de 1000", () => {
  it("con masDe, el diálogo dice «más de»", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(true);
    const ID = resultado(50).id;
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: {
        id: ID, usuarioId: YO.id, autor: { nick: YO.nick }, visibilidad: "publica", basadaEn: null, basadaEnResuelta: null, nombre: "Caldo base",
        porcionesBase: 4, porcionesElegidas: 4, ingredientes: [], pasos: [], observaciones: [], fotos: [], tags: [],
        referencias: [], referenciasResueltas: {}, avisos: [], creadaEn: "2026-11-16T10:00:00Z",
        actualizadaEn: "2026-11-16T10:00:00Z", version: 1,
      } },
      [`GET /recetas/${ID}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
      [`DELETE /recetas/${ID}`]: problemaConDetalle(409, "receta_en_uso", {
        usadaEn: [{ id: resultado(1).id, nombre: "Sopa" }], visibles: 1000, ocultas: 1000, masDe: true,
      }),
    });
    renderizarApp(`/recetas/${ID}`);
    await userEvent.click(await screen.findByRole("button", { name: "Borrar" }));
    const dialogo = await screen.findByRole("alertdialog");
    expect(dialogo).toHaveTextContent("Y más de 999 más.");
    expect(dialogo).toHaveTextContent("También la usan más de 1000 recetas que no podés ver.");
  });
});
