import { createBrowserRouter, type RouteObject } from "react-router";

import { PaginaIngreso } from "../features/auth/PaginaIngreso";
import { PaginaRegistro } from "../features/auth/PaginaRegistro";
import { RutaProtegida, RutaSoloInvitados } from "../features/auth/Rutas";
import { PaginaInicio } from "../features/salud/PaginaInicio";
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
        children: [{ index: true, element: <PaginaInicio /> }],
      },
      { path: "*", element: <PaginaNoEncontrada /> },
    ],
  },
];

export const router = createBrowserRouter(rutas);
