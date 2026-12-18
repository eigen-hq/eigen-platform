// A QR code of a short text, such as an app's address, so a phone opens it
// with its camera (ISO/IEC 18004: bytes, versions 1 to 6, error correction
// M). Small on purpose: it draws addresses of up to 106 bytes, and answers
// null for anything longer.
const TOTAL = [0, 26, 44, 70, 100, 134, 172], EC = [0, 10, 16, 26, 18, 24, 16], BLOCKS = [0, 1, 1, 1, 2, 2, 4];

// The field the error correction counts in: GF(256) over 0x11d.
function times(a: number, b: number): number {
  let r = 0;
  for (let i = 7; i >= 0; i--) r = (r << 1) ^ ((r >> 7) * 0x11d) ^ (((b >> i) & 1) * a);
  return r;
}
function correction(data: number[], n: number): number[] {
  const gen = Array<number>(n).fill(0);
  gen[n - 1] = 1;
  for (let i = 0, root = 1; i < n; i++, root = times(root, 2)) for (let j = 0; j < n; j++) gen[j] = times(gen[j]!, root) ^ (gen[j + 1] ?? 0);
  const rest = Array<number>(n).fill(0);
  for (const b of data) {
    const f = b ^ rest.shift()!;
    rest.push(0);
    gen.forEach((g, i) => (rest[i]! ^= times(g, f)));
  }
  return rest;
}

const MASKS: ((x: number, y: number) => boolean)[] = [
  (x, y) => (x + y) % 2 === 0,
  (_, y) => y % 2 === 0,
  (x) => x % 3 === 0,
  (x, y) => (x + y) % 3 === 0,
  (x, y) => (Math.floor(x / 3) + Math.floor(y / 2)) % 2 === 0,
  (x, y) => ((x * y) % 2) + ((x * y) % 3) === 0,
  (x, y) => (((x * y) % 2) + ((x * y) % 3)) % 2 === 0,
  (x, y) => (((x + y) % 2) + ((x * y) % 3)) % 2 === 0,
];

// How hard a pattern is to read: long runs and blocks of one color. Every
// mask decodes; the lowest reads best.
function penalty(m: boolean[][]): number {
  const n = m.length;
  let p = 0;
  for (const at of [(i: number, j: number) => m[i]![j]!, (i: number, j: number) => m[j]![i]!])
    for (let i = 0; i < n; i++)
      for (let j = 1, run = 1; j <= n; j++) {
        if (j < n && at(i, j) === at(i, j - 1)) run++;
        else {
          if (run >= 5) p += run - 2;
          run = 1;
        }
      }
  for (let y = 1; y < n; y++) for (let x = 1; x < n; x++) if (m[y]![x] === m[y - 1]![x] && m[y]![x] === m[y]![x - 1] && m[y]![x] === m[y - 1]![x - 1]) p += 3;
  return p;
}

/** The modules of the code, row by row, true is dark; null when the text is too long. */
export function qr(text: string): boolean[][] | null {
  const bytes = new TextEncoder().encode(text);
  const v = [1, 2, 3, 4, 5, 6].find((k) => TOTAL[k]! - EC[k]! * BLOCKS[k]! - 2 >= bytes.length);
  if (!v) return null;
  const size = 17 + 4 * v, blocks = BLOCKS[v]!, room = TOTAL[v]! - EC[v]! * blocks;

  // Byte mode (0100), the length, the bytes, the end (0000), then padding.
  const s = [bytes.length, ...bytes, 0];
  const data = [0x40 | (s[0]! >> 4), ...s.slice(1).map((b, i) => ((s[i]! & 15) << 4) | (b >> 4))];
  for (let i = 0; data.length < room; i++) data.push(i % 2 ? 0x11 : 0xec);
  const parts = Array.from({ length: blocks }, (_, i) => data.slice((i * room) / blocks, ((i + 1) * room) / blocks));
  const checks = parts.map((p) => correction(p, EC[v]!));
  const woven = [parts, checks].flatMap((list) => list[0]!.flatMap((_, i) => list.map((p) => p[i]!)));

  const dark = Array.from({ length: size }, () => Array<boolean>(size).fill(false));
  const fixed = Array.from({ length: size }, () => Array<boolean>(size).fill(false));
  const set = (x: number, y: number, on: boolean) => {
    if (x < 0 || y < 0 || x >= size || y >= size) return;
    dark[y]![x] = on;
    fixed[y]![x] = true;
  };
  for (let i = 0; i < size; i++) (set(6, i, i % 2 === 0), set(i, 6, i % 2 === 0));
  const square = (cx: number, cy: number, r: number, light: number) => {
    for (let dy = -r; dy <= r; dy++) for (let dx = -r; dx <= r; dx++) set(cx + dx, cy + dy, ![light, r === 4 ? 4 : -1].includes(Math.max(Math.abs(dx), Math.abs(dy))));
  };
  square(3, 3, 4, 2);
  square(size - 4, 3, 4, 2);
  square(3, size - 4, 4, 2);
  if (v > 1) square(size - 7, size - 7, 2, 1);

  const format = (mask: number, to = set) => {
    let rest = mask;
    for (let i = 0; i < 10; i++) rest = (rest << 1) ^ ((rest >> 9) * 0x537);
    const bits = ((mask << 10) | rest) ^ 0x5412, bit = (i: number) => ((bits >> i) & 1) === 1;
    for (let i = 0; i < 6; i++) to(8, i, bit(i));
    (to(8, 7, bit(6)), to(8, 8, bit(7)), to(7, 8, bit(8)));
    for (let i = 9; i < 15; i++) to(14 - i, 8, bit(i));
    for (let i = 0; i < 8; i++) to(size - 1 - i, 8, bit(i));
    for (let i = 8; i < 15; i++) to(8, size - 15 + i, bit(i));
    to(8, size - 8, true);
  };
  format(0);

  // The bits run in pairs of columns, up and down, from the right; column 6 is the timing line.
  let i = 0;
  for (let right = size - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5;
    for (let k = 0; k < size; k++)
      for (let j = 0; j < 2; j++) {
        const x = right - j, y = ((right + 1) & 2) === 0 ? size - 1 - k : k;
        if (!fixed[y]![x] && i < woven.length * 8) {
          dark[y]![x] = ((woven[i >> 3]! >> (7 - (i & 7))) & 1) === 1;
          i++;
        }
      }
  }
  const masked = MASKS.map((m, k) => {
    const out = dark.map((row, y) => row.map((on, x) => (fixed[y]![x] ? on : on !== m(x, y))));
    format(k, (x, y, on) => (out[y]![x] = on));
    return out;
  });
  return masked.reduce((best, m) => (penalty(m) < penalty(best) ? m : best));
}
