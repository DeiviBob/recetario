import { createBrowserRouter, type RouteObject } from "react-router";

import { PaginaIngreso } from "../features/auth/PaginaIngreso";
import { PaginaRegistro } from "../features/auth/PaginaRegistro";
import { PaginaExplorar } from "../features/busqueda/PaginaExplorar";
import { PaginaTag } from "../features/busqueda/PaginaTag";
import { RutaProtegida, RutaSoloInvitados } from "../features/auth/Rutas";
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
        ],
      },
      // Pública: una receta pública se puede ver sin sesión (la API decide).
      { path: "recetas/:id", element: <PaginaReceta /> },
      // Públicas: la búsqueda no pide sesión (con sesión, /tags/:tag muestra también las propias).
      { path: "explorar", element: <PaginaExplorar /> },
      { path: "tags/:tag", element: <PaginaTag /> },
      { path: "*", element: <PaginaNoEncontrada /> },
    ],
  },
];

export const router = createBrowserRouter(rutas);
