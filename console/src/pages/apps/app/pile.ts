// The nights an app can go back to, solid (E-1822).
import type { Look, Set } from "../../../ds/viz/diorama";
import { bow, plate, shine, solid, T } from "../../../ds/viz/stage";
import { pileStep } from "./builtplan";

/** So many nights on top of each other, the newest on top. */
export function build({ n, a, b }: { n: number; a: number; b: number }, c: Look): Set {
  const all = new T.Group(), R = Math.min(14, b * 0.2), step = pileStep(n);
  all.add(shine(a, b, R, c));
  const parts = Array.from({ length: n }, (_, i) => {
    const [r, g, bl] = bow(c, 1 - i / Math.max(1, n - 1)), t = new T.Color().setRGB(r / 255, g / 255, bl / 255, T.SRGBColorSpace);
    const s = solid(plate(-a / 2, -b / 2, a, b, R), step * 0.66, 0.8, new T.MeshPhysicalMaterial({ color: t.clone().multiplyScalar(c.dark ? 0.7 : 0.9), emissive: t, emissiveIntensity: c.dark ? 0.2 : 0.05, roughness: 0.36, clearcoat: 1, clearcoatRoughness: 0.15 }));
    s.position.y = 1 + i * step;
    all.add(s);
    return { key: `n${i}`, body: s };
  });
  return { all, parts, reach: Math.max(a, 160) * 0.95, mid: (n * step) / 2 };
}
