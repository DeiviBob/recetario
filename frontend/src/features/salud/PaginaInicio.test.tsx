import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { PaginaInicio } from "./PaginaInicio";

function renderizar() {
  const cliente = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={cliente}>
      <PaginaInicio />
    </QueryClientProvider>,
  );
}

function responder(status: number, cuerpo: unknown, tipo = "application/json") {
  vi.spyOn(globalThis, "fetch").mockResolvedValue(
    new Response(JSON.stringify(cuerpo), { status, headers: { "Content-Type": tipo } }),
  );
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("PaginaInicio", () => {
  it("muestra carga y después OK cuando la API responde", async () => {
    responder(200, { estado: "ok" });
    renderizar();
    expect(screen.getByText("Consultando…")).toBeInTheDocument();
    expect(await screen.findByText("OK")).toBeInTheDocument();
  });

  it("muestra un error cuando la API no está disponible", async () => {
    responder(
      503,
      { type: "about:blank", title: "x", status: 503, codigo: "servicio_no_disponible" },
      "application/problem+json",
    );
    renderizar();
    expect(await screen.findByRole("alert")).toHaveTextContent("No pudimos conectar");
    expect(screen.queryByText("OK")).not.toBeInTheDocument();
  });
});
