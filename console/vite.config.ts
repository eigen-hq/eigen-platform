import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { brotliCompressSync } from "node:zlib";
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

// CELL_LANG=de builds or shows it in German (i18n/plugin.ts), beside English.
const lang = process.env.CELL_LANG ?? "en";

// The console is served by the API on a cell (console.<domain>): its login
// only returns there. `npm run mock` shows it without a cell, on made-up data.
export default defineConfig(({ mode }) => ({
  plugins: [...(lang === "en" ? [] : [inLanguage(lang)]), svelte(), packed, ...(mode === "mock" ? [mock()] : [])],
  // No data: URLs: the CSP allows fonts only from the console itself. The pages of all languages lie in one folder, which i18n/build.ts empties.
  build: { assetsInlineLimit: 0, emptyOutDir: false },
  cacheDir: `node_modules/.vite${lang === "en" ? "" : `-${lang}`}`,
}));
