// Three screens of no app at all, for the made-up cell alone: a list, a board and a page.
const box = (x: number, y: number, w: number, h: number, fill: string, r = 6) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}" fill="${fill}"/>`;
const [ground, side, line, word, strong] = ["#fff", "#f4f4f5", "#e4e4e7", "#d4d4d8", "#a1a1aa"] as const;
const times = (n: number, draw: (i: number) => string) => Array.from({ length: n }, (_, i) => draw(i)).join("");

const frame = (inside: string) =>
  `data:image/svg+xml,${encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" width="1280" height="800" viewBox="0 0 640 400">${box(0, 0, 640, 400, ground, 0)}${box(0, 0, 140, 400, side, 0)}${box(16, 16, 70, 12, strong)}${times(6, (i) => box(16, 52 + i * 26, 60 + ((i * 23) % 44), 8, i === 1 ? strong : word))}${box(164, 18, 120, 14, strong)}${inside}</svg>`,
  )}`;

export const sketches = [
  frame(times(9, (i) => box(164, 56 + i * 36, 20, 20, line) + box(196, 62 + i * 36, 120 + ((i * 47) % 130), 8, word) + box(560, 62 + i * 36, 56, 8, line))),
  frame(times(3, (c) => box(164 + c * 156, 56, 144, 328, side, 10) + box(176 + c * 156, 70, 56, 8, strong) + times(4 - c, (i) => box(172 + c * 156, 92 + i * 66, 128, 58, ground, 8) + box(182 + c * 156, 106 + i * 66, 90 - i * 12, 7, word) + box(182 + c * 156, 122 + i * 66, 50, 7, line)))),
  frame(box(164, 56, 452, 150, side, 10) + times(12, (i) => box(184 + i * 35, 186 - ((i * 37) % 96) - 20, 20, ((i * 37) % 96) + 20, i === 8 ? strong : word, 4)) + times(6, (i) => box(164, 230 + i * 24, 452 - ((i * 71) % 190), 8, i ? line : strong))),
];
