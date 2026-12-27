// Running an open model somebody picked (E-1560), from every page that offers one.
import { api, applied } from "../../lib/api/client";
import type { components } from "../../lib/api/schema";

type S = components["schemas"];

/** Starts it: by name alone where the platform knows it, else with the file its link led to. */
export async function runModel(m: S["OpenModel"]): Promise<S["CellModel"]> {
  return applied(await api.PUT("/v0/models/cell/{name}", { params: { path: { name: m.name } }, body: m.says ? {} : { file: m.file, memory: m.memory, storage: m.storage } }));
}

/** Makes a model of the cell's own the one that answers first, for every agent and app that names no other. */
export async function thinkWith(model: string): Promise<void> {
  const now = applied(await api.GET("/v0/models"));
  const own = now.providers.find((p) => p.provider === "cell");
  const next = applied(await api.PUT("/v0/models", { body: { name: own?.name, provider: "cell", model } }));
  const name = next.providers.find((p) => p.provider === "cell")?.name;
  if (!name || next.providers[0]?.name === name) return;
  const order = [name, ...next.providers.map((p) => p.name).filter((n) => n !== name)];
  applied(await api.PUT("/v0/models/routing", { body: { order, tokensPerHour: next.tokensPerHour, longContext: next.longContext } }));
}
