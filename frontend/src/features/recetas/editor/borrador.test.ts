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
  esSeccion,
  estaSucio,
  reducerBorrador,
  textoDeCantidad,
  textoDeRango,
  type BorradorReceta,
  type FilaIngrediente,
  type FilaSeccion,
} from "./borrador";

/** Los ingredientes del borrador, sin las filas de título. */
const ingredientes = (b: BorradorReceta) => b.ingredientes.filter((f): f is FilaIngrediente => !esSeccion(f));

const RECETA: Receta = {
  id: "0193f0a2-7c1e-7b3a-9d2f-1a2b3c4d5e6f",
  usuarioId: "0193b2a4-0000-7000-8000-000000000001",
  autor: { nick: "david_93" },
  visibilidad: "privada",
  basadaEn: null, basadaEnResuelta: null,
  nombre: "Salsa crema",
  porcionesBase: 4,
  porcionesElegidas: 4,
  ingredientes: [
    { id: "i1", orden: 0, nombre: "Bechamel", cantidad: 500, cantidadMax: null, unidad: "ml", nota: null, seccion: null, cantidadEscalada: 500, cantidadMaxEscalada: null, cantidadMostrada: "500 ml" },
    { id: "i2", orden: 1, nombre: "Harina", cantidad: 1.5, cantidadMax: null, unidad: "taza", nota: null, seccion: null, cantidadEscalada: 1.5, cantidadMaxEscalada: null, cantidadMostrada: "1 ½ tazas" },
    { id: "i3", orden: 2, nombre: "Hojas", cantidad: 2, cantidadMax: null, unidad: "manojo", nota: "frescas", seccion: null, cantidadEscalada: 2, cantidadMaxEscalada: null, cantidadMostrada: "2 manojo" },
    { id: "i4", orden: 3, nombre: "Sal", cantidad: null, cantidadMax: null, unidad: null, nota: "a gusto", seccion: null, cantidadEscalada: null, cantidadMaxEscalada: null, cantidadMostrada: null },
  ],
  pasos: [{ id: "p1", orden: 0, texto: "Calentar.", seccion: null }],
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
    expect(b.ingredientes.every((f) => !esSeccion(f))).toBe(true);
    expect(ingredientes(b).map((i) => [i.cantidad, i.unidad, i.otra])).toEqual([
      ["500", "ml", false],
      ["1 ½", "taza", false],
      ["2", "manojo", true],
      ["", "", false],
    ]);
    const r = entradaDesdeBorrador(b);
    if (!r.ok) throw new Error(JSON.stringify(r.errores));
    expect(r.entrada.ingredientes).toEqual([
      { id: "i1", nombre: "Bechamel", cantidad: 500, cantidadMax: null, unidad: "ml", nota: null, seccion: null },
      { id: "i2", nombre: "Harina", cantidad: 1.5, cantidadMax: null, unidad: "taza", nota: null, seccion: null },
      { id: "i3", nombre: "Hojas", cantidad: 2, cantidadMax: null, unidad: "manojo", nota: "frescas", seccion: null },
      { id: "i4", nombre: "Sal", cantidad: null, cantidadMax: null, unidad: null, nota: "a gusto", seccion: null },
    ]);
    expect(r.entrada.pasos).toEqual([{ id: "p1", texto: "Calentar.", seccion: null }]);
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
        { campo: "fotos", codigo: "demasiados_elementos" },
        { campo: "referencias", codigo: "demasiadas_referencias" },
      ],
      r.claves,
    );
    expect(e).toEqual({
      [campoDeFila("ingredientes", b.ingredientes[2]?.clave ?? "", "cantidad")]: "cantidad_invalida",
      tags: "tag_muy_largo",
      fotos: "demasiados_elementos",
      general: "demasiadas_referencias",
    });
  });
});

describe("reducer", () => {
  it("sube, baja y quita filas", () => {
    let b = borradorDesdeReceta(RECETA);
    const [a, , c] = b.ingredientes.map((i) => i.clave);
    b = reducerBorrador(b, { tipo: "mover", lista: "ingredientes", clave: c ?? "", delta: -1 });
    expect(ingredientes(b).map((i) => i.nombre)).toEqual(["Bechamel", "Hojas", "Harina", "Sal"]);
    b = reducerBorrador(b, { tipo: "mover", lista: "ingredientes", clave: a ?? "", delta: -1 });
    expect(ingredientes(b)[0]?.nombre).toBe("Bechamel");
    b = reducerBorrador(b, { tipo: "quitar", lista: "ingredientes", clave: a ?? "" });
    expect(ingredientes(b).map((i) => i.nombre)).toEqual(["Hojas", "Harina", "Sal"]);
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

describe("fotos", () => {
  const M1 = "0193f0a2-0000-7000-8000-0000000000f1";
  const M2 = "0193f0a2-0000-7000-8000-0000000000f2";
  const conFotos: Receta = {
    ...RECETA,
    fotos: [
      { id: "fa", orden: 0, mediaId: M1, descripcion: "Terminada" },
      { id: "fb", orden: 1, mediaId: M2, descripcion: null },
    ],
  };

  it("ida y vuelta con la API: conserva ids, orden y descripción", () => {
    const b = borradorDesdeReceta(conFotos);
    expect(b.fotos.map((f) => [f.id, f.mediaId, f.descripcion])).toEqual([["fa", M1, "Terminada"], ["fb", M2, ""]]);
    const r = entradaDesdeBorrador(b);
    if (!r.ok) throw new Error("tendría que ser válido");
    expect(r.entrada.fotos).toEqual([
      { id: "fa", mediaId: M1, descripcion: "Terminada" },
      { id: "fb", mediaId: M2, descripcion: null },
    ]);
  });

  it("agregar, mover (cambia la portada) y quitar", () => {
    let b = reducerBorrador(borradorVacio(), { tipo: "agregarFoto", mediaId: M1 });
    b = reducerBorrador(b, { tipo: "agregarFoto", mediaId: M2 });
    expect(b.fotos.map((f) => f.mediaId)).toEqual([M1, M2]);
    const segunda = b.fotos[1]?.clave ?? "";
    b = reducerBorrador(b, { tipo: "mover", lista: "fotos", clave: segunda, delta: -1 });
    expect(b.fotos.map((f) => f.mediaId)).toEqual([M2, M1]);
    b = reducerBorrador(b, { tipo: "descripcionFoto", clave: segunda, descripcion: "  Plato  " });
    b = reducerBorrador(b, { tipo: "quitar", lista: "fotos", clave: b.fotos[1]?.clave ?? "" });
    expect(b.fotos).toHaveLength(1);
    const r = entradaDesdeBorrador({ ...b, nombre: "X" });
    expect(r.ok && r.entrada.fotos).toEqual([{ mediaId: M2, descripcion: "Plato" }]);
  });

  it("ubica los errores del 422 en la foto que se mandó", () => {
    const b = borradorDesdeReceta(conFotos);
    const r = entradaDesdeBorrador(b);
    if (!r.ok) throw new Error("tendría que ser válido");
    const errores = erroresDelServidor(
      [{ campo: "fotos[1].mediaId", codigo: "foto_invalida" }, { campo: "fotos", codigo: "demasiados_elementos" }],
      r.claves,
    );
    expect(errores[campoDeFila("fotos", b.fotos[1]?.clave ?? "", "mediaId")]).toBe("foto_invalida");
    expect(errores.fotos).toBe("demasiados_elementos");
  });
});

describe("rangos", () => {
  it.each([
    [60, 70, "60-70"],
    [0.5, 1, "½-1"],
    [1.5, 2, "1 ½-2"],
    [500, null, "500"],
    [null, null, ""],
  ] as const)("textoDeRango(%s, %s) → %s", (min, max, texto) => {
    expect(textoDeRango(min, max)).toBe(texto);
  });

  it("parsea el rango al guardar y lo devuelve en el mismo campo", () => {
    const b = borradorVacio();
    const clave = b.ingredientes[0]?.clave ?? "";
    const con = (cantidad: string) =>
      entradaDesdeBorrador(reducerBorrador({ ...b, nombre: "X" }, { tipo: "ingrediente", clave, cambios: { nombre: "Leche", cantidad } }));
    const r = con("60 a 70");
    expect(r.ok && [r.entrada.ingredientes[0]?.cantidad, r.entrada.ingredientes[0]?.cantidadMax]).toEqual([60, 70]);
    const invertido = con("70-60");
    expect(invertido.ok ? null : invertido.errores[campoDeFila("ingredientes", clave, "cantidad")]).toBe("rango_invalido");
  });
});

describe("secciones", () => {
  const ing = (id: string, nombre: string, seccion: string | null, cantidad: number | null = null, cantidadMax: number | null = null) => ({
    id, orden: 0, nombre, cantidad, cantidadMax, unidad: null, nota: null, seccion,
    cantidadEscalada: cantidad, cantidadMaxEscalada: cantidadMax, cantidadMostrada: null,
  });
  const CON_SECCIONES: Receta = {
    ...RECETA,
    ingredientes: [
      ing("i1", "Harina", "Masa"),
      ing("i2", "Manteca", "Masa"),
      ing("i3", "Acelga", "Relleno"),
      ing("i4", "Leche", null, 60, 70),
      ing("i5", "Sal", "Masa"),
    ],
    pasos: [
      { id: "p1", orden: 0, texto: "Amasar.", seccion: null },
      { id: "p2", orden: 1, texto: "Armar.", seccion: "Armado" },
    ],
  };
  const forma = (b: BorradorReceta, lista: "ingredientes" | "pasos") =>
    b[lista].map((f) => (esSeccion(f) ? `#${f.titulo}` : "nombre" in f ? f.nombre : f.texto));

  it("API → borrador: un título cada vez que cambia la sección (volver a null = título vacío)", () => {
    const b = borradorDesdeReceta(CON_SECCIONES);
    expect(forma(b, "ingredientes")).toEqual(["#Masa", "Harina", "Manteca", "#Relleno", "Acelga", "#", "Leche", "#Masa", "Sal"]);
    expect(forma(b, "pasos")).toEqual(["Amasar.", "#Armado", "Armar."]);
    expect(ingredientes(b)[3]?.cantidad).toBe("60-70");
  });

  it("ida y vuelta conserva las secciones y el rango", () => {
    const r = entradaDesdeBorrador(borradorDesdeReceta(CON_SECCIONES));
    if (!r.ok) throw new Error(JSON.stringify(r.errores));
    expect(r.entrada.ingredientes.map((i) => [i.nombre, i.seccion])).toEqual([
      ["Harina", "Masa"], ["Manteca", "Masa"], ["Acelga", "Relleno"], ["Leche", null], ["Sal", "Masa"],
    ]);
    expect(r.entrada.ingredientes[3]).toMatchObject({ cantidad: 60, cantidadMax: 70 });
    expect(r.entrada.pasos.map((p) => p.seccion)).toEqual([null, "Armado"]);
  });

  it("agregar sección: título con la clave dada y un ítem vacío debajo; el ítem nuevo es de esa sección", () => {
    let b = { ...borradorVacio(), nombre: "X" };
    b = reducerBorrador(b, { tipo: "agregarSeccion", lista: "ingredientes", clave: "s1" });
    expect(b.ingredientes.map((f) => f.tipo)).toEqual(["ingrediente", "seccion", "ingrediente"]);
    b = reducerBorrador(b, { tipo: "tituloSeccion", lista: "ingredientes", clave: "s1", titulo: "  Para el relleno " });
    const ultimo = b.ingredientes[2]?.clave ?? "";
    b = reducerBorrador(b, { tipo: "ingrediente", clave: ultimo, cambios: { nombre: "Acelga" } });
    const r = entradaDesdeBorrador(b);
    expect(r.ok && r.entrada.ingredientes).toMatchObject([{ nombre: "Acelga", seccion: "Para el relleno" }]);
  });

  it("quitar un título pasa sus ítems a la sección anterior (o los deja sin sección)", () => {
    let b = borradorDesdeReceta(CON_SECCIONES);
    const relleno = b.ingredientes.find((f) => esSeccion(f) && f.titulo === "Relleno")?.clave ?? "";
    b = reducerBorrador(b, { tipo: "quitar", lista: "ingredientes", clave: relleno });
    let r = entradaDesdeBorrador(b);
    expect(r.ok && r.entrada.ingredientes.map((i) => i.seccion)).toEqual(["Masa", "Masa", "Masa", null, "Masa"]);
    const armado = b.pasos.find(esSeccion)?.clave ?? "";
    b = reducerBorrador(b, { tipo: "quitar", lista: "pasos", clave: armado });
    r = entradaDesdeBorrador(b);
    expect(r.ok && r.entrada.pasos.map((p) => p.seccion)).toEqual([null, null]);
  });

  it("mover un título cambia la sección de los ítems que cruza", () => {
    let b = borradorDesdeReceta(CON_SECCIONES);
    const relleno = b.ingredientes.find((f) => esSeccion(f) && f.titulo === "Relleno")?.clave ?? "";
    b = reducerBorrador(b, { tipo: "mover", lista: "ingredientes", clave: relleno, delta: -1 });
    const r = entradaDesdeBorrador(b);
    expect(r.ok && r.entrada.ingredientes.map((i) => i.seccion).slice(0, 3)).toEqual(["Masa", "Relleno", "Relleno"]);
  });

  it("un título vacío deja sus ítems sin sección; un título sin ítems no se manda", () => {
    let b = { ...borradorVacio(), nombre: "X" };
    b = reducerBorrador(b, { tipo: "agregarSeccion", lista: "pasos", clave: "s1" });
    b = reducerBorrador(b, { tipo: "texto", lista: "pasos", clave: b.pasos[2]?.clave ?? "", texto: "Hornear." });
    b = reducerBorrador(b, { tipo: "agregarSeccion", lista: "pasos", clave: "s2" });
    b = reducerBorrador(b, { tipo: "tituloSeccion", lista: "pasos", clave: "s2", titulo: "Sin pasos" });
    const r = entradaDesdeBorrador(b);
    expect(r.ok && r.entrada.pasos).toEqual([{ texto: "Hornear.", seccion: null }]);
  });

  it("límites: título de más de 100 y más de 20 secciones distintas", () => {
    let b = { ...borradorVacio(), nombre: "X" };
    for (let i = 0; i < 21; i++) {
      b = reducerBorrador(b, { tipo: "agregarSeccion", lista: "ingredientes", clave: `s${String(i)}` });
      b = reducerBorrador(b, { tipo: "tituloSeccion", lista: "ingredientes", clave: `s${String(i)}`, titulo: `S${String(i)}` });
      const fila = b.ingredientes.at(-1)?.clave ?? "";
      b = reducerBorrador(b, { tipo: "ingrediente", clave: fila, cambios: { nombre: "x" } });
    }
    b = reducerBorrador(b, { tipo: "tituloSeccion", lista: "ingredientes", clave: "s0", titulo: "ñ".repeat(101) });
    const r = entradaDesdeBorrador(b);
    expect(r.ok ? null : r.errores).toEqual({
      [campoDeFila("ingredientes", "s0", "titulo")]: "muy_largo",
      ingredientes: "demasiadas_secciones",
    });
    // 20 distintas: vale (100 caracteres también).
    b = reducerBorrador(b, { tipo: "tituloSeccion", lista: "ingredientes", clave: "s0", titulo: "ñ".repeat(100) });
    b = reducerBorrador(b, { tipo: "tituloSeccion", lista: "ingredientes", clave: "s20", titulo: "S1" });
    expect(entradaDesdeBorrador(b).ok).toBe(true);
  });

  it("ubica los errores del 422 en el título de la sección y en el campo cantidad", () => {
    const b = borradorDesdeReceta(CON_SECCIONES);
    const r = entradaDesdeBorrador(b);
    if (!r.ok) throw new Error("se esperaba ok");
    const titulos: FilaSeccion[] = b.ingredientes.filter(esSeccion);
    const e = erroresDelServidor(
      [
        { campo: "ingredientes[2].seccion", codigo: "muy_largo" },
        { campo: "ingredientes[3].cantidadMax", codigo: "rango_invalido" },
        { campo: "pasos", codigo: "demasiadas_secciones" },
      ],
      r.claves,
    );
    expect(e).toEqual({
      [campoDeFila("ingredientes", titulos[1]?.clave ?? "", "titulo")]: "muy_largo",
      [campoDeFila("ingredientes", ingredientes(b)[3]?.clave ?? "", "cantidad")]: "rango_invalido",
      pasos: "demasiadas_secciones",
    });
  });
});
