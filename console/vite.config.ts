import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { brotliCompressSync } from "node:zlib";
import { defineConfig, type Plugin } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { mock } from "./mock/server.ts";

// Each built file is also there in brotli, as small as it gets (E-592): the
// API hands it out as it is instead of compressing it anew for each browser.
const packed: Plugin = {
  name: "packed",
  apply: "build",
  writeBundle({ dir }) {
    for (const f of readdirSync(`${dir}/assets`)) {
      if (/\.(js|css|svg)$/.test(f)) writeFileSync(`${dir}/assets/${f}.br`, brotliCompressSync(readFileSync(`${dir}/assets/${f}`)));
    }
  },
};

// The console is served by the API on a cell (console.<domain>): its login
// only returns there. `npm run mock` shows it without a cell, on made-up data.
export default defineConfig(({ mode }) => ({
  plugins: [svelte(), packed, ...(mode === "mock" ? [mock()] : [])],
  // No data: URLs: the CSP allows fonts only from the console itself.
  build: { assetsInlineLimit: 0 },
}));
