// @vitest-environment node
import { describe, expect, it } from "vitest";

import { cargarCasos } from "./casos";
import { cantidadMostrada, escalar } from "./escalado";
import { tipoDeUnidad } from "./unidades";

interface EntradaEscalado {
  cantidad: number | null;
  cantidadMax?: number | null;
  unidad: string | null;
  porcionesBase: number;
  porcionesElegidas: number;
}

describe("cantidadMostrada (testdata/compartido/escalado.json)", () => {
  const archivo = cargarCasos<EntradaEscalado, string>("escalado.json");

  it.each(archivo.casos)("$nombre", (caso) => {
    const r = cantidadMostrada(caso.entrada);
    if (caso.tipo === "error") {
      expect(r).toEqual({ ok: false, error: caso.error });
    } else {
      expect(r).toEqual({ ok: true, texto: caso.esperado });
    }
  });
});

describe("escalar", () => {
  it("no redondea", () => {
    expect(escalar(1, 3, 1)).toBeCloseTo(1 / 3, 12);
  });
});

describe("tipoDeUnidad", () => {
  it.each([
    [null, "conteo"],
    ["", "conteo"],
    ["g", "metrica"],
    ["ML", "metrica"],
    ["cucharada", "cocina"],
    ["puñado", "conteo"],
    ["manojo", "otra"],
  ] as const)("%s → %s", (unidad, tipo) => {
    expect(tipoDeUnidad(unidad)).toBe(tipo);
  });
});
