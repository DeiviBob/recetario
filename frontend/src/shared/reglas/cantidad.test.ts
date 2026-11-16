// @vitest-environment node
import { describe, expect, it } from "vitest";

import { parsearCantidad } from "./cantidad";
import { cargarCasos } from "./casos";

describe("parsearCantidad (testdata/compartido/cantidad.json)", () => {
  const archivo = cargarCasos<string, number>("cantidad.json");
  const tolerancia = archivo.extras.tolerancia as number;

  it.each(archivo.casos)("$nombre", (caso) => {
    const r = parsearCantidad(caso.entrada);
    if (caso.tipo === "error") {
      expect(r).toEqual({ ok: false, error: caso.error });
      return;
    }
    if (!r.ok) throw new Error(`se esperaba ${String(caso.esperado)} y dio ${r.error}`);
    if (caso.esperado === null) {
      expect(r.cantidad).toBeNull();
    } else {
      expect(r.cantidad).not.toBeNull();
      expect(Math.abs((r.cantidad ?? NaN) - caso.esperado)).toBeLessThanOrEqual(tolerancia);
    }
  });
});

describe("parsearCantidad (extras, iguales a los de Go)", () => {
  it.each([
    ["1.000.000", 1_000_000],
    ["1000000", 1_000_000],
    ["10 ½", 10.5],
    ["0,125", 0.125],
  ] as const)("%s → %d", (entrada, esperado) => {
    const r = parsearCantidad(entrada);
    expect(r.ok && r.cantidad !== null && Math.abs(r.cantidad - esperado) < 1e-9).toBe(true);
  });

  it.each(["1..5", "1.", ".5,", "1 1", "½½", "1/2/3", "NaN", "Infinity", "1e3", "1 ½ 2", "/2"])(
    "%s → cantidad_invalida",
    (entrada) => {
      expect(parsearCantidad(entrada)).toEqual({ ok: false, error: "cantidad_invalida" });
    },
  );
});
