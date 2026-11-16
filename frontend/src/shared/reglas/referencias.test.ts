// @vitest-environment node
import { describe, expect, it } from "vitest";

import { cargarCasos } from "./casos";
import { armarReferencia, parsearReferencias, REF_TEXTO_MAX, type Segmento } from "./referencias";

interface Esperado {
  segmentos: Segmento[];
  ids: string[];
}

describe("parsearReferencias (testdata/compartido/referencias.json)", () => {
  const archivo = cargarCasos<string, Esperado>("referencias.json");

  it("trae casos", () => {
    expect(archivo.casos.length).toBeGreaterThan(0);
  });

  it.each(archivo.casos)("$nombre", (caso) => {
    if (caso.tipo !== "esperado") throw new Error("referencias.json solo tiene casos con esperado");
    expect(parsearReferencias(caso.entrada)).toEqual(caso.esperado);
  });
});

describe("armarReferencia", () => {
  const id = "019a2b3c-4d5e-7f60-8a1b-2c3d4e5f6a7b";

  it("arma una referencia que se vuelve a parsear igual", () => {
    const texto = armarReferencia(id, "Bechamel");
    expect(texto).toBe(`[[${id}|Bechamel]]`);
    expect(parsearReferencias(texto).ids).toEqual([id]);
  });

  it("quita | [ ] y recorta a REF_TEXTO_MAX para que siempre parsee", () => {
    const texto = armarReferencia(id, `  Salsa [rápida] | ${"x".repeat(200)}`);
    const { segmentos } = parsearReferencias(texto);
    expect(segmentos).toHaveLength(1);
    const s = segmentos[0];
    expect(s && "ref" in s ? s.ref : null).toBe(id);
    expect(Array.from(s?.texto ?? "").length).toBeLessThanOrEqual(REF_TEXTO_MAX);
    expect(s?.texto.startsWith("Salsa rápida x")).toBe(true);
  });

  it("si el nombre queda vacío usa «receta»", () => {
    expect(armarReferencia(id, "[|]")).toBe(`[[${id}|receta]]`);
  });
});

describe("parsearReferencias (extras)", () => {
  it("el uuid nulo es texto común (igual que en Go)", () => {
    const texto = "Ver [[00000000-0000-0000-0000-000000000000|x]]";
    expect(parsearReferencias(texto)).toEqual({ segmentos: [{ texto }], ids: [] });
  });

  it("recorta como strings.TrimSpace de Go: U+FEFF no es espacio", () => {
    const id = "019a2b3c-4d5e-7f60-8a1b-2c3d4e5f6a7b";
    expect(parsearReferencias(`[[${id}|\u00A0x\u3000]]`).segmentos).toEqual([{ ref: id, texto: "x" }]);
    expect(parsearReferencias(`[[${id}|\uFEFFx]]`).segmentos).toEqual([{ ref: id, texto: "\uFEFFx" }]);
  });
});
