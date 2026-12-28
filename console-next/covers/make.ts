// Makes the pictures of public/covers: <name>-<part of the day>-<light|dark>.avif,
// and small ones for the menu in public/covers/small. Needs the Playwright of
// ../console (npm ci there), an installed Chrome and an ffmpeg with SVT-AV1.
//
//   node covers/make.ts                    the pages' own, drawn from pages.ts
//   node covers/make.ts tiles print        only these
//   node covers/make.ts --office <folder>  the motifs to pick, from the
//                                          apps/web/public/covers of Eigen Office
import { execFile } from "node:child_process";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { availableParallelism, tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { NAMES, PARTS, SIZE, page } from "./pages.ts";
import { MOTIFS } from "../src/shell/motifs.ts";

const run = promisify(execFile);
const OUT = fileURLToPath(new URL("../public/covers", import.meta.url));
const LOOKS = ["light", "dark"] as const;
/** Eigen Office's words for the parts of the day and for light and dark. */
const OFFICE = { dawn: "morgen", morning: "vormittag", noon: "mittag", afternoon: "nachmittag", evening: "abend", night: "nacht", light: "hell", dark: "dunkel" } as const;

const avif = (from: string, to: string, wide: number, crf: number) =>
  run("ffmpeg", ["-v", "error", "-y", "-i", from, "-vf", `scale=${wide}:-2:flags=lanczos:out_range=pc:out_color_matrix=bt709`, "-frames:v", "1", "-c:v", "libsvtav1", "-crf", `${crf}`, "-preset", "3", "-pix_fmt", "yuv420p10le", "-color_range", "pc", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "iec61966-2-1", to], {
    env: { ...process.env, SVT_LOG: "1" },
  });
async function both(from: string, file: string, crf: number) {
  await avif(from, `${OUT}/${file}`, 2400, crf);
  await avif(from, `${OUT}/small/${file}`, 256, 30);
}

await mkdir(`${OUT}/small`, { recursive: true });
const [first, folder] = process.argv.slice(2);
if (first === "--office") {
  const jobs = MOTIFS.flatMap((m) => PARTS.flatMap((part) => LOOKS.map((look) => () => both(join(folder!, `${m.office}-tag-${OFFICE[part]}-${OFFICE[look]}.webp`), `${m.name}-${part}-${look}.avif`, 34))));
  await Promise.all(
    Array.from({ length: Math.ceil(availableParallelism() / 2) }, async () => {
      for (let job = jobs.pop(); job; job = jobs.pop()) await job();
    }),
  );
} else {
  const { chromium } = createRequire(new URL("../../console/package.json", import.meta.url))("@playwright/test");
  const shots = await mkdtemp(join(tmpdir(), "covers-"));
  const browser = await chromium.launch({ channel: "chrome" });
  const table = await browser.newPage({ viewport: SIZE, deviceScaleFactor: 2 });
  for (const name of first ? process.argv.slice(2) : NAMES)
    for (const part of PARTS)
      for (const look of LOOKS) {
        await table.setContent(page(name, part, look));
        const shot = join(shots, "shot.png");
        await writeFile(shot, await table.screenshot());
        await both(shot, `${name}-${part}-${look}.avif`, 24);
      }
  await browser.close();
  await rm(shots, { recursive: true });
}
