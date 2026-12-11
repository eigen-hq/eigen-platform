// Where the knowledge cloud puts its points (E-468).
import { test } from "node:test";
import assert from "node:assert/strict";
import { layout, type Link, type Point } from "../src/lib/cloud/layout.ts";

// A company of n entries in ten apps: most links inside an app, some across.
function company(n: number): { points: Point[]; links: Link[] } {
  const points = Array.from({ length: n }, (_, i) => ({ id: String(i), group: `app${i % 10}` }));
  const links = points.slice(10).map((p, i) => ({ from: p.id, to: String(i % 3 ? i : (i * 7) % (i + 1)) }));
  return { points, links };
}
const place = (l: ReturnType<typeof layout>, i: number) => [l.at[i * 3]!, l.at[i * 3 + 1]!, l.at[i * 3 + 2]!] as const;
const apart = (l: ReturnType<typeof layout>, a: number, b: number) => Math.hypot(...place(l, a).map((v, d) => v - place(l, b)[d]!));

test("the same entries land in the same places", () => {
  const { points, links } = company(60);
  const one = layout(points, links);
  assert.deepEqual(layout(points, links), one);
  assert.equal(one.groups.reduce((s, g) => s + g.n, 0), 60);
});

test("what is linked is nearer than what is not, and no point covers another", () => {
  const { points, links } = company(150);
  const l = layout(points, links);
  const mean = (of: number[]) => of.reduce((a, b) => a + b, 0) / of.length;
  const tied = mean(links.map((k) => apart(l, Number(k.from), Number(k.to))));
  const all: number[] = [];
  for (let a = 0; a < 150; a++) for (let b = a + 1; b < 150; b++) {
    const d = apart(l, a, b);
    all.push(d);
    assert.ok(d > l.size[a]! + l.size[b]!, `${a} and ${b} overlap`);
  }
  assert.ok(tied < mean(all) * 0.6, `linked ${tied}, all ${mean(all)}`);
});

test("no, one and few entries have places too, and a link to what is not there is left out", () => {
  assert.equal(layout([], []).radius, 1);
  for (const n of [1, 5]) {
    const { points } = company(n);
    const l = layout(points, [{ from: "0", to: "gone" }]);
    assert.ok([...l.at, ...l.size, l.radius].every(Number.isFinite));
  }
});

test("2,000 entries are placed within a moment", () => {
  const { points, links } = company(2000);
  const start = performance.now();
  const l = layout(points, links);
  const took = performance.now() - start;
  assert.ok([...l.at].every(Number.isFinite));
  // Far above what it takes, so a busy machine does not fail it.
  assert.ok(took < 5000, `${took} ms`);
  console.log(`2,000 entries placed in ${Math.round(took)} ms`);
});
