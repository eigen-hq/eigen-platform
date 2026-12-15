/** ds/page/Tech keys its rows by label: a label seen before gets a number, so two alike never collide. */
export function distinct(cells: [string, string][]): [string, string][] {
  const seen = new Map<string, number>();
  return cells.map(([l, v]) => {
    const n = (seen.get(l) ?? 0) + 1;
    seen.set(l, n);
    return [n > 1 ? `${l} (${n})` : l, v];
  });
}
