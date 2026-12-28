// The pictures over the pages of the side bar, one each: not the thing a page is
// about but one idea of it, told by simple shapes repeated, in the manner of
// Eigen Office's own (its scripts/cover-pages.ts, the same makers and license).
// Quiet: a few tones of the hour's sky and of the page's own hue, no loud inks,
// no words, no logo.
//
// What a picture is about stands in its middle, which is all a phone shows of it
// (about 450 of the 1800), and in its upper half: below, the head runs out.
export const SIZE = { width: 1800, height: 225 };
const { width: W, height: H } = SIZE;
const MIDDLE = W / 2;

export const PARTS = ["dawn", "morning", "noon", "afternoon", "evening", "night"] as const;
export type Part = (typeof PARTS)[number];
export type Tone = "light" | "dark";

/** A colour as OKLCH: how light, how strong, which hue. Between two of them nothing greys. */
type Ink = [light: number, chroma: number, hue: number];

const hueTo = (from: number, to: number, t: number) => (from + (((((to - from) % 360) + 540) % 360) - 180) * t + 360) % 360;
const mix = (a: Ink, b: Ink, t: number): Ink => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, hueTo(a[2], b[2], t)];
const css = ([l, c, h]: Ink, alpha = 1) => `oklch(${l.toFixed(3)} ${Math.max(0, c).toFixed(3)} ${((h + 360) % 360).toFixed(1)}${alpha < 1 ? ` / ${alpha.toFixed(2)}` : ""})`;
const count = <T>(n: number, of: (i: number) => T) => Array.from({ length: n }, (_, i) => of(i));
const clamp = (t: number) => Math.min(1, Math.max(0, t));
/** The same numbers every time (mulberry32). */
const seeded = (seed: number) => () => {
  seed = (seed + 0x6d2b79f5) >>> 0;
  let t = seed;
  t = Math.imul(t ^ (t >>> 15), t | 1);
  t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
};
/** Slow hills and valleys from 0 to 1 over the picture, never the same twice. */
const hills = (x: number, y: number, seed = 0) =>
  clamp(0.5 + 0.28 * Math.sin(x / 173 + y / 71 + seed) + 0.2 * Math.sin(x / 97 - y / 43 + seed * 2.3) + 0.14 * Math.sin(x / 41 + y / 29 + seed * 5.1));

/** The sky of each hour from the left to the right. Noon has none: there a picture stands on its page's own paper. */
const SKIES: Record<Part, Record<Tone, [Ink, Ink]> | undefined> = {
  dawn: { light: [[0.89, 0.055, 295], [0.91, 0.05, 40]], dark: [[0.26, 0.09, 285], [0.32, 0.09, 5]] },
  morning: { light: [[0.92, 0.045, 215], [0.95, 0.035, 160]], dark: [[0.33, 0.07, 230], [0.28, 0.05, 190]] },
  noon: undefined,
  afternoon: { light: [[0.95, 0.06, 95], [0.9, 0.09, 82]], dark: [[0.27, 0.06, 65], [0.35, 0.07, 72]] },
  evening: { light: [[0.85, 0.08, 335], [0.85, 0.1, 50]], dark: [[0.26, 0.1, 325], [0.36, 0.1, 38]] },
  night: { light: [[0.83, 0.07, 275], [0.86, 0.06, 300]], dark: [[0.18, 0.08, 272], [0.24, 0.12, 280]] },
};

/** What a picture draws with at its hour. */
type Light = {
  /** A tone at a place, from the sky (0) to as strong as it gets (1), its hue turned along with it. */
  tone: (x: number, t: number, turn?: number) => Ink;
  /** The thin edge of a shape of this colour. */
  edge: (ink: Ink) => string;
  /** The one thing that stands out. */
  bright: string;
};

/** What stands out lies above the rest (the filter of the page below). */
const FALL = ' filter="url(#fall)"';
const box = (x: number, y: number, w: number, h: number, r: number, fill: string, stroke: string, more = "") =>
  `<rect x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${w.toFixed(1)}" height="${h.toFixed(1)}" rx="${r}" fill="${fill}" stroke="${stroke}"${more}/>`;
/** A fill that follows the sky along the whole picture. */
const across = (id: string, of: (x: number) => Ink) =>
  `<linearGradient id="${id}" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="${W}" y2="0">${count(13, (i) => `<stop offset="${(i / 12).toFixed(3)}" stop-color="${css(of((i / 12) * W))}"/>`).join("")}</linearGradient>`;

/** Needs you: all of it runs by itself, and one waits for a person. */
function stream({ tone, edge, bright }: Light) {
  const rand = seeded(14), pitch = 33, high = 23, [mine, wide] = [MIDDLE - 34, 68];
  const flow = (x: number, row: number) => 62 + (row - 3) * pitch + 13 * Math.sin(x / 210 + 0.4) + 7 * Math.sin(x / 88 + row * 0.22);
  const bar = (x: number, long: number, row: number, stroke: string, thick: number, more = "") => {
    const line = count(Math.ceil(long / 6) + 1, (k) => Math.min(x + k * 6, x + long)).map((at, k) => `${k ? "L" : "M"}${at.toFixed(1)} ${flow(at, row).toFixed(1)}`);
    return `<path d="${line.join("")}" stroke="${stroke}" stroke-width="${thick}"${more}/>`;
  };
  const all = count(10, (row) => {
    const some = (x: number, long: number) => {
      const ink = tone(x, 0.08 + 0.9 * hills(x + long / 2, row * 64, 5.2) ** 1.4, -34);
      return bar(x, long, row, edge(ink), high) + bar(x, long, row, css(ink), high - 1.6);
    };
    const length = () => 6 + rand() ** 1.5 * 170, gap = high + 8;
    // From the middle out to both sides, so the one that waits has its place.
    const start = row === 3 ? mine : mine - rand() * 90;
    let out = "", right = row === 3 ? mine + wide + gap : start, left = start;
    while (right < W + 40) {
      const long = length();
      out += some(right, long);
      right += long + gap;
    }
    while (left > -60) {
      const long = length();
      left -= long + gap;
      out += some(left, long);
    }
    return out;
  });
  return `<g fill="none" stroke-linecap="round">${all.join("")}${bar(mine, wide, 3, bright, high + 5, FALL)}</g>`;
}

/** My apps: tile by tile, some a little more in use than others. */
function tiles({ tone, edge }: Light) {
  const pitch = 60;
  return count(4, (row) =>
    count(31, (column) => {
      const x = MIDDLE + (column - 15) * pitch, y = 26 + row * pitch;
      const ink = tone(x, 0.08 + 0.92 * hills(x, y * 1.6, 1.2) ** 1.6, 38);
      return box(x - 25, y - 25, 50, 50, 13, css(ink), edge(ink));
    }).join(""),
  ).join("");
}

/** Catalog: all kinds of things to pick from, no two alike side by side. */
function kinds({ tone, edge }: Light) {
  const rand = seeded(8), pitch = 74, g = pitch / 2 - 2;
  let above: number[] = [];
  return count(4, (row) => {
    const here: number[] = [];
    const drawn = count(27, (column) => {
      const x = MIDDLE + (column - 13) * pitch, y = 28 + row * pitch;
      const t = 0.1 + 0.85 * hills(x * 1.3, y * 1.7, 6.1) ** 1.2;
      const [strong, faint] = [tone(x, t, rand() < 0.4 ? -42 : 44), tone(x, t * 0.35)].map((ink) => ` fill="${css(ink)}" stroke="${edge(ink)}"`) as [string, string];
      const all = [
        `<circle r="${g}"${strong}/>`,
        `<path d="M${-g} ${g}V${-g}A${2 * g} ${2 * g} 0 0 1 ${g} ${g}Z"${strong}/>`,
        `<path d="M${-g} ${-g}H0A${g} ${g} 0 0 1 ${g} 0V${g}H0A${g} ${g} 0 0 1 ${-g} 0Z"${strong}/>`,
        `<path d="M${-g} -1A${g} ${g} 0 0 1 ${g} -1Z"${strong}/><path d="M${-g} ${g}A${g} ${g} 0 0 1 ${g} ${g}Z"${faint}/>`,
        `<rect x="${-g}" y="${-g}" width="${2 * g}" height="${2 * g}" rx="17"${strong}/><circle r="${g / 2}"${faint}/>`,
        `<circle r="${g}"${strong}/><circle r="${g * 0.45}"${faint}/>`,
        count(4, (i) => `<circle cx="${g / 2 + 0.5}" cy="${g / 2 + 0.5}" r="${g / 2 - 0.5}" transform="rotate(${i * 90})"${i % 2 ? faint : strong}/>`).join(""),
        `<rect x="${-g}" y="${-g}" width="${2 * g}" height="${g - 1}" rx="${g / 2}"${strong}/><rect x="${-g}" y="1" width="${2 * g}" height="${g - 1}" rx="${g / 2}"${faint}/>`,
      ];
      let kind = Math.floor(rand() * all.length);
      while (kind === here[column - 1] || kind === above[column]) kind = (kind + 1) % all.length;
      here[column] = kind;
      return `<g transform="translate(${x} ${y}) rotate(${Math.floor(rand() * 4) * 90})">${all[kind]}</g>`;
    }).join("");
    above = here;
    return drawn;
  }).join("");
}

/** Organization: circles of people, each part of the next. */
function circles({ tone, edge }: Light) {
  return count(33, (i) => {
    const x = MIDDLE + (i - 16) * 60;
    const r = 58 + 26 * Math.sin(i * 0.9) + 10 * Math.sin(i * 2.3);
    const y = 74 + 34 * Math.sin(i * 1.7 + 0.6);
    const ink = tone(x, 0.75 + 0.25 * Math.sin(i * 1.3), i % 2 ? 30 : -30);
    return `<circle cx="${x}" cy="${y.toFixed(1)}" r="${r.toFixed(1)}" fill="${css(ink, 0.36)}" stroke="${edge(ink)}" stroke-width="1.2"/>`;
  }).join("");
}

/** Domains and addresses: from one place to the next, near and far. */
function arcs({ tone, edge }: Light) {
  const floor = 176;
  const hop = (middle: number, span: number, high: number, lines: number, strong: number, turn: number) =>
    count(lines, (k) => {
      const near = 1 - k / lines;
      const ink = tone(middle, strong * (0.25 + 0.75 * (1 - near)), turn);
      return `<path d="M${middle - (span / 2) * near} ${floor}A${(span / 2) * near} ${high * near} 0 0 1 ${middle + (span / 2) * near} ${floor}" fill="${css(ink)}" stroke="${edge(ink)}"/>`;
    }).join("");
  return count(5, (i) => hop(MIDDLE + (i - 2) * 440, 640, 168, 11, 0.6, -24)).join("") + count(8, (i) => hop(MIDDLE + (i - 3.5) * 220, 200, 104, 7, 1, 30)).join("");
}

/** AI: everything turns to what is asked. */
function attention({ tone, edge }: Light) {
  const pitch = 32, eye = 68;
  return count(8, (row) =>
    count(59, (column) => {
      const x = MIDDLE + (column - 29) * pitch, y = 4 + row * pitch;
      const far = Math.hypot(x - MIDDLE, (y - eye) * 1.5);
      if (far < 12) return "";
      const angle = (Math.atan2(y - eye, x - MIDDLE) * 180) / Math.PI + 62 * Math.exp(-far / 420) + 16 * Math.sin(far / 120);
      const wave = 0.5 + 0.5 * Math.cos(far / 62);
      const t = clamp((0.3 + 0.7 * wave) * (0.6 + 0.6 * Math.exp(-far / 480)));
      const ink = tone(x, 0.1 + t, 26);
      const long = 15 + 13 * t;
      return box(x - long / 2, y - 4.5, long, 9, 4.5, css(ink), edge(ink), ` stroke-width=".5" transform="rotate(${angle.toFixed(1)} ${x} ${y})"`);
    }).join(""),
  ).join("");
}

/** Machines: towers side by side, as high as what they carry. */
function towers({ tone, edge }: Light) {
  const a = 44, dx = a * Math.cos(Math.PI / 6), dy = a / 2;
  const all: { depth: number; drawn: string }[] = [];
  for (let line = -1; line < 12; line++)
    for (let column = -1; column < 26; column++) {
      const x = MIDDLE + (column - 12) * 2 * dx + (line % 2 ? dx : 0), foot = 40 + line * dy;
      const high = 6 + 78 * hills(x * 1.9, line * 58, 3.1) ** 1.7;
      const y = foot - high + 26;
      const t = 0.1 + 0.55 * (high / 84);
      const face = (points: [number, number][], ink: Ink) => `<polygon points="${points.map(([px, py]) => `${(x + px).toFixed(1)},${(y + py).toFixed(1)}`).join(" ")}" fill="${css(ink)}" stroke="${edge(ink)}" stroke-width=".7"/>`;
      const down = 260;
      all.push({
        depth: line,
        drawn:
          face([[-dx, 0], [0, dy], [0, dy + down], [-dx, down]], tone(x, t + 0.12, 16)) +
          face([[dx, 0], [0, dy], [0, dy + down], [dx, down]], tone(x, t + 0.38, 26)) +
          face([[0, -dy], [dx, 0], [0, dy], [-dx, 0]], tone(x, t * 0.55, -14)),
      });
    }
  return all.sort((p, q) => p.depth - q.depth).map((p) => p.drawn).join("");
}

/** Backups: day upon day laid down, and every one still there. */
function layers({ tone, edge }: Light) {
  const all = 12;
  return count(all, (i) => {
    const t = i / (all - 1);
    const top = (x: number) => -12 + i * 18.5 + 17 * Math.sin(x / 215 + i * 0.42) + 9 * Math.sin(x / 96 - i * 0.7) * (0.4 + t);
    const line = count(W / 12 + 3, (k) => `${k ? "L" : "M"}${(k - 1) * 12} ${top((k - 1) * 12).toFixed(1)}`).join("");
    const color = (x: number) => tone(x, 0.06 + 0.94 * t, 40);
    return `${across(`l${i}`, color)}<path d="${line}V400H-20Z" fill="url(#l${i})" stroke="${edge(color(MIDDLE))}"/>`;
  }).join("");
}

/** Security: the print of a finger, one person's alone. */
function print({ tone }: Light) {
  type Point = [x: number, y: number];
  const pitch = 17, soft = 10, step = 5, out = 20;
  const curve = (of: (t: number) => Point) => count(41, (i) => of(i / 40));
  // The loop in the middle, and what the skin runs along beside it.
  const curves = [
    curve((t) => [860 + 190 * t, 215 - 175 * Math.sin(Math.PI * (0.12 + 0.62 * t))]),
    curve((t) => [-60 + 640 * t, 40 + 210 * t * t]),
    curve((t) => [W + 60 - 600 * t, 10 + 250 * t * t]),
  ];
  const away = (x: number, y: number, points: Point[]) =>
    Math.min(
      ...points.slice(1).map(([bx, by], i) => {
        const [ax, ay] = points[i]!;
        const t = clamp(((x - ax) * (bx - ax) + (y - ay) * (by - ay)) / ((bx - ax) ** 2 + (by - ay) ** 2));
        return Math.hypot(x - ax - t * (bx - ax), y - ay - t * (by - ay));
      }),
    );
  // How many ridges from the nearest curve each place is; where two are as near, softly joined.
  const field = count((H + 2 * out) / step + 1, (j) =>
    count((W + 2 * out) / step + 1, (i) => {
      const x = i * step - out, y = j * step - out;
      const near = curves.reduce((sum, c) => sum + Math.exp(-away(x + 5 * Math.sin(y / 31 + x / 90), y + 5 * Math.sin(x / 47), c) / soft), 0);
      return (-soft * Math.log(near)) / pitch;
    }),
  );
  // Here a ridge ends and goes on.
  const rand = seeded(4);
  const ends = count(40, (): Point => [rand() * W, rand() * H]);
  // A ridge runs where the field is a whole and a half: found square by square (marching squares).
  const lines: string[] = [];
  for (let j = 0; j + 1 < field.length; j++)
    for (let i = 0; i + 1 < field[j]!.length; i++) {
      const x = i * step - out, y = j * step - out;
      const corners: [Point, number][] = [[[x, y], field[j]![i]!], [[x + step, y], field[j]![i + 1]!], [[x + step, y + step], field[j + 1]![i + 1]!], [[x, y + step], field[j + 1]![i]!]];
      const values = corners.map(([, v]) => v);
      for (let at = Math.ceil(Math.min(...values) - 0.5) + 0.5; at < Math.max(...values); at++) {
        const cuts = corners.flatMap(([[px, py], p], n): Point[] => {
          const [[qx, qy], q] = corners[(n + 1) % 4]!;
          const t = (at - p) / (q - p);
          return p < at !== q < at ? [[px + t * (qx - px), py + t * (qy - py)]] : [];
        });
        for (let n = 0; n + 1 < cuts.length; n += 2) {
          const [[ax, ay], [bx, by]] = [cuts[n]!, cuts[n + 1]!];
          if (!ends.some(([ex, ey]) => Math.hypot(ax - ex, ay - ey) < 10)) lines.push(`M${ax.toFixed(1)} ${ay.toFixed(1)}L${bx.toFixed(1)} ${by.toFixed(1)}`);
        }
      }
    }
  return `${across("ridge", (x) => tone(x, 0.2 + 0.6 * Math.exp(-(((x - MIDDLE) / 520) ** 2)), 30))}<path d="${lines.join("")}" fill="none" stroke="url(#ridge)" stroke-width="${pitch * 0.62}" stroke-linecap="round"/>`;
}

/** Each picture by its name, with its page's own hue by light and in the dark. */
const PAGES: Record<string, { draw: (light: Light) => string; hue: [light: number, dark: number] }> = {
  stream: { draw: stream, hue: [62, 48] },
  tiles: { draw: tiles, hue: [248, 255] },
  kinds: { draw: kinds, hue: [158, 165] },
  circles: { draw: circles, hue: [352, 345] },
  arcs: { draw: arcs, hue: [222, 232] },
  attention: { draw: attention, hue: [300, 295] },
  towers: { draw: towers, hue: [272, 275] },
  layers: { draw: layers, hue: [192, 198] },
  print: { draw: print, hue: [138, 150] },
};
export const NAMES = Object.keys(PAGES);

/** A picture at its hour, as the page a browser photographs. */
export function page(name: string, part: Part, look: Tone): string {
  const { draw, hue } = PAGES[name]!;
  const dark = look === "dark";
  const own = hue[dark ? 1 : 0];
  const paper: [Ink, Ink] = dark ? [[0.25, 0.065, own], [0.27, 0.06, own + 14]] : [[0.955, 0.028, own], [0.94, 0.036, own + 14]];
  // The hour's sky leaning to the page's own hue, so one still tells the pages apart: a little only, both
  // ends the same way, else the sky between them runs through every colour there is.
  const lean = (hue: number) => Math.max(-20, Math.min(20, ((own - hue + 540) % 360) - 180));
  const [left, right] = (SKIES[part]?.[look] ?? paper).map(([l, c, h], _, [first]): Ink => [l, c, h + lean(first![2])]) as [Ink, Ink];
  const sky = (x: number) => mix(left, right, clamp(x / W));
  const light: Light = {
    tone: (x, t, turn = 0) => {
      const [l, c, h] = sky(x);
      return dark ? [l + 0.02 + 0.2 * t, c + 0.008 + 0.07 * t, h + turn * t] : [l - 0.005 - 0.15 * t, c + 0.008 + 0.075 * t, h + turn * t];
    },
    edge: ([l, c, h]) => css([l + (1 - l) * (dark ? 0.22 : 0.55), c * 0.7, h]),
    bright: dark ? css([0.93, 0.05, own]) : css([0.995, 0.01, own]),
  };
  const fall = dark ? css([0.1, 0.04, own], 0.7) : css([0.45, 0.12, own], 0.4);
  return `<!doctype html><meta charset="utf-8"><style>
*{margin:0}body{width:${W}px;height:${H}px;overflow:hidden;background:linear-gradient(90deg,${css(left)},${css(right)})}svg{display:block}</style>
<svg width="${W}" height="${H}" stroke-width=".9"><defs><filter id="fall" filterUnits="userSpaceOnUse" x="0" y="-60" width="${W}" height="${H + 120}"><feDropShadow dx="0" dy="3" stdDeviation="6" flood-color="${fall}"/></filter></defs>${draw(light)}</svg>`;
}
