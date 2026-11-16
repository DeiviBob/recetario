import { createBrowserRouter } from "react-router";

import { PaginaInicio } from "../features/salud/PaginaInicio";
import { Layout } from "./Layout";
import { PaginaNoEncontrada } from "./PaginaNoEncontrada";

export const router = createBrowserRouter([
  {
    element: <Layout />,
    children: [
      { index: true, element: <PaginaInicio /> },
      { path: "*", element: <PaginaNoEncontrada /> },
    ],
  },
]);
