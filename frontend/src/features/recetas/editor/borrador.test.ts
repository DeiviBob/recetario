// @vitest-environment node
import { describe, expect, it } from "vitest";

import type { Receta } from "../../../api/cliente";
import {
  agregarTags,
  borradorDesdeReceta,
  borradorVacio,
  campoDeFila,
  entradaDesdeBorrador,
  erroresDelServidor,
  estaSucio,
  reducerBorrador,
  textoDeCantidad,
  type BorradorReceta,
} from "./borrador";

const RECETA: Receta = {
  id: "0193f0a2-7c1e-7b3a-9d2f-1a2b3c4d5e6f",
  usuarioId: "0193b2a4-0000-7000-8000-000000000001",
  autor: { nick: "david_93" },
  visibilidad: "privada",
  basadaEn: null,
  nombre: "Salsa crema",
  porcionesBase: 4,
  porcionesElegidas: 4,
  ingredientes: [
    { id: "i1", orden: 0, nombre: "Bechamel", cantidad: 500, unidad: "ml", nota: null, cantidadEscalada: 500, cantidadMostrada: "500 ml" },
    { id: "i2", orden: 1, nombre: "Harina", cantidad: 1.5, unidad: "taza", nota: null, cantidadEscalada: 1.5, cantidadMostrada: "1 ½ tazas" },
    { id: "i3", orden: 2, nombre: "Hojas", cantidad: 2, unidad: "manojo", nota: "frescas", cantidadEscalada: 2, cantidadMostrada: "2 manojo" },
    { id: "i4", orden: 3, nombre: "Sal", cantidad: null, unidad: null, nota: "a gusto", cantidadEscalada: null, cantidadMostrada: null },
  ],
  pasos: [{ id: "p1", orden: 0, texto: "Calentar." }],
  observaciones: [{ id: "o1", texto: "Rica." }],
  fotos: [],
  tags: ["salsa"],
  referencias: [],
  referenciasResueltas: {},
  avisos: [],
  creadaEn: "2026-11-16T10:00:00Z",
  actualizadaEn: "2026-11-16T10:00:00Z",
  version: 3,
};

describe("textoDeCantidad", () => {
  it.each([
    [null, ""],
    [500, "500"],
    [0.5, "½"],
    [1.5, "1 ½"],
    [1 / 3, "⅓"],
    [0.25, "¼"],
    [1.25, "1 ¼"],
    [2.2, "2,2"],
  ] as const)("%s → %s", (n, texto) => {
    expect(textoDeCantidad(n)).toBe(texto);
  });
});

describe("borrador ↔ API", () => {
  it("ida y vuelta conserva ids, cantidades y unidades", () => {
    const b = borradorDesdeReceta(RECETA);
    expect(b.ingredientes.map((i) => [i.cantidad, i.unidad, i.otra])).toEqual([
      ["500", "ml", false],
      ["1 ½", "taza", false],
      ["2", "manojo", true],
      ["", "", false],
    ]);
    const r = entradaDesdeBorrador(b);
    if (!r.ok) throw new Error(JSON.stringify(r.errores));
    expect(r.entrada.ingredientes).toEqual([
      { id: "i1", nombre: "Bechamel", cantidad: 500, unidad: "ml", nota: null },
      { id: "i2", nombre: "Harina", cantidad: 1.5, unidad: "taza", nota: null },
      { id: "i3", nombre: "Hojas", cantidad: 2, unidad: "manojo", nota: "frescas" },
      { id: "i4", nombre: "Sal", cantidad: null, unidad: null, nota: "a gusto" },
    ]);
    expect(r.entrada.pasos).toEqual([{ id: "p1", texto: "Calentar." }]);
    expect(r.entrada.fotos).toEqual([]);
    expect(r.entrada.porcionesBase).toBe(4);
  });

  it("parsea ½, 1/2, 1,5 al guardar", () => {
    let b = borradorVacio();
    b = { ...b, nombre: "Prueba" };
    const clave = b.ingredientes[0]?.clave ?? "";
    for (const [texto, numero] of [["½", 0.5], ["1/2", 0.5], ["1,5", 1.5], ["1 1/2", 1.5]] as const) {
      const r = entradaDesdeBorrador(reducerBorrador(b, { tipo: "ingrediente", clave, cambios: { nombre: "x", cantidad: texto } }));
      expect(r.ok && r.entrada.ingredientes[0]?.cantidad).toBe(numero);
    }
  });

  it("ignora filas vacías y valida las que tienen algo", () => {
    let b: BorradorReceta = { ...borradorVacio(), nombre: " ", porciones: "0" };
    b = reducerBorrador(b, { tipo: "agregar", lista: "ingredientes" });
    const [vacia, conCantidad] = b.ingredientes;
    b = reducerBorrador(b, { tipo: "ingrediente", clave: conCantidad?.clave ?? "", cambios: { cantidad: "a gusto" } });
    const r = entradaDesdeBorrador(b);
    expect(r.ok).toBe(false);
    if (r.ok) return;
    expect(r.errores).toEqual({
      nombre: "nombre_vacio",
      porcionesBase: "porciones_invalidas",
      [campoDeFila("ingredientes", conCantidad?.clave ?? "", "nombre")]: "nombre_vacio",
      [campoDeFila("ingredientes", conCantidad?.clave ?? "", "cantidad")]: "cantidad_invalida",
    });
    expect(Object.keys(r.errores).some((k) => k.includes(vacia?.clave ?? "-"))).toBe(false);
  });

  it("el tag pendiente se suma al guardar", () => {
    const b = { ...borradorDesdeReceta(RECETA), tagPendiente: "Cocina Paraguaya" };
    const r = entradaDesdeBorrador(b);
    expect(r.ok && r.entrada.tags).toEqual(["salsa", "cocina-paraguaya"]);
  });

  it("21 tags → demasiados_tags", () => {
    const b = { ...borradorDesdeReceta(RECETA), tags: Array.from({ length: 21 }, (_, i) => `t${String(i)}`) };
    const r = entradaDesdeBorrador(b);
    expect(r.ok ? null : r.errores.tags).toBe("demasiados_tags");
  });

  it("ubica los errores del 422 en las filas enviadas", () => {
    const b = borradorDesdeReceta(RECETA);
    const r = entradaDesdeBorrador(b);
    if (!r.ok) throw new Error("se esperaba ok");
    const e = erroresDelServidor(
      [
        { campo: "ingredientes[2].cantidad", codigo: "cantidad_invalida" },
        { campo: "tags", codigo: "tag_muy_largo" },
        { campo: "fotos", codigo: "foto_invalida" },
      ],
      r.claves,
    );
    expect(e).toEqual({
      [campoDeFila("ingredientes", b.ingredientes[2]?.clave ?? "", "cantidad")]: "cantidad_invalida",
      tags: "tag_muy_largo",
      general: "foto_invalida",
    });
  });
});

describe("reducer", () => {
  it("sube, baja y quita filas", () => {
    let b = borradorDesdeReceta(RECETA);
    const [a, , c] = b.ingredientes.map((i) => i.clave);
    b = reducerBorrador(b, { tipo: "mover", lista: "ingredientes", clave: c ?? "", delta: -1 });
    expect(b.ingredientes.map((i) => i.nombre)).toEqual(["Bechamel", "Hojas", "Harina", "Sal"]);
    b = reducerBorrador(b, { tipo: "mover", lista: "ingredientes", clave: a ?? "", delta: -1 });
    expect(b.ingredientes[0]?.nombre).toBe("Bechamel");
    b = reducerBorrador(b, { tipo: "quitar", lista: "ingredientes", clave: a ?? "" });
    expect(b.ingredientes.map((i) => i.nombre)).toEqual(["Hojas", "Harina", "Sal"]);
  });

  it("agrega tags normalizados sin repetir y limpia el pendiente", () => {
    const b = reducerBorrador(
      { ...borradorVacio(), tags: ["salsa"], tagPendiente: "#Salsa, Limón" },
      { tipo: "agregarTag", texto: "#Salsa, Limón" },
    );
    expect(b.tags).toEqual(["salsa", "limón"]);
    expect(b.tagPendiente).toBe("");
    expect(agregarTags(["limón"], "limon")).toEqual(["limón"]);
  });

  it("estaSucio compara con lo guardado", () => {
    const b = borradorDesdeReceta(RECETA);
    expect(estaSucio(b, b)).toBe(false);
    expect(estaSucio(reducerBorrador(b, { tipo: "campo", campo: "nombre", valor: "Otra" }), b)).toBe(true);
  });
});
