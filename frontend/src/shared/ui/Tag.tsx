import { Link } from "react-router";

import { mostrarTag } from "../reglas/tags";

/** Un tag tocable: abre /tags/:tag (mis recetas y públicas con ese tag). */
export function Tag({ tag }: { tag: string }) {
  return (
    <Link to={`/tags/${encodeURIComponent(tag)}`}
      className="rounded-full bg-orange-100 px-3 py-0.5 text-sm text-orange-900 hover:bg-orange-200">
      {mostrarTag(tag)}
    </Link>
  );
}

/** Lista de tags tocables (no va dentro de otro enlace). */
export function ListaTags({ tags }: { tags: readonly string[] }) {
  if (tags.length === 0) return null;
  return (
    <ul aria-label="Tags" className="flex flex-wrap gap-2">
      {tags.map((t) => (
        <li key={t}>
          <Tag tag={t} />
        </li>
      ))}
    </ul>
  );
}
