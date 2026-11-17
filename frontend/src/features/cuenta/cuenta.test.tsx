import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { apiFalsa, problema, renderizarApp } from "../../test/app";
import { PREGUNTA_CONSERVAR } from "./PaginaCuenta";

afterEach(() => {
  vi.restoreAllMocks();
});

const YO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "ana" };
const CON_SESION = { status: 200, cuerpo: YO };

async function hastaConfirmar(u: ReturnType<typeof userEvent.setup>, opcion: RegExp, contrasena = "una contraseña") {
  await u.click(await screen.findByRole("button", { name: "Eliminar mi cuenta" }));
  const pregunta = screen.getByRole("group", { name: PREGUNTA_CONSERVAR });
  await u.click(within(pregunta).getByRole("radio", { name: opcion }));
  await u.click(screen.getByRole("button", { name: "Continuar" }));
  await u.type(screen.getByLabelText("Contraseña"), contrasena);
  await u.click(screen.getByRole("button", { name: "Continuar" }));
}

describe("/cuenta: eliminar la cuenta", () => {
  it("pregunta, pide la contraseña, confirma y deja la app sin sesión", async () => {
    const llamadas = apiFalsa({
      "GET /auth/yo": CON_SESION,
      "DELETE /usuarios/yo": { status: 204 },
    });
    const { router, cliente } = renderizarApp("/cuenta");
    const u = userEvent.setup();
    expect(await screen.findByRole("heading", { name: "Tu cuenta" })).toBeInTheDocument();

    await u.click(await screen.findByRole("button", { name: "Eliminar mi cuenta" }));
    // Sin elegir no avanza; el foco queda en la pregunta.
    expect(screen.getByRole("heading", { name: PREGUNTA_CONSERVAR })).toHaveFocus();
    await u.click(screen.getByRole("button", { name: "Continuar" }));
    expect(screen.getByRole("alert")).toHaveTextContent("Elegí una opción.");
    await u.click(screen.getByRole("radio", { name: /Sí, que sigan disponibles como @anonimo/ }));
    await u.click(screen.getByRole("button", { name: "Continuar" }));

    // Sin contraseña no avanza.
    await u.click(screen.getByRole("button", { name: "Continuar" }));
    expect(screen.getByRole("alert")).toHaveTextContent("Ingresá tu contraseña.");
    await u.type(screen.getByLabelText("Contraseña"), "una contraseña");
    await u.click(screen.getByRole("button", { name: "Continuar" }));

    // Confirmación final con el resumen de lo que pasa; todavía no se llamó a la API.
    expect(screen.getByRole("heading", { name: "¿Eliminar tu cuenta?" })).toHaveFocus();
    expect(screen.getByText(/Tus recetas públicas quedan disponibles como @anonimo/)).toBeInTheDocument();
    expect(llamadas.some((l) => l.clave === "DELETE /usuarios/yo")).toBe(false);
    await u.click(screen.getByRole("button", { name: "Eliminar mi cuenta definitivamente" }));

    expect(await screen.findByRole("heading", { name: "Tu cuenta fue eliminada" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/cuenta/eliminada");
    expect(llamadas.find((l) => l.clave === "DELETE /usuarios/yo")?.cuerpo).toEqual({
      contrasena: "una contraseña",
      conservarPublicas: true,
    });
    // Sin sesión: el menú ofrece ingresar y la caché de la cuenta se descartó.
    expect(screen.getByRole("link", { name: "Ingresar" })).toBeInTheDocument();
    expect(cliente.getQueryData(["auth", "yo"])).toBeNull();
  });

  it("con «No» manda conservarPublicas: false y lo dice en la confirmación", async () => {
    const llamadas = apiFalsa({ "GET /auth/yo": CON_SESION, "DELETE /usuarios/yo": { status: 204 } });
    renderizarApp("/cuenta");
    const u = userEvent.setup();
    await hastaConfirmar(u, /No, borrá también mis recetas públicas/);
    expect(screen.getByText(/Se borran todas tus recetas \(también las públicas\)/)).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Eliminar mi cuenta definitivamente" }));
    expect(await screen.findByRole("heading", { name: "Tu cuenta fue eliminada" })).toBeInTheDocument();
    expect(llamadas.find((l) => l.clave === "DELETE /usuarios/yo")?.cuerpo).toEqual({
      contrasena: "una contraseña",
      conservarPublicas: false,
    });
  });

  it("contraseña incorrecta: vuelve al campo con el error y se puede corregir", async () => {
    let intentos = 0;
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      "DELETE /usuarios/yo": () => (++intentos === 1 ? problema(403, "contrasena_incorrecta") : { status: 204 }),
    });
    renderizarApp("/cuenta");
    const u = userEvent.setup();
    await hastaConfirmar(u, /Sí/, "mal");
    await u.click(screen.getByRole("button", { name: "Eliminar mi cuenta definitivamente" }));
    const campo = await screen.findByLabelText("Contraseña");
    expect(campo).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByRole("alert")).toHaveTextContent("La contraseña no es correcta.");
    await u.clear(campo);
    await u.type(campo, "una contraseña");
    await u.click(screen.getByRole("button", { name: "Continuar" }));
    await u.click(screen.getByRole("button", { name: "Eliminar mi cuenta definitivamente" }));
    expect(await screen.findByRole("heading", { name: "Tu cuenta fue eliminada" })).toBeInTheDocument();
  });

  it.each([
    ["503 tiempo_agotado", problema(503, "tiempo_agotado"), "No pudimos eliminar tu cuenta, probá de nuevo."],
    ["429", problema(429, "demasiados_intentos"), "Hiciste muchos intentos. Esperá un rato y probá de nuevo."],
    ["403 cuenta_sistema", problema(403, "cuenta_sistema"), "Esta es una cuenta oficial: no se puede eliminar."],
    ["500", problema(500, "error_interno"), "No pudimos eliminar tu cuenta, probá de nuevo."],
  ])("%s: muestra el error, sigue con sesión y se puede reintentar", async (_, respuesta, mensaje) => {
    apiFalsa({ "GET /auth/yo": CON_SESION, "DELETE /usuarios/yo": respuesta });
    const { router } = renderizarApp("/cuenta");
    const u = userEvent.setup();
    await hastaConfirmar(u, /Sí/);
    await u.click(screen.getByRole("button", { name: "Eliminar mi cuenta definitivamente" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(mensaje);
    expect(router.state.location.pathname).toBe("/cuenta");
    expect(screen.getByRole("button", { name: "Eliminar mi cuenta definitivamente" })).toBeEnabled();
    expect(screen.getByTestId("nick-actual")).toHaveTextContent("@ana");
  });

  it("cancelar vuelve al inicio sin llamar a la API", async () => {
    const llamadas = apiFalsa({ "GET /auth/yo": CON_SESION });
    renderizarApp("/cuenta");
    const u = userEvent.setup();
    await hastaConfirmar(u, /Sí/);
    await u.click(screen.getByRole("button", { name: "Cancelar" }));
    expect(screen.getByRole("button", { name: "Eliminar mi cuenta" })).toBeInTheDocument();
    expect(llamadas.some((l) => l.clave === "DELETE /usuarios/yo")).toBe(false);
  });

  it("sin sesión manda a ingresar", async () => {
    apiFalsa({ "GET /auth/yo": problema(401, "no_autenticado") });
    const { router } = renderizarApp("/cuenta");
    expect(await screen.findByRole("heading", { name: "Ingresar" })).toBeInTheDocument();
    expect(router.state.location.search).toBe("?volver=%2Fcuenta");
  });

  it("el menú enlaza a la cuenta", async () => {
    apiFalsa({ "GET /auth/yo": CON_SESION, "GET /mis/recetas": { status: 200, cuerpo: { recetas: [], siguienteCursor: null } } });
    renderizarApp("/");
    expect(await screen.findByRole("link", { name: "Cuenta" })).toHaveAttribute("href", "/cuenta");
  });
});

describe("autor @anonimo", () => {
  const receta = (nick: string) => ({
    id: "0193f0a2-0000-7000-8000-000000000001", usuarioId: "00000000-0000-7000-8000-000000000000",
    autor: { nick }, visibilidad: "publica", basadaEn: null, basadaEnResuelta: null, nombre: "Chipa", porcionesBase: 4,
    porcionesElegidas: 4, ingredientes: [], pasos: [], observaciones: [], fotos: [], tags: [],
    referencias: [], referenciasResueltas: {}, avisos: [],
    creadaEn: "2026-11-16T10:00:00Z", actualizadaEn: "2026-11-16T10:00:00Z", version: 2,
  });

  it("se muestra como texto, sin enlace a un perfil", async () => {
    apiFalsa({
      "GET /auth/yo": problema(401, "no_autenticado"),
      "GET /recetas/0193f0a2-0000-7000-8000-000000000001": { status: 200, cuerpo: receta("anonimo") },
      "GET /recetas/0193f0a2-0000-7000-8000-000000000001/usada-en": { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
    });
    renderizarApp("/recetas/0193f0a2-0000-7000-8000-000000000001");
    expect(await screen.findByRole("heading", { name: "Chipa" })).toBeInTheDocument();
    expect(screen.getByText("@anonimo")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "@anonimo" })).not.toBeInTheDocument();
  });

  it("otro autor sí enlaza a su perfil", async () => {
    apiFalsa({
      "GET /auth/yo": problema(401, "no_autenticado"),
      "GET /recetas/0193f0a2-0000-7000-8000-000000000001": { status: 200, cuerpo: receta("ana") },
      "GET /recetas/0193f0a2-0000-7000-8000-000000000001/usada-en": { status: 200, cuerpo: { recetas: [], siguienteCursor: null } },
    });
    renderizarApp("/recetas/0193f0a2-0000-7000-8000-000000000001");
    expect(await screen.findByRole("link", { name: "@ana" })).toHaveAttribute("href", "/@ana");
  });
});
