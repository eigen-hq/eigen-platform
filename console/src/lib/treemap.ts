// Sizes as areas (E-552): the squarified treemap, rows of rectangles that
// stay close to squares, largest first. Pure; the picture draws the boxes.

export type Box<K> = { key: K; x: number; y: number; w: number; h: number };

/** Lays the values out in a w by h rectangle; a value of 0 or less gets no box. */
export function treemap<K>(items: { key: K; value: number }[], W: number, H: number): Box<K>[] {
  const list = items.filter((i) => i.value > 0).sort((a, b) => b.value - a.value);
  const total = list.reduce((s, i) => s + i.value, 0);
  if (!total) return [];
  const scale = (W * H) / total;
  const out: Box<K>[] = [];
  let x = 0, y = 0, w = W, h = H;
  let row: { key: K; a: number }[] = [];
  // How far the worst box of a row strays from a square, laid along side.
  const worst = (r: { a: number }[], side: number) => {
    if (!r.length) return Infinity;
    const s = r.reduce((q, i) => q + i.a, 0), mx = Math.max(...r.map((i) => i.a)), mn = Math.min(...r.map((i) => i.a));
    return Math.max((side * side * mx) / (s * s), (s * s) / (side * side * mn));
  };
  const lay = (r: { key: K; a: number }[]) => {
    const s = r.reduce((q, i) => q + i.a, 0);
    if (w >= h) {
      const cw = s / h;
      let cy = y;
      for (const i of r) (out.push({ key: i.key, x, y: cy, w: cw, h: i.a / cw }), (cy += i.a / cw));
      x += cw;
      w -= cw;
    } else {
      const ch = s / w;
      let cx = x;
      for (const i of r) (out.push({ key: i.key, x: cx, y, w: i.a / ch, h: ch }), (cx += i.a / ch));
      y += ch;
      h -= ch;
    }
  };
  for (const i of list) {
    const it = { key: i.key, a: i.value * scale };
    const side = Math.min(w, h);
    if (!row.length || worst([...row, it], side) <= worst(row, side)) row.push(it);
    else {
      lay(row);
      row = [it];
    }
  }
  if (row.length) lay(row);
  return out;
}
