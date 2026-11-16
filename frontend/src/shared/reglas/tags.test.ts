// @vitest-environment node
import { describe, expect, it } from "vitest";

import { cargarCasos } from "./casos";
import { formaBusquedaTag, mostrarTag, normalizarTag, normalizarTags } from "./tags";

describe("normalizarTags (testdata/compartido/tags.json)", () => {
  const archivo = cargarCasos<string[], string[]>("tags.json");

  it.each(archivo.casos)("$nombre", (caso) => {
    const r = normalizarTags(caso.entrada);
    if (caso.tipo === "error") {
      expect(r).toEqual({ ok: false, error: caso.error });
    } else {
      expect(r).toEqual({ ok: true, tags: caso.esperado });
    }
  });

  const formas = archivo.extras.formaBusqueda as { entrada: string; esperado: string }[];
  it.each(formas)("formaBusqueda $entrada → $esperado", ({ entrada, esperado }) => {
    expect(formaBusquedaTag(entrada)).toBe(esperado);
  });
});

describe("tags (extras)", () => {
  it("tilde descompuesta es el mismo tag", () => {
    expect(normalizarTags(["limón", "limón"])).toEqual({ ok: true, tags: ["limón"] });
  });

  it("normalizarTag de un solo valor", () => {
    expect(normalizarTag("#Cocina Paraguaya")).toBe("cocina-paraguaya");
    expect(normalizarTag("!!")).toBe("");
  });

  it("mostrarTag antepone #", () => {
    expect(mostrarTag("salsa")).toBe("#salsa");
  });
});
