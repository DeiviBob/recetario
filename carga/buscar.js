// Prueba de carga de la búsqueda (Fase 5, ARQUITECTURA §6): p95 < 150 ms por endpoint
// con 100k usuarios y ~2M recetas (make carga). La corre carga/correr.sh.
import http from "k6/http";
import { check } from "k6";

const BASE = __ENV.BASE;
const datos = JSON.parse(open("/carga/datos.json"));

// Peor caso del nivel 3: palabras que están en los nombres de decenas de miles de
// recetas públicas (salsa, pollo, torta), solas, como prefijo y con otra palabra.
const comunes = ["salsa", "pollo", "torta", "pol", "sal", "tor", "salsa de tomate", "torta de chocolate",
  "pollo al horno", "tarta", "empanadas", "guiso"];
const raras = ["chipa guasu", "mbeju", "vori vori", "kiveve", "carbonada", "pastel mandio", "chupin"];
const tipeo = ["tomte", "polo", "empanda", "chocolat", "lazaña"];
const ingredientes = ["cebolla", "mandioca", "queso paraguay", "crema de leche", "coco rallado"];
const etiquetas = ["#vegetariano", "#salsa", "#pollo", "#postre", "#cocina-paraguaya", "#keto", "#limón"];
const nicks = ["mar", "juan", "gonz", "ana_", "lopez", "sofia_r", "dav"];

const uno = (a) => a[Math.floor(Math.random() * a.length)];

// Las respuestas que no son 200 se muestran (las primeras de cada ruta) para entender un check fallido.
const avisadas = {};
function revisar(r, nombre) {
  const ok = check(r, { "200": (x) => x.status === 200 });
  if (!ok && (avisadas[nombre] = (avisadas[nombre] ?? 0) + 1) <= 3) {
    console.warn(`${nombre}: ${String(r.status)} ${r.url} ${String(r.body).slice(0, 200)}`);
  }
}
function consulta() {
  const r = Math.random();
  if (r < 0.45) return uno(comunes);
  if (r < 0.6) return uno(raras);
  if (r < 0.7) return uno(tipeo);
  if (r < 0.8) return uno(ingredientes);
  return uno(etiquetas);
}
const pagina = () => [1, 1, 1, 1, 2, 3][Math.floor(Math.random() * 6)];

const umbral = ["p(95)<150"];
// DURACION permite una corrida corta para diagnosticar (por defecto, 2 minutos).
const duracion = __ENV.DURACION || "2m";
export const options = {
  scenarios: {
    buscar_recetas: { executor: "constant-arrival-rate", rate: 70, timeUnit: "1s", duration: duracion,
      preAllocatedVUs: 50, maxVUs: 200, exec: "buscarRecetas" },
    buscar_usuarios: { executor: "constant-arrival-rate", rate: 15, timeUnit: "1s", duration: duracion,
      preAllocatedVUs: 10, maxVUs: 50, exec: "buscarUsuarios" },
    mis_recetas: { executor: "constant-arrival-rate", rate: 15, timeUnit: "1s", duration: duracion,
      preAllocatedVUs: 10, maxVUs: 50, exec: "misRecetas" },
  },
  thresholds: {
    "http_req_duration{scenario:buscar_recetas}": umbral,
    "http_req_duration{scenario:buscar_usuarios}": umbral,
    "http_req_duration{scenario:mis_recetas}": umbral,
    "checks": ["rate>0.99"],
  },
};

// Ingresa con algunos usuarios del seed (todos comparten la contraseña) y guarda las cookies.
export function setup() {
  const sesiones = [];
  for (const nick of datos.nicks.slice(0, 10)) {
    // Un cookie jar por ingreso: si no, cada ingreso manda la cookie del anterior y
    // (Fase 1) el ingreso cierra la sesión previa: quedaría viva solo la última.
    const r = http.post(`${BASE}/auth/ingreso`, JSON.stringify({ nick, contrasena: datos.contrasena }),
      { headers: { "Content-Type": "application/json" }, jar: new http.CookieJar() });
    const c = r.cookies.sesion;
    if (c && c.length > 0) sesiones.push(c[0].value);
  }
  if (sesiones.length === 0) throw new Error("no se pudo ingresar con ningún usuario del seed");
  return { sesiones };
}

export function buscarRecetas() {
  const q = encodeURIComponent(consulta());
  const r = http.get(`${BASE}/buscar/recetas?q=${q}&pagina=${pagina()}`, { tags: { name: "buscar_recetas" } });
  revisar(r, "buscar_recetas");
}

export function buscarUsuarios() {
  const r = http.get(`${BASE}/buscar/usuarios?q=${uno(nicks)}`, { tags: { name: "buscar_usuarios" } });
  revisar(r, "buscar_usuarios");
}

export function misRecetas(data) {
  const q = encodeURIComponent(uno([...comunes, ...ingredientes]));
  const r = http.get(`${BASE}/mis/recetas?q=${q}`, {
    tags: { name: "mis_recetas" }, cookies: { sesion: uno(data.sesiones) },
  });
  revisar(r, "mis_recetas");
}
