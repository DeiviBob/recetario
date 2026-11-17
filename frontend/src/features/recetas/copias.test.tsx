import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Receta } from "../../api/cliente";
import { apiFalsa, problema, renderizarApp, SIN_SESION } from "../../test/app";

// Fase 8: "Guardar una copia" y "Basada en … de @nick" en el detalle.

afterEach(() => {
  vi.restoreAllMocks();
});

const YO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "david_93" };
const ANA = { id: "0193b2a4-0000-7000-8000-000000000002", nick: "ana" };
const CON_SESION = { status: 200, cuerpo: YO };
const ORIGINAL = "0193f0a2-0000-7000-8000-000000000001";
const COPIA = "0193f0a2-0000-7000-8000-000000000002";

function receta(cambios: Partial<Receta> = {}): Receta {
  return {
    id: ORIGINAL, usuarioId: ANA.id, autor: { nick: ANA.nick }, visibilidad: "publica",
    basadaEn: null, basadaEnResuelta: null, nombre: "Chipa", porcionesBase: 4, porcionesElegidas: 4,
    ingredientes: [], pasos: [], observaciones: [], fotos: [], tags: [], referencias: [],
    referenciasResueltas: {}, avisos: [], creadaEn: "2026-11-16T10:00:00Z", actualizadaEn: "2026-11-16T10:00:00Z",
    version: 1, ...cambios,
  };
}

const copia = receta({
  id: COPIA, usuarioId: YO.id, autor: { nick: YO.nick }, visibilidad: "privada",
  basadaEn: { recetaId: ORIGINAL, usuarioId: ANA.id },
  basadaEnResuelta: { disponible: true, nombre: "Chipa", autor: { nick: ANA.nick } },
});

describe("Guardar una copia", () => {
  it("en una pública ajena: copia y abre la copia, que dice de cuál está basada", async () => {
    const llamadas = apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ORIGINAL}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${ORIGINAL}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
      [`POST /recetas/${ORIGINAL}/copias`]: { status: 201, cuerpo: copia },
      [`GET /recetas/${COPIA}`]: { status: 200, cuerpo: copia },
      [`GET /recetas/${COPIA}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
    });
    renderizarApp(`/recetas/${ORIGINAL}`);
    await userEvent.click(await screen.findByRole("button", { name: "Guardar una copia" }));

    const basada = await screen.findByTestId("basada-en");
    expect(basada).toHaveTextContent("Basada en Chipa de @ana");
    expect(screen.getByRole("link", { name: "Chipa" })).toHaveAttribute("href", `/recetas/${ORIGINAL}`);
    expect(screen.getByRole("link", { name: "@ana" })).toHaveAttribute("href", "/@ana");
    expect(screen.getByTestId("visibilidad")).toHaveTextContent("Privada");
    // Es mía: no se ofrece copiarla otra vez (y sí editarla).
    expect(screen.queryByRole("button", { name: "Guardar una copia" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Editar" })).toBeInTheDocument();
    expect(llamadas.filter((l) => l.clave === `POST /recetas/${ORIGINAL}/copias`)).toHaveLength(1);
  });

  it("no aparece en las propias ni en una privada", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ORIGINAL}`]: { status: 200, cuerpo: receta({ usuarioId: YO.id, autor: { nick: YO.nick } }) },
      [`GET /recetas/${ORIGINAL}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
    });
    renderizarApp(`/recetas/${ORIGINAL}`);
    expect(await screen.findByRole("link", { name: "Editar" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Guardar una copia" })).not.toBeInTheDocument();
  });

  it("sin sesión: enlace para ingresar y volver a la receta", async () => {
    apiFalsa({
      "GET /auth/yo": SIN_SESION,
      [`GET /recetas/${ORIGINAL}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${ORIGINAL}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
    });
    renderizarApp(`/recetas/${ORIGINAL}`);
    expect(await screen.findByRole("link", { name: "Ingresá para guardar una copia" }))
      .toHaveAttribute("href", `/ingresar?volver=${encodeURIComponent(`/recetas/${ORIGINAL}`)}`);
    expect(screen.queryByRole("button", { name: "Guardar una copia" })).not.toBeInTheDocument();
  });

  it("con el tope de recetas, el mensaje del código", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ORIGINAL}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${ORIGINAL}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
      [`POST /recetas/${ORIGINAL}/copias`]: problema(422, "validacion", [{ campo: "recetas", codigo: "demasiadas_recetas" }]),
    });
    renderizarApp(`/recetas/${ORIGINAL}`);
    await userEvent.click(await screen.findByRole("button", { name: "Guardar una copia" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Llegaste al máximo de 5.000 recetas.");
  });
});

describe("Basada en", () => {
  it("con la original no disponible: sin nombre, sin autor y sin enlace", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${COPIA}`]: { status: 200, cuerpo: { ...copia, basadaEn: null, basadaEnResuelta: { disponible: false } } },
      [`GET /recetas/${COPIA}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
    });
    renderizarApp(`/recetas/${COPIA}`);
    const basada = await screen.findByTestId("basada-en");
    expect(basada).toHaveTextContent(/^Basada en una receta no disponible$/);
    expect(basada.querySelector("a")).toBeNull();
  });

  it("con autor anónimo: @anonimo sin enlace", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${COPIA}`]: {
        status: 200,
        cuerpo: { ...copia, basadaEnResuelta: { disponible: true, nombre: "Chipa", autor: { nick: "anonimo" } } },
      },
      [`GET /recetas/${COPIA}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
    });
    renderizarApp(`/recetas/${COPIA}`);
    const basada = await screen.findByTestId("basada-en");
    expect(basada).toHaveTextContent("Basada en Chipa de @anonimo");
    expect(screen.queryByRole("link", { name: "@anonimo" })).not.toBeInTheDocument();
  });

  it("una receta que no es copia no muestra nada", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ORIGINAL}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${ORIGINAL}/usada-en`]: { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
    });
    renderizarApp(`/recetas/${ORIGINAL}`);
    await screen.findByRole("heading", { name: "Chipa" });
    expect(screen.queryByTestId("basada-en")).not.toBeInTheDocument();
  });
});
