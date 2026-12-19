// The console as a cell serves it, built, on the mock's made-up data: the
// performance tests (E-590) measure this, not the development server.
import { defineConfig, mergeConfig, type Plugin } from "vite";
import base from "../vite.config.ts";
import { mock } from "../mock/server.ts";

const cell = mock();
const played: Plugin = { ...cell, configurePreviewServer: cell.configureServer as unknown as Plugin["configurePreviewServer"] };
export default defineConfig((env) => mergeConfig(base({ ...env, mode: "production" }), { plugins: [played] }));
