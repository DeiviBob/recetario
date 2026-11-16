// @vitest-environment node
import { describe, expect, it } from "vitest";

import { cargarCasos } from "./casos";

// La lógica de cada regla se prueba en su propio archivo (ej. nick.test.ts).
describe("todos los archivos de casos", () => {
  it.each(["nick.json", "tags.json", "cantidad.json", "escalado.json", "referencias.json"])(
    "%s tiene nombres de caso únicos",
    (nombre) => {
      const nombres = cargarCasos<unknown, unknown>(nombre).casos.map((c) => c.nombre);
      expect(new Set(nombres).size).toBe(nombres.length);
    },
  );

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
