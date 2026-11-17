import { createBrowserRouter, type RouteObject } from "react-router";

import { PaginaIngreso } from "../features/auth/PaginaIngreso";
import { PaginaRegistro } from "../features/auth/PaginaRegistro";
import { PaginaExplorar } from "../features/busqueda/PaginaExplorar";
import { PaginaTag } from "../features/busqueda/PaginaTag";
import { RutaProtegida, RutaSoloInvitados } from "../features/auth/Rutas";
import { PaginaColeccion } from "../features/colecciones/PaginaColeccion";
import { PaginaMisColecciones } from "../features/colecciones/PaginaMisColecciones";
import { PaginaCuenta, PaginaCuentaEliminada } from "../features/cuenta/PaginaCuenta";
import { PaginaPerfil } from "../features/perfil/PaginaPerfil";
import { PaginaEditarReceta } from "../features/recetas/PaginaEditarReceta";
import { PaginaMisRecetas } from "../features/recetas/PaginaMisRecetas";
import { PaginaNuevaReceta } from "../features/recetas/PaginaNuevaReceta";
import { PaginaReceta } from "../features/recetas/PaginaReceta";
import { Layout } from "./Layout";
import { PaginaNoEncontrada } from "./PaginaNoEncontrada";

export const rutas: RouteObject[] = [
  {
    element: <Layout />,
    children: [
      {
        element: <RutaSoloInvitados />,
        children: [
          { path: "ingresar", element: <PaginaIngreso /> },
          { path: "registro", element: <PaginaRegistro /> },
        ],
      },
      {
        element: <RutaProtegida />,
        children: [
          { index: true, element: <PaginaMisRecetas /> },
          { path: "recetas/nueva", element: <PaginaNuevaReceta /> },
          { path: "recetas/:id/editar", element: <PaginaEditarReceta /> },
          { path: "colecciones", element: <PaginaMisColecciones /> },
          { path: "cuenta", element: <PaginaCuenta /> },
        ],
      },
      // Pública: a donde lleva eliminar la cuenta (ya no hay sesión).
      { path: "cuenta/eliminada", element: <PaginaCuentaEliminada /> },
      // Pública: una receta pública se puede ver sin sesión (la API decide).
      { path: "recetas/:id", element: <PaginaReceta /> },
      // Públicas: la búsqueda no pide sesión (con sesión, /tags/:tag muestra también las propias).
      { path: "explorar", element: <PaginaExplorar /> },
      { path: "tags/:tag", element: <PaginaTag /> },
      // Pública: una colección pública se ve sin sesión (la API decide; privada ajena → 404).
      { path: "colecciones/:id", element: <PaginaColeccion /> },
      // Perfil público /@nick. React Router no admite "@:nick" (el parámetro ocupa todo el
      // segmento): PaginaPerfil exige que empiece con '@'. Las rutas fijas tienen prioridad.
      { path: ":arroba", element: <PaginaPerfil /> },
      { path: "*", element: <PaginaNoEncontrada /> },
    ],
  },
];

export const router = createBrowserRouter(rutas);
