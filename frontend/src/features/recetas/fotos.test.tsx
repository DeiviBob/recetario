import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Receta } from "../../api/cliente";
import { apiFalsa, problema, renderizarApp, type RespuestaFalsa } from "../../test/app";

afterEach(() => {
  vi.restoreAllMocks();
});

const YO = { id: "0193b2a4-0000-7000-8000-000000000001", nick: "david_93" };
const ID = "0193f0a2-7c1e-7b3a-9d2f-1a2b3c4d5e6f";
const M1 = "0193f0a2-0000-7000-8000-0000000000f1";
const M2 = "0193f0a2-0000-7000-8000-0000000000f2";
const CON_SESION = { status: 200, cuerpo: YO };
const VACIA = { status: 200, cuerpo: { recetas: [], siguienteCursor: null } };

function receta(cambios: Partial<Receta> = {}): Receta {
  return {
    id: ID, usuarioId: YO.id, autor: { nick: YO.nick }, visibilidad: "privada", basadaEn: null, basadaEnResuelta: null,
    nombre: "Tarta", porcionesBase: 4, porcionesElegidas: 4, ingredientes: [], pasos: [], observaciones: [],
    fotos: [], tags: [], referencias: [], referenciasResueltas: {}, avisos: [],
    creadaEn: "2026-11-16T10:00:00Z", actualizadaEn: "2026-11-16T10:00:00Z", version: 2, ...cambios,
  };
}

function archivo(nombre: string, bytes = 100, tipo = "image/jpeg"): File {
  return new File([new Uint8Array(bytes)], nombre, { type: tipo });
}

const subida = (mediaId: string): RespuestaFalsa => ({ status: 201, cuerpo: { mediaId, ancho: 800, alto: 600 } });

describe("mis recetas: portada", () => {
  it("muestra la miniatura de la portada en la tarjeta (y nada si no tiene)", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      "GET /mis/recetas": { status: 200, cuerpo: { siguienteCursor: null, recetas: [
        { id: ID, nombre: "Con foto", visibilidad: "privada", porcionesBase: 2, tags: [], portada: M1, actualizadaEn: "2026-11-16T10:00:00Z" },
        { id: M2, nombre: "Sin foto", visibilidad: "privada", porcionesBase: 2, tags: [], portada: null, actualizadaEn: "2026-11-16T10:00:00Z" },
      ] } },
    });
    renderizarApp("/");
    const portadas = await screen.findAllByTestId("portada");
    expect(portadas).toHaveLength(1);
    expect(portadas[0]).toHaveAttribute("src", `/api/v1/media/${M1}/miniatura`);
    expect(within(screen.getByRole("link", { name: /Con foto/ })).getByTestId("portada")).toBeInTheDocument();
  });
});

describe("detalle: galería", () => {
  it("muestra la portada en tamaño pantalla y cambia con las miniaturas", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: receta({ fotos: [
        { id: "fa", orden: 0, mediaId: M1, descripcion: "Recién salida" },
        { id: "fb", orden: 1, mediaId: M2, descripcion: null },
      ] }) },
      [`GET /recetas/${ID}/usada-en`]: VACIA,
    });
    renderizarApp(`/recetas/${ID}`);
    const grande = await screen.findByRole("img", { name: "Recién salida" });
    expect(grande).toHaveAttribute("src", `/api/v1/media/${M1}/pantalla`);
    expect(screen.getByText("Recién salida", { selector: "figcaption" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Ver Foto 2 de Tarta" }));
    expect(screen.getByRole("img", { name: "Foto 2 de Tarta" })).toHaveAttribute("src", `/api/v1/media/${M2}/pantalla`);
  });

  it("sin fotos no muestra la galería", async () => {
    apiFalsa({ "GET /auth/yo": CON_SESION, [`GET /recetas/${ID}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${ID}/usada-en`]: VACIA });
    renderizarApp(`/recetas/${ID}`);
    expect(await screen.findByRole("heading", { name: "Tarta" })).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Fotos" })).not.toBeInTheDocument();
  });
});

describe("editor: fotos", () => {
  it("sube, reordena (cambia la portada), describe, quita y manda las fotos al guardar", async () => {
    const mediaIds = [M1, M2];
    const llamadas = apiFalsa({
      "GET /auth/yo": CON_SESION,
      "POST /media": () => subida(mediaIds.shift() ?? ""),
      "POST /recetas": { status: 201, cuerpo: receta() },
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: receta() },
      [`GET /recetas/${ID}/usada-en`]: VACIA,
      "GET /mis/recetas": VACIA,
    });
    renderizarApp("/recetas/nueva");
    await userEvent.type(await screen.findByLabelText("Nombre"), "Tarta");
    await userEvent.upload(screen.getByLabelText("Agregar fotos"), [archivo("a.jpg"), archivo("b.jpg")]);

    const lista = await screen.findByRole("list", { name: "Fotos de la receta" });
    await waitFor(() => { expect(within(lista).getAllByRole("listitem")).toHaveLength(2); });
    const imagenes = () => within(lista).getAllByRole("img").map((i) => i.getAttribute("src"));
    expect(imagenes()).toEqual([`/api/v1/media/${M1}/miniatura`, `/api/v1/media/${M2}/miniatura`]);
    expect(within(within(lista).getAllByRole("listitem")[0] as HTMLElement).getByText("Portada")).toBeInTheDocument();
    // Una subida multipart por archivo, con su campo "archivo". (En jsdom el nombre del
    // archivo no llega al FormData de Node; en el navegador sí: lo cubre el e2e.)
    const subidas = llamadas.filter((l) => l.clave === "POST /media");
    expect(subidas).toHaveLength(2);
    for (const s of subidas) expect((s.cuerpo as { archivos: string[] }).archivos).toHaveLength(1);

    await userEvent.click(screen.getByRole("button", { name: "Subir foto 2" }));
    expect(imagenes()[0]).toBe(`/api/v1/media/${M2}/miniatura`);
    await userEvent.type(screen.getByLabelText("Descripción de la foto 1"), "Cortada");
    await userEvent.click(screen.getByRole("button", { name: "Quitar foto 2" }));
    expect(imagenes()).toEqual([`/api/v1/media/${M2}/miniatura`]);

    await userEvent.click(screen.getByRole("button", { name: "Guardar" }));
    await waitFor(() => { expect(llamadas.find((l) => l.clave === "POST /recetas")).toBeDefined(); });
    const cuerpo = llamadas.find((l) => l.clave === "POST /recetas")?.cuerpo as { fotos: unknown };
    expect(cuerpo.fotos).toEqual([{ mediaId: M2, descripcion: "Cortada" }]);
  });

  it("no deja guardar mientras sube y muestra los errores por archivo", async () => {
    let terminar: (r: RespuestaFalsa) => void = () => undefined;
    let llamada = 0;
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      // La primera queda pendiente hasta terminar(); la segunda (doc.pdf) la rechaza el servidor.
      "POST /media": () => {
        llamada += 1;
        if (llamada > 1) return problema(415, "formato_no_soportado");
        return new Promise<RespuestaFalsa>((resolve) => { terminar = resolve; });
      },
    });
    renderizarApp("/recetas/nueva");
    await userEvent.upload(await screen.findByLabelText("Agregar fotos"), archivo("lenta.jpg"));
    expect(await screen.findByText("Subiendo 1 foto…")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Esperando las fotos…" })).toBeDisabled();
    terminar(subida(M1));
    expect(await screen.findByRole("button", { name: "Guardar" })).toBeEnabled();

    // Archivo grande: se avisa sin subirlo. Formato no soportado: lo dice el servidor.
    await userEvent.upload(screen.getByLabelText("Agregar fotos"), [archivo("enorme.jpg", 11 * 1024 * 1024), archivo("doc.pdf")]);
    expect(await screen.findByText("doc.pdf: La foto tiene que ser JPEG, PNG o WebP.")).toBeInTheDocument();
    expect(screen.getByText("enorme.jpg: La foto pesa más de 10 MB.")).toBeInTheDocument();
  });

  it("al editar carga las fotos guardadas y no deja pasar de 10", async () => {
    const fotos = Array.from({ length: 10 }, (_, i) => ({
      id: `f${String(i)}`, orden: i, mediaId: `0193f0a2-0000-7000-8000-${String(i).padStart(12, "0")}`, descripcion: null,
    }));
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: receta({ fotos }) },
      "GET /mis/tags": { status: 200, cuerpo: { tags: [] } },
    });
    renderizarApp(`/recetas/${ID}/editar`);
    const lista = await screen.findByRole("list", { name: "Fotos de la receta" });
    expect(within(lista).getAllByRole("listitem")).toHaveLength(10);
    expect(screen.getByLabelText("Agregar fotos")).toBeDisabled();
  });

  it("422 foto_invalida se muestra en la foto", async () => {
    apiFalsa({
      "GET /auth/yo": CON_SESION,
      [`GET /recetas/${ID}`]: { status: 200, cuerpo: receta({ fotos: [{ id: "fa", orden: 0, mediaId: M1, descripcion: null }] }) },
      "GET /mis/tags": { status: 200, cuerpo: { tags: [] } },
      [`PUT /recetas/${ID}`]: problema(422, "validacion", [{ campo: "fotos[0].mediaId", codigo: "foto_invalida" }]),
    });
    renderizarApp(`/recetas/${ID}/editar`);
    await userEvent.click(await screen.findByRole("button", { name: "Guardar" }));
    expect(await screen.findByText("Esta foto no se puede usar. Quitala y subila de nuevo.")).toBeInTheDocument();
  });
});
