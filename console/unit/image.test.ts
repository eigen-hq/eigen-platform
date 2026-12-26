// The platform's image builds the console from the console's folder and what the
// Dockerfile copies beside it; what a check, a test or the mock reads from
// elsewhere has to be copied too, or main has no image.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import assert from "node:assert/strict";

const root = new URL("../../", import.meta.url);
const dockerfile = new URL("Dockerfile", root);

// The image itself is built without the Dockerfile.
test("the image's build has every file the console reads outside its folder", { skip: !existsSync(dockerfile) }, () => {
  const stage = readFileSync(dockerfile, "utf8").split(/^FROM /m).find((s) => / AS console$/m.test(s))!;
  const copied = [...stage.matchAll(/^COPY (.+) \S+$/gm)].flatMap((m) => m[1]!.split(" "));
  const missing = new Set<string>();
  for (const dir of ["i18n", "mock", "unit"]) {
    for (const file of readdirSync(new URL(`console/${dir}/`, root), { recursive: true, encoding: "utf8" })) {
      if (!file.endsWith(".ts")) continue;
      const up = "../".repeat(file.split("/").length + 1);
      for (const [, path] of readFileSync(new URL(`console/${dir}/${file}`, root), "utf8").matchAll(/["'`]((?:\.\.\/){2,}[\w./-]+)["'`]/g)) {
        if (!path!.startsWith(up) || path === up) continue;
        const read = path!.slice(up.length).replace(/\/$/, "");
        if (!copied.some((c) => read === c || read.startsWith(`${c}/`))) missing.add(`${read} (${dir}/${file})`);
      }
    }
  }
  assert.deepEqual([...missing], [], "add a COPY to the console's stage of the Dockerfile");
});
