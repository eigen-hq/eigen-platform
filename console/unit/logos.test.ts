// The tools' logos are in two files (E-595): colors and names at once, the
// drawings later. Both must name the same logos, as simple-icons has them.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as icons from "simple-icons";
import { tools } from "../src/lib/logos-tools.ts";

test("every tool has its drawing, its color and its name", () => {
  const file = readFileSync(new URL("../src/lib/logos-drawn.ts", import.meta.url), "utf8");
  const drawn = [...file.matchAll(/^import (\w+) from "simple-icons\/icons\/(\w+)\.svg\?raw";$/gm)];
  for (const [, name, slug] of drawn) assert.equal(name, slug);
  assert.deepEqual(drawn.map((d) => d[2]).sort(), Object.keys(tools).sort());
  const all = new Map(Object.values(icons).map((i) => [i.slug, { hex: i.hex, title: i.title }]));
  for (const [slug, t] of Object.entries(tools)) assert.deepEqual(t, all.get(slug));
});
