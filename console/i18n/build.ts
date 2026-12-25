// Builds the console's pages into dist/: in English, and once more in every
// other language that has all its words (E-1133), at the same time.
import { spawn } from "node:child_process";
import { rmSync } from "node:fs";
import { LANGUAGES } from "./files.ts";

rmSync(new URL("../dist", import.meta.url), { recursive: true, force: true });
const built = ["en", ...Object.keys(LANGUAGES).filter((l) => LANGUAGES[l]!.ready)].map(
  (lang) =>
    new Promise<boolean>((done) => {
      const p = spawn("npx", ["vite", "build", "--logLevel", "warn"], { stdio: "inherit", env: { ...process.env, CELL_LANG: lang } });
      p.on("close", (code) => done(code === 0));
    }),
);
if ((await Promise.all(built)).includes(false)) process.exit(1);
