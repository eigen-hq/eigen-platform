// The small spiky creature that stands for what nobody wants in (E-577): the
// same seed always gives the same one. As a path around x, y with radius r.
export function critter(seed: string, x: number, y: number, r: number): string {
  const hash = [...seed].reduce((n, c) => (n * 31 + c.charCodeAt(0)) >>> 0, 7);
  const spikes = 6 + (hash % 5), inner = 0.62 + ((hash >>> 4) % 4) * 0.06, turn = ((hash >>> 8) % 60) * (Math.PI / 180);
  const points = Array.from({ length: spikes * 2 }, (_, i) => {
    const d = i % 2 ? r * inner : r, a = turn + (i * Math.PI) / spikes;
    return `${(x + d * Math.cos(a)).toFixed(1)} ${(y + d * Math.sin(a)).toFixed(1)}`;
  });
  return `M${points.join("L")}Z`;
}
