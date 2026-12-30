// How equal parts of a picture stand (E-1760).
/** How many of `n` equal squares stand in a row: whole rows where the number allows it, about as wide as high. */
export function across(n: number): number {
  const root = Math.sqrt(n);
  for (let d = Math.ceil(root); d <= root * 2; d++) if (n % d === 0) return d;
  return Math.ceil(root);
}
