// Where the bubbles in a vessel float (E-587): each as large as its share
// of the liquid, apart from each other and from the words. Pure.

export type Body = { key: string; size: number; /** It lies on the ground. */ sunk?: boolean };
export type Place = { key: string; /** The bubble's radius. */ r: number; /** Its name stands in it, under it, or only on hover. */ name: "in" | "under" | ""; /** Its middle, and half of what it takes with its name. */ x: number; y: number; hw: number; hh: number };
type Rect = { x0: number; y0: number; x1: number; y1: number };

// What a name under its bubble takes, and how far it stays from the walls. On
// the ground it has room to grow, or the ground and the walls cut it (WCAG 1.4.12).
const NAME = { high: 32, wall: 50 }, SUNK = { high: 36, wall: 54 }, WIDE = 46, GAP = 8;

/** Places the bodies in a vessel w wide and h high, filled up to level with used; keep holds the words they leave free, text says how much larger than usual the person's letters are. */
export function float(bodies: Body[], used: number, w: number, h: number, level: number, keep: Rect[] = [], text = 1): Place[] {
  const list = bodies.filter((b) => b.size > 0).sort((a, b) => b.size - a.size);
  if (!list.length || !used || w <= 0) return [];
  const sunk = new Set(list.filter((b) => b.sunk).map((b) => b.key));
  // A share of the liquid's area; all shrink or grow together where that does not fit, or is too small for a logo.
  const fair = (b: Body) => Math.sqrt((b.size / used) * ((w * level) / Math.PI)), most = fair(list[0]!), filled = list.reduce((s, b) => s + b.size, 0) / used;
  const k = Math.max(Math.min(1, Math.sqrt(0.45 / filled), Math.max(28, (level - 20) / 2) / most, (w * 0.3) / most), 26 / most);
  let radii = list.map((b) => Math.max(13, fair(b) * k));
  const from = w > 620 ? Math.max(0, ...keep.map((r) => r.x1)) : 0;
  let top = h - level;
  const clamp = (p: Place) => {
    const wall = Math.max(p.hw + 4, p.name === "under" ? (sunk.has(p.key) ? SUNK : NAME).wall * text : 0);
    p.x = Math.max(wall, Math.min(w - wall, p.x));
    p.y = Math.min(h - p.hh - 6, Math.max(top + p.hh + 8, p.y));
  };
  // Lays them out with the first n named, and says whether all lie apart; each start is another wave, every second one in the other order.
  const lay = (n: number, start: number): { out: Place[]; apart: boolean } => {
    const out = list.map((b, i): Place => {
      const r = radii[i]!, name = r >= 44 * text ? "in" : i < n ? "under" : "", own = b.sunk ? SUNK : NAME;
      return { key: b.key, r, name, x: 0, y: 0, hw: name === "under" ? Math.max(r, WIDE * text) : r, hh: name === "under" ? r + (own.high * text) / 2 : r };
    });
    // More than the liquid holds: no need to try.
    if (n && out.reduce((s, p) => s + 4 * p.hw * p.hh, 0) > w * Math.max(level, 80) * 0.85) return { out, apart: false };
    // The largest in the middle, the others to its left and right, in a loose wave.
    const row = out.reduce<Place[]>((q, p, i) => ((i + start) % 2 ? [...q, p] : [p, ...q]), []), air = Math.max(GAP, (w - from - row.reduce((s, p) => s + 2 * p.hw, 0)) / (row.length + 1));
    let x = from;
    row.forEach((p, i) => {
      x += air + p.hw;
      p.x = ((x - from) % (w - from)) + from;
      x += p.hw;
      p.y = sunk.has(p.key) ? h : top + level * (0.5 + (w > 620 ? 0.2 : 0.4) * Math.sin(i * 2.4 + 1 + start * 1.9));
      clamp(p);
    });
    let apart = false;
    for (let turn = 0; turn < 160 && !apart; turn++) {
      apart = true;
      for (const [i, p] of row.entries()) {
        for (const q of row.slice(i + 1)) {
          const dx = q.x - p.x || 0.1, dy = q.y - p.y || 0.1, ox = p.hw + q.hw + GAP - Math.abs(dx), oy = p.hh + q.hh + GAP - Math.abs(dy);
          if (ox <= 0.5 || oy <= 0.5) continue;
          apart = false;
          if (ox < oy) (p.x -= (Math.sign(dx) * ox) / 2), (q.x += (Math.sign(dx) * ox) / 2);
          else (p.y -= (Math.sign(dy) * oy) / 2), (q.y += (Math.sign(dy) * oy) / 2);
        }
        for (const k of keep) {
          const right = k.x1 + GAP - (p.x - p.hw), up = p.y + p.hh + GAP - k.y0, down = k.y1 + GAP - (p.y - p.hh);
          if (right <= 0.5 || up <= 0.5 || down <= 0.5) continue;
          apart = false;
          // Out at the right, or over or under the words: whichever is nearer and has room.
          const ground = k.y0 > h / 2, over = ground ? -up : down, fits = ground ? p.y - up >= top + p.hh + 8 : p.y + down <= h - p.hh - 6;
          if (right < Math.abs(over) || !fits) p.x += right;
          else p.y += over;
        }
        clamp(p);
      }
    }
    return { out, apart };
  };
  // The larger ones keep their name under them, as many as there is room for.
  const starts = list.length > 12 ? 2 : 10;
  for (let n = list.length; n > 0; n -= Math.ceil(n / 8))
    for (let start = 0; start < starts; start++) {
      const { out, apart } = lay(n, start);
      if (apart) return out;
    }
  // No room even without names, as on a phone: smaller, and out of a shallow liquid, until each can be pressed.
  for (let turn = 0; turn < 12; turn++) {
    for (let start = 0; start < 2; start++) {
      const { out, apart } = lay(0, start);
      if (apart) return out;
    }
    radii = radii.map((r) => Math.max(13, r * 0.88));
    if (turn > 5) top = Math.max(0, top - 24);
  }
  return lay(0, 0).out;
}
