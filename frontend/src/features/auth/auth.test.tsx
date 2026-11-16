import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { apiFalsa, problema, renderizarApp, SIN_SESION } from "../../test/app";
import { destinoSeguro } from "./volver";

afterEach(() => {
  vi.restoreAllMocks();
});

const USUARIO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "david_93" };
// "/" es "Mis recetas" desde la Fase 2.
const MIS_RECETAS = { status: 200, cuerpo: { recetas: [], siguienteCursor: null } };

async function completar(nick: string, contrasena: string) {
  const u = userEvent.setup();
  await u.type(await screen.findByLabelText("Nick"), nick);
  await u.type(screen.getByLabelText("Contraseña"), contrasena);
  return u;
}

describe("registro", () => {
  it("avisa que la contraseña no se puede recuperar", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION });
    renderizarApp("/registro");
    expect(await screen.findByRole("note")).toHaveTextContent(
      "Guardá bien tu contraseña: si la olvidás, no se puede recuperar la cuenta.",
    );
  });

  it("valida nick y contraseña antes de enviar", async () => {
    const llamadas = apiFalsa({ "GET /auth/yo": SIN_SESION });
    renderizarApp("/registro");
    const u = await completar("juan.perez", "corta");
    await u.click(screen.getByRole("button", { name: "Crear cuenta" }));
    expect(screen.getByText("Usá solo letras sin tildes, números y guion bajo (_).")).toBeInTheDocument();
    expect(screen.getByText("La contraseña tiene que tener al menos 8 caracteres.")).toBeInTheDocument();
    expect(screen.getByLabelText("Nick")).toHaveAttribute("aria-invalid", "true");
    expect(llamadas.some((l) => l.clave === "POST /auth/registro")).toBe(false);
  });

  it("@anonimo está reservado", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION });
    renderizarApp("/registro");
    const u = await completar("@anonimo", "una contraseña");
    await u.click(screen.getByRole("button", { name: "Crear cuenta" }));
    expect(screen.getByText("Ese nick está reservado. Elegí otro.")).toBeInTheDocument();
  });

  it("muestra nick_tomado en el campo nick", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION, "POST /auth/registro": problema(409, "nick_tomado") });
    renderizarApp("/registro");
    const u = await completar("david_93", "una contraseña");
    await u.click(screen.getByRole("button", { name: "Crear cuenta" }));
    expect(await screen.findByText("Ese nick ya está en uso. Elegí otro.")).toBeInTheDocument();
  });

  it("muestra errores 422 por campo", async () => {
    apiFalsa({
      "GET /auth/yo": SIN_SESION,
      "POST /auth/registro": problema(422, "validacion", [{ campo: "contrasena", codigo: "contrasena_larga" }]),
    });
    renderizarApp("/registro");
    const u = await completar("david_93", "una contraseña");
    await u.click(screen.getByRole("button", { name: "Crear cuenta" }));
    expect(await screen.findByText("La contraseña puede tener hasta 128 caracteres.")).toBeInTheDocument();
  });

  it("al registrarse entra y muestra @nick en el menú", async () => {
    const llamadas = apiFalsa({
      "GET /auth/yo": SIN_SESION,
      "POST /auth/registro": { status: 201, cuerpo: USUARIO },
      "GET /mis/recetas": MIS_RECETAS,
    });
    const { router } = renderizarApp("/registro");
    const u = await completar("@David_93", "una contraseña");
    await u.click(screen.getByRole("button", { name: "Crear cuenta" }));
    expect(await screen.findByTestId("nick-actual")).toHaveTextContent("@david_93");
    expect(router.state.location.pathname).toBe("/");
    // Se manda lo que escribió: la normalización la decide el backend.
    expect(llamadas.find((l) => l.clave === "POST /auth/registro")?.cuerpo).toEqual({
      nick: "@David_93",
      contrasena: "una contraseña",
    });
  });
});

describe("ingreso", () => {
  it("credenciales inválidas muestran un mensaje que no distingue la causa", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION, "POST /auth/ingreso": problema(401, "credenciales_invalidas") });
    renderizarApp("/ingresar");
    const u = await completar("david_93", "mala contraseña");
    await u.click(screen.getByRole("button", { name: "Ingresar" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Nick o contraseña incorrectos.");
  });

  it("demasiados intentos", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION, "POST /auth/ingreso": problema(429, "demasiados_intentos") });
    renderizarApp("/ingresar");
    const u = await completar("david_93", "una contraseña");
    await u.click(screen.getByRole("button", { name: "Ingresar" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Hiciste demasiados intentos");
  });

  it("error de red muestra un mensaje genérico", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION, "POST /auth/ingreso": problema(500, "error_interno") });
    renderizarApp("/ingresar");
    const u = await completar("david_93", "una contraseña");
    await u.click(screen.getByRole("button", { name: "Ingresar" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("No pudimos conectar con el servidor");
  });

  it("muestra el estado de envío", async () => {
    let soltar: () => void = () => undefined;
    const pendiente = new Promise<void>((r) => {
      soltar = r;
    });
    apiFalsa({
      "GET /auth/yo": SIN_SESION,
      "GET /mis/recetas": MIS_RECETAS,
      "POST /auth/ingreso": async () => {
        await pendiente;
        return { status: 200, cuerpo: USUARIO };
      },
    });
    renderizarApp("/ingresar");
    const u = await completar("david_93", "una contraseña");
    await u.click(screen.getByRole("button", { name: "Ingresar" }));
    expect(screen.getByRole("button", { name: "Ingresando…" })).toBeDisabled();
    soltar();
    expect(await screen.findByTestId("nick-actual")).toHaveTextContent("@david_93");
  });
});

describe("rutas", () => {
  it("una ruta protegida sin sesión manda a /ingresar y vuelve después", async () => {
    let conSesion = false;
    apiFalsa({
      "GET /auth/yo": () => (conSesion ? { status: 200, cuerpo: USUARIO } : SIN_SESION),
      "POST /auth/ingreso": () => {
        conSesion = true;
        return { status: 200, cuerpo: USUARIO };
      },
      "GET /mis/recetas": MIS_RECETAS,
    });
    const { router } = renderizarApp("/");
    await screen.findByRole("heading", { name: "Ingresar" });
    expect(router.state.location.pathname).toBe("/ingresar");
    expect(router.state.location.search).toBe("?volver=%2F");
    const u = await completar("david_93", "una contraseña");
    await u.click(screen.getByRole("button", { name: "Ingresar" }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/");
    });
    expect(await screen.findByText("OK")).toBeInTheDocument();
  });

  it("con sesión, /ingresar redirige al inicio", async () => {
    apiFalsa({ "GET /auth/yo": { status: 200, cuerpo: USUARIO }, "GET /mis/recetas": MIS_RECETAS });
    const { router } = renderizarApp("/ingresar");
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/");
    });
  });

  it("si no se puede consultar la sesión muestra error con reintento", async () => {
    apiFalsa({ "GET /auth/yo": problema(503, "servicio_no_disponible") });
    renderizarApp("/");
    expect(await screen.findByRole("alert")).toHaveTextContent("No pudimos conectar");
    expect(screen.getByRole("button", { name: "Reintentar" })).toBeInTheDocument();
  });

  it("solo acepta destinos internos", () => {
    expect(destinoSeguro("/recetas/1")).toBe("/recetas/1");
    expect(destinoSeguro("//malo.com")).toBe("/");
    expect(destinoSeguro("https://malo.com")).toBe("/");
    expect(destinoSeguro("/\\malo.com")).toBe("/");
    expect(destinoSeguro(null)).toBe("/");
  });
});

describe("menú", () => {
  it("sin sesión ofrece ingresar y crear cuenta", async () => {
    apiFalsa({ "GET /auth/yo": SIN_SESION });
    renderizarApp("/registro");
    expect(await screen.findByRole("link", { name: "Ingresar" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Crear cuenta" })).toBeInTheDocument();
  });

  it("cerrar sesión llama a /auth/salida y vuelve a /ingresar", async () => {
    const llamadas = apiFalsa({
      "GET /auth/yo": { status: 200, cuerpo: USUARIO },
      "GET /mis/recetas": MIS_RECETAS,
      "POST /auth/salida": { status: 204 },
    });
    const { router } = renderizarApp("/");
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Cerrar sesión" }));
    await screen.findByRole("heading", { name: "Ingresar" });
    expect(router.state.location.pathname).toBe("/ingresar");
    expect(screen.queryByTestId("nick-actual")).not.toBeInTheDocument();
    expect(llamadas.map((l) => l.clave)).toContain("POST /auth/salida");
  });
});

describe("validarContrasena", () => {
  it("cuenta caracteres tras NFC", async () => {
    const { validarContrasena } = await import("./contrasena");
    expect(validarContrasena("1234567")).toBe("contrasena_corta");
    expect(validarContrasena("12345678")).toBeNull();
    expect(validarContrasena("ñ".repeat(128))).toBeNull();
    expect(validarContrasena("ñ".repeat(128))).toBeNull();
    expect(validarContrasena("x".repeat(129))).toBe("contrasena_larga");
  });
});
