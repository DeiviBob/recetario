// @vitest-environment node
import { describe, expect, it } from "vitest";

import { agruparPorSeccion, contarSecciones, SECCIONES_MAX } from "./secciones";

const item = (nombre: string, seccion: string | null) => ({ nombre, seccion });

describe("agruparPorSeccion", () => {
  it("sin secciones: un solo grupo sin título", () => {
    const items = [item("a", null), item("b", null)];
    expect(agruparPorSeccion(items)).toEqual([{ seccion: null, items, inicio: 0 }]);
  });

  it("lista vacía: sin grupos", () => {
    expect(agruparPorSeccion([])).toEqual([]);
  });

  it("ítems seguidos con la misma sección forman un grupo; inicio da la numeración de corrido", () => {
    const g = agruparPorSeccion([
      item("a", "Masa"),
      item("b", "Masa"),
      item("c", "Relleno"),
      item("d", null),
    ]);
    expect(g.map((x) => [x.seccion, x.items.map((i) => i.nombre).join(""), x.inicio])).toEqual([
      ["Masa", "ab", 0],
      ["Relleno", "c", 2],
      [null, "d", 3],
    ]);
  });

  it("el mismo título en dos tramos son dos grupos", () => {
    const g = agruparPorSeccion([item("a", "Masa"), item("b", "Relleno"), item("c", "Masa")]);
    expect(g.map((x) => x.seccion)).toEqual(["Masa", "Relleno", "Masa"]);
  });

  it("la comparación es exacta (mayúsculas cuentan)", () => {
    expect(agruparPorSeccion([item("a", "Masa"), item("b", "masa")])).toHaveLength(2);
  });

  it("seccion ausente (undefined) cuenta como sin sección", () => {
    expect(agruparPorSeccion([{ nombre: "a" }, { nombre: "b", seccion: null }])).toHaveLength(1);
  });
});

describe("contarSecciones", () => {
  it("cuenta títulos distintos, sin los vacíos", () => {
    expect(contarSecciones(["Masa", null, "Relleno", "Masa", "masa"])).toBe(3);
  });

  it("el tope es 20", () => {
    expect(SECCIONES_MAX).toBe(20);
  });
});
