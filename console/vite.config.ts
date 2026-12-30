import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { brotliCompressSync } from "node:zlib";
import { fewerDigits, lighter } from "./paths.ts";
import { defineConfig, type Plugin } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { inLanguage } from "./i18n/plugin.ts";
import { mock } from "./mock/server.ts";

// Each built file is also there in brotli, as small as it gets (E-593): the
// API hands it out as it is instead of compressing it anew for each browser.
const packed: Plugin = {
  name: "packed",
  apply: "build",
  writeBundle({ dir }) {
    for (const f of readdirSync(`${dir}/assets`)) {
      if (/\.(js|css|svg)$/.test(f) && !existsSync(`${dir}/assets/${f}.br`)) writeFileSync(`${dir}/assets/${f}.br`, brotliCompressSync(readFileSync(`${dir}/assets/${f}`)));
    }
  },
};

// The page begins with a few lines (src/boot.ts) that bring the console: what
// it is made of is on its way from the first moment all the same.
const early: Plugin = {
  name: "early",
  apply: "build",
  transformIndexHtml: {
    order: "post",
    handler(_, { bundle = {} }) {
      const files = Object.values(bundle).filter((f) => f.type === "chunk"), all = new Set<string>(), styles = new Set<string>();
      const add = (name: string) => {
        const f = files.find((x) => x.fileName === name);
        if (!f || all.has(name)) return;
        all.add(name);
        f.imports.forEach(add); // a style comes after those of what it is built on
        f.viteMetadata?.importedCss.forEach((c) => styles.add(c));
      };
      add(files.find((f) => f.facadeModuleId?.endsWith("/src/main.ts"))!.fileName);
      return [
        ...[...all].map((f) => ({ tag: "link", injectTo: "head" as const, attrs: { rel: "modulepreload", crossorigin: true, href: `/${f}` } })),
        ...[...styles].map((f) => ({ tag: "link", injectTo: "head" as const, attrs: { rel: "stylesheet", crossorigin: true, href: `/${f}` } })),
      ];
    },
  },
};

// What @cell/ui knows of the apps' logos, in two parts: names, colors and files
// at once, the drawings when the first one is drawn (lib/logos.ts). In one
// piece they were a fifth of what every page waits for.
const MARKS = "virtual:app-marks";
const marks: Plugin = {
  name: "marks",
  enforce: "pre",
  resolveId: (id) => (id === MARKS || id === `${MARKS}/drawn` ? `\0${id}` : undefined),
  async load(id) {
    if (/\/simple-icons\/icons\/\w+\.svg\?raw$/.test(id)) return `export default ${JSON.stringify(lighter(readFileSync(id.slice(0, -4), "utf8")))};`;
    if (!id.startsWith(`\0${MARKS}`)) return;
    const { brands, files } = await import("@cell/ui/logos"), all = [...brands];
    if (id.endsWith("/drawn")) return `export const drawn = ${JSON.stringify(all.flatMap(([slug, b]) => ("own" in b ? [] : [[slug, fewerDigits(b.path)]])))};`;
    const urls = [...files];
    return [
      ...urls.map(([, url], i) => `import u${i} from ${JSON.stringify(`${fileURLToPath(url)}?url`)};`),
      `export const files = [${urls.map(([slug], i) => `[${JSON.stringify(slug)}, u${i}]`).join()}];`,
      `export const own = ${JSON.stringify(all.filter(([, b]) => "own" in b))};`,
      `export const others = ${JSON.stringify(Object.fromEntries(all.flatMap(([slug, b]) => ("own" in b ? [] : [[slug, { hex: b.hex, title: b.title }]]))))};`,
    ].join("\n");
  },
};

// CELL_LANG=de builds or shows it in German (i18n/plugin.ts), beside English.
const lang = process.env.CELL_LANG ?? "en";

// The console is served by the API on a cell (console.<domain>): its login
// only returns there. `npm run mock` shows it without a cell, on made-up data.
export default defineConfig(({ mode }) => ({
  plugins: [...(lang === "en" ? [] : [inLanguage(lang)]), svelte(), marks, early, packed, ...(mode === "mock" ? [mock()] : [])],
  // No data: URLs: the CSP allows fonts only from the console itself. The pages of all languages lie in one folder, which i18n/build.ts empties.
  build: {
    assetsInlineLimit: 0,
    emptyOutDir: false,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: "boot", test: /src\/boot\.ts$/, priority: 2 },
            { name: "shared", minShareCount: 7, priority: 1 },
          ],
        },
      },
    },
  },
  worker: { format: "es" },
  // Bundled ahead, the shared parts would keep their English words. And what only the painter's worker brings in is not found at the start; found later, every open page loads anew.
  optimizeDeps: { include: ["three", "three/addons/environments/RoomEnvironment.js"], ...(lang === "en" ? {} : { exclude: ["@cell/ui"] }) },
  cacheDir: `node_modules/.vite${lang === "en" ? "" : `-${lang}`}`,
}));
