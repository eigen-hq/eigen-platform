import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

// The build rewrites light-dark() into two variables nothing here sets, so
// both colors come out side by side and none is drawn. The mock serves the
// source and does not show it. A color per tone is a rule of its own:
// :root[data-tone="paper"].
test("no style uses light-dark(), which the build breaks", () => {
  const src = new URL("../src/", import.meta.url);
  const used = (readdirSync(src, { recursive: true }) as string[]).filter((f) => /\.(svelte|css|ts)$/.test(f) && readFileSync(new URL(f, src), "utf8").includes("light-dark("));
  assert.deepEqual(used, []);
});
