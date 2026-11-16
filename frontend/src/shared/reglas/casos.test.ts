// @vitest-environment node
import { describe, expect, it } from "vitest";

import { cargarCasos } from "./casos";

// La lógica del nick es de la Fase 1: acá solo se recorre nick.json y se
// verifica que los casos estén bien formados.
describe("nick.json", () => {
  const archivo = cargarCasos<string, string>("nick.json");
  const codigos = ["nick_corto", "nick_largo", "nick_invalido", "nick_reservado"];

  it("tiene casos con nombres únicos", () => {
    expect(archivo.casos.length).toBeGreaterThan(0);
    const nombres = archivo.casos.map((c) => c.nombre);
    expect(new Set(nombres).size).toBe(nombres.length);
  });

  it.each(archivo.casos)("$nombre", (caso) => {
    expect(typeof caso.entrada).toBe("string");
    if (caso.tipo === "error") {
      expect(codigos).toContain(caso.error);
    } else {
      expect(caso.esperado).toEqual(expect.any(String));
    }
  });
});

describe("todos los archivos de casos", () => {
  it.each(["nick.json", "tags.json", "cantidad.json", "escalado.json", "referencias.json"])(
    "%s se lee",
    (nombre) => {
      const a = cargarCasos<unknown, unknown>(nombre);
      expect(a.regla).not.toBe("");
      expect(a.fuente).not.toBe("");
      expect(a.casos.length).toBeGreaterThan(0);
    },
  );

  it("distingue esperado null y conserva los extras", () => {
    const a = cargarCasos<string, number>("cantidad.json");
    expect(a.casos.some((c) => c.tipo === "esperado" && c.esperado === null)).toBe(true);
    expect(a.extras).toHaveProperty("tolerancia");
  });
});
