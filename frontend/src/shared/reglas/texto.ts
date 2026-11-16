/**
 * Largo en code points, igual que `utf8.RuneCountInString` en Go: así front y
 * back cuentan lo mismo ("ñ" vale 1, no 2 como con `.length` en algunos casos).
 */
export function largoEnCaracteres(s: string): number {
  // El iterador de strings recorre code points (no unidades UTF-16 ni grafemas).
  return Array.from(s).length;
}
