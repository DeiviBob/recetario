// Prueba de carga de toda la app (Fase 9; la de búsqueda es de la Fase 5): mezcla de
// lecturas y escrituras sobre 100k usuarios y ~2M recetas (make carga). La corre
// carga/correr.sh, que además arma carga/ids.json con ids reales de la base.
//
// Criterio: p95 < 150 ms por endpoint, todos a la vez; el ingreso (argon2id, 64 MiB) tiene
// su propio umbral de 500 ms (ARQUITECTURA §4) y corre en paralelo con el resto para ver
// que el tope de hashes simultáneos no frena a los demás endpoints.
import http from "k6/http";
import { check } from "k6";

const BASE = __ENV.BASE;
const datos = JSON.parse(open("/carga/datos.json"));
const ids = JSON.parse(open("/carga/ids.json"));
const JSON_HDR = { "Content-Type": "application/json" };

// Búsqueda: mismas consultas que la Fase 5 (peor caso del nivel 3, raras, tipeo, ingredientes, #tag).
const comunes = ["salsa", "pollo", "torta", "pol", "sal", "tor", "salsa de tomate", "torta de chocolate",
  "pollo al horno", "tarta", "empanadas", "guiso"];
const raras = ["chipa guasu", "mbeju", "vori vori", "kiveve", "carbonada", "pastel mandio", "chupin"];
const tipeo = ["tomte", "polo", "empanda", "chocolat", "lazaña"];
const ingredientes = ["cebolla", "mandioca", "queso paraguay", "crema de leche", "coco rallado"];
// Comunes (por la ventana) y raras o inexistentes (por recetas_tags_publica, Fase 9).
const etiquetas = ["#vegetariano", "#salsa", "#pollo", "#postre", "#cocina-paraguaya", "#keto", "#limón",
  "#carga", "#k6", "#taginexistente"];
const nicksParciales = ["mar", "juan", "gonz", "ana_", "lopez", "sofia_r", "dav"];

const uno = (a) => a[Math.floor(Math.random() * a.length)];
const azar = () => Math.random();

const avisadas = {};
function revisar(r, nombre, esperado = 200) {
  const ok = check(r, { [`${nombre} ${esperado}`]: (x) => x.status === esperado });
  if (!ok && (avisadas[nombre] = (avisadas[nombre] ?? 0) + 1) <= 3) {
    console.warn(`${nombre}: ${String(r.status)} ${r.request.method} ${r.url} ${String(r.body).slice(0, 200)}`);
  }
  return ok;
}
const get = (url, nombre, sesion) =>
  http.get(url, { tags: { name: nombre }, ...(sesion ? { cookies: { sesion } } : {}) });
const enviar = (metodo, url, cuerpo, nombre, sesion) =>
  http.request(metodo, url, cuerpo === null ? null : JSON.stringify(cuerpo), {
    headers: cuerpo === null ? {} : JSON_HDR, tags: { name: nombre }, cookies: { sesion },
  });

function consulta() {
  const r = azar();
  if (r < 0.45) return uno(comunes);
  if (r < 0.6) return uno(raras);
  if (r < 0.7) return uno(tipeo);
  if (r < 0.8) return uno(ingredientes);
  return uno(etiquetas);
}

// Escenarios: tasa por segundo. Total ~150 req/s, ~15 % escrituras.
const duracion = __ENV.DURACION || "3m";
const escenario = (exec, rate, vus = 20) => ({
  executor: "constant-arrival-rate", rate, timeUnit: "1s", duration: duracion,
  preAllocatedVUs: vus, maxVUs: vus * 5, exec,
});
export const options = {
  scenarios: {
    buscar_recetas: escenario("buscarRecetas", 40, 40),
    detalle: escenario("detalle", 35, 30),
    mis_recetas: escenario("misRecetas", 15),
    perfil: escenario("perfil", 10),
    colecciones: escenario("colecciones", 10),
    usada_en: escenario("usadaEn", 5),
    buscar_usuarios: escenario("buscarUsuarios", 5),
    crear_editar: escenario("crearEditar", 10),
    copiar: escenario("copiar", 5),
    coleccionar: escenario("coleccionar", 5),
    visibilidad: escenario("visibilidad", 3),
    ingreso: escenario("ingreso", 2),
  },
  thresholds: Object.fromEntries([
    ...["buscar_recetas", "buscar_usuarios", "detalle", "detalle_escalado", "mis_recetas", "mis_recetas_cursor",
      "mis_recetas_q", "perfil", "perfil_recetas", "perfil_colecciones", "mis_colecciones", "coleccion",
      "coleccion_recetas", "usada_en", "crear_receta", "editar_receta", "copiar_receta", "agregar_a_coleccion",
      "quitar_de_coleccion", "visibilidad"].map((n) => [`http_req_duration{name:${n}}`, ["p(95)<150"]]),
    ["http_req_duration{name:ingreso}", ["p(95)<500"]],
    ["checks", ["rate>0.99"]],
  ]),
  summaryTrendStats: ["avg", "med", "p(95)", "p(99)", "max"],
};

function ingresar(nick, contrasena) {
  // Un cookie jar por ingreso: si no, se manda la cookie del anterior y el ingreso la cierra (Fase 1).
  const r = http.post(`${BASE}/auth/ingreso`, JSON.stringify({ nick, contrasena }),
    { headers: JSON_HDR, jar: new http.CookieJar(), tags: { name: "setup" } });
  const c = r.cookies.sesion;
  return c && c.length > 0 ? c[0].value : null;
}

// Lectores: usuarios del seed (lo que ya tienen). Escritores: cuentas k6_* nuevas en cada
// corrida (se aceptan en la base de carga), cada una con su colección.
export function setup() {
  const lectores = datos.nicks.slice(0, 10).map((n) => ingresar(n, datos.contrasena)).filter(Boolean);
  if (lectores.length === 0) throw new Error("no se pudo ingresar con ningún usuario del seed");
  const corrida = Date.now().toString(36);
  const escritores = [];
  for (let i = 0; i < 20; i++) {
    const nick = `k6_${corrida}_${String(i)}`;
    const r = http.post(`${BASE}/auth/registro`, JSON.stringify({ nick, contrasena: datos.contrasena }),
      { headers: JSON_HDR, jar: new http.CookieJar(), tags: { name: "setup" } });
    const sesion = r.cookies.sesion?.[0]?.value;
    if (r.status !== 201 || !sesion) throw new Error(`registro ${nick}: ${String(r.status)} ${String(r.body)}`);
    const c = enviar("POST", `${BASE}/colecciones`, { nombre: `Carga ${corrida} ${String(i)}` }, "setup", sesion);
    if (c.status !== 201) throw new Error(`colección: ${String(c.status)} ${String(c.body)}`);
    escritores.push({ sesion, coleccion: c.json("id") });
  }
  return { lectores, escritores };
}

// --- Lecturas ---------------------------------------------------------------

export function buscarRecetas() {
  const pagina = uno([1, 1, 1, 1, 2, 3]);
  revisar(get(`${BASE}/buscar/recetas?q=${encodeURIComponent(consulta())}&pagina=${String(pagina)}`, "buscar_recetas"), "buscar_recetas");
}

export function buscarUsuarios() {
  revisar(get(`${BASE}/buscar/usuarios?q=${uno(nicksParciales)}`, "buscar_usuarios"), "buscar_usuarios");
}

// Detalle de una receta pública: 70 % sin sesión, 30 % escalada a otras porciones.
export function detalle(data) {
  const sesion = azar() < 0.3 ? uno(data.lectores) : null;
  const id = azar() < 0.1 ? uno(ids.masUsadas) : uno(ids.publicas);
  if (azar() < 0.3) {
    revisar(get(`${BASE}/recetas/${id}?porciones=${String(uno([1, 2, 6, 8, 12]))}`, "detalle_escalado", sesion), "detalle_escalado");
  } else {
    revisar(get(`${BASE}/recetas/${id}`, "detalle", sesion), "detalle");
  }
}

// Mis recetas: primera página, la siguiente por cursor, o buscando.
export function misRecetas(data) {
  const sesion = uno(data.lectores);
  const r = azar();
  if (r < 0.4) {
    revisar(get(`${BASE}/mis/recetas`, "mis_recetas", sesion), "mis_recetas");
  } else if (r < 0.6) {
    const p1 = get(`${BASE}/mis/recetas?limite=20`, "mis_recetas", sesion);
    const cursor = p1.status === 200 ? p1.json("siguienteCursor") : null;
    if (cursor) revisar(get(`${BASE}/mis/recetas?limite=20&cursor=${encodeURIComponent(cursor)}`, "mis_recetas_cursor", sesion), "mis_recetas_cursor");
  } else {
    const q = encodeURIComponent(uno([...comunes, ...ingredientes]));
    revisar(get(`${BASE}/mis/recetas?q=${q}`, "mis_recetas_q", sesion), "mis_recetas_q");
  }
}

export function perfil() {
  const nick = uno(ids.nicks);
  const r = azar();
  if (r < 0.4) revisar(get(`${BASE}/usuarios/${nick}`, "perfil"), "perfil");
  else if (r < 0.8) revisar(get(`${BASE}/usuarios/${nick}/recetas`, "perfil_recetas"), "perfil_recetas");
  else revisar(get(`${BASE}/usuarios/${nick}/colecciones`, "perfil_colecciones"), "perfil_colecciones");
}

export function colecciones(data) {
  const r = azar();
  if (r < 0.3) {
    const receta = azar() < 0.5 ? `?receta=${uno(ids.publicas)}&limite=100` : "";
    revisar(get(`${BASE}/mis/colecciones${receta}`, "mis_colecciones", uno(data.lectores)), "mis_colecciones");
  } else if (r < 0.6) {
    revisar(get(`${BASE}/colecciones/${uno(ids.colecciones)}`, "coleccion"), "coleccion");
  } else {
    revisar(get(`${BASE}/colecciones/${uno(ids.colecciones)}/recetas`, "coleccion_recetas"), "coleccion_recetas");
  }
}

// "Usada en": 30 % la receta base más usada (decenas de miles de referencias).
export function usadaEn() {
  const id = azar() < 0.3 ? ids.masUsadas[0] : uno(ids.masUsadas);
  revisar(get(`${BASE}/recetas/${id}/usada-en`, "usada_en"), "usada_en");
}

// --- Escrituras -------------------------------------------------------------

function recetaNueva(n) {
  return {
    nombre: `Receta de carga ${String(n)}`, porcionesBase: uno([2, 4, 6]),
    ingredientes: [
      { nombre: "Harina", cantidad: 500, unidad: "g", nota: null },
      { nombre: "Huevos", cantidad: 3, unidad: null, nota: null },
      { nombre: "Leche", cantidad: 250, unidad: "ml", nota: `ver [[${uno(ids.publicas)}|la base]]` },
    ],
    pasos: [{ texto: "Mezclar todo." }, { texto: "Hornear 30 minutos." }],
    observaciones: [], fotos: [], tags: [uno(["carga", "torta", "salsa", "postre"]), "k6"],
  };
}

// Crea una receta y la edita con su version (R13).
export function crearEditar(data) {
  const w = uno(data.escritores);
  const c = enviar("POST", `${BASE}/recetas`, recetaNueva(__ITER), "crear_receta", w.sesion);
  if (!revisar(c, "crear_receta", 201)) return;
  const editada = { ...recetaNueva(__ITER), nombre: `Receta de carga editada ${String(__ITER)}`, version: c.json("version") };
  revisar(enviar("PUT", `${BASE}/recetas/${c.json("id")}`, editada, "editar_receta", w.sesion), "editar_receta");
}

export function copiar(data) {
  const w = uno(data.escritores);
  revisar(enviar("POST", `${BASE}/recetas/${uno(ids.publicas)}/copias`, null, "copiar_receta", w.sesion), "copiar_receta", 201);
}

// Agrega una pública a la colección del escritor y la quita (la colección no crece).
export function coleccionar(data) {
  const w = uno(data.escritores);
  const receta = uno(ids.publicas);
  const a = enviar("POST", `${BASE}/colecciones/${w.coleccion}/recetas`, { recetaId: receta }, "agregar_a_coleccion", w.sesion);
  if (!check(a, { "agregar_a_coleccion 201/200": (x) => x.status === 201 || x.status === 200 })) {
    revisar(a, "agregar_a_coleccion", 201);
    return;
  }
  revisar(enviar("DELETE", `${BASE}/colecciones/${w.coleccion}/recetas/${receta}`, null, "quitar_de_coleccion", w.sesion), "quitar_de_coleccion", 204);
}

// Cada VU alterna la visibilidad de una receta propia (la crea la primera vez): con una
// receta por VU no hay 409 entre VUs.
let propia = null;
export function visibilidad(data) {
  if (propia === null) {
    const w = data.escritores[__VU % data.escritores.length];
    const c = enviar("POST", `${BASE}/recetas`, recetaNueva(__VU), "setup", w.sesion);
    if (c.status !== 201) return;
    propia = { id: c.json("id"), version: c.json("version"), publica: false, sesion: w.sesion };
  }
  const v = propia.publica ? "privada" : "publica";
  const r = enviar("PUT", `${BASE}/recetas/${propia.id}/visibilidad`, { visibilidad: v, version: propia.version }, "visibilidad", propia.sesion);
  if (revisar(r, "visibilidad")) {
    propia.version = r.json("version");
    propia.publica = !propia.publica;
  }
}

// Ingreso real (argon2id). Sin cookie: no cierra ninguna sesión de los lectores.
export function ingreso() {
  const r = http.post(`${BASE}/auth/ingreso`, JSON.stringify({ nick: uno(datos.nicks), contrasena: datos.contrasena }),
    { headers: JSON_HDR, jar: new http.CookieJar(), tags: { name: "ingreso" } });
  revisar(r, "ingreso");
}
