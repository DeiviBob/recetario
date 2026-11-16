import type { paths } from "../../api/schema.gen";

/** Tamaños servibles de una foto (del contrato: miniatura 320, pantalla 1280). */
export type TamanoMedia = paths["/media/{id}/{tamano}"]["get"]["parameters"]["path"]["tamano"];

/** URL de una versión de una foto. El backend verifica la visibilidad (R9). */
export function urlMedia(mediaId: string, tamano: TamanoMedia): string {
  return `/api/v1/media/${mediaId}/${tamano}`;
}
