// @vitest-environment node
import { describe, expect, it } from "vitest";

import { cargarCasos } from "./casos";
import { mostrarNick, normalizarNick } from "./nick";

describe("normalizarNick (testdata/compartido/nick.json)", () => {
  const archivo = cargarCasos<string, string>("nick.json");

  it.each(archivo.casos)("$nombre", (caso) => {
    const r = normalizarNick(caso.entrada);
    if (caso.tipo === "error") {
      expect(r).toEqual({ ok: false, error: caso.error });
    } else {
      expect(r).toEqual({ ok: true, nick: caso.esperado });
    }
  });
});

describe("normalizarNick (extras)", () => {
  it("cuenta caracteres, no unidades UTF-16", () => {
    expect(normalizarNick("a".repeat(29) + "é")).toEqual({ ok: false, error: "nick_invalido" });
  });

  it("vacío es corto", () => {
    expect(normalizarNick("")).toEqual({ ok: false, error: "nick_corto" });
    expect(normalizarNick("@")).toEqual({ ok: false, error: "nick_corto" });
  });
});

describe("mostrarNick", () => {
  it("antepone @", () => {
    expect(mostrarNick("david_93")).toBe("@david_93");
  });
});
