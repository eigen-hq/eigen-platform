import { fileURLToPath } from "node:url";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import { defineConfig, type Plugin } from "vite";

// The made-up cell of the current console answers /v0/* for this one too: one
// mock for both. Node loads it as it is, so neither the check nor a build of
// this package takes the other console along.
const mock = async (): Promise<Plugin> => ((await import(new URL("../console/mock/server.ts", import.meta.url).href)) as { mock: () => Plugin }).mock();

export default defineConfig(async ({ mode }) => ({
  plugins: [tailwindcss(), svelte(), ...(mode === "mock" ? [await mock()] : [])],
  // No data: URLs: the rules below allow fonts only from the console itself.
  build: { assetsInlineLimit: 0 },
  // What the API sends with the console on a cell (internal/api/console.go), so a build is looked at under the same rules.
  preview: { headers: { "Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'" } },
  resolve: { alias: { $lib: fileURLToPath(new URL("./src/lib", import.meta.url)) } },
}));
