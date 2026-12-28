// The models that think here: who they come from, what they are called and cost.
import type { components } from "./api/schema";
import { send } from "./api/write";
import { upper } from "./words";

type S = components["schemas"];
export type Provider = S["ModelProviderView"];
export type Models = S["Models"];
export type Here = S["CellModel"];
export type Open = S["OpenModel"];
export type Offered = S["OfferedModels"]["models"][number];

/** Services people know: where a key is made there. Display data only, all speak the same standard. */
export type Service = { id: string; title: string; logo: string; baseUrl: string; keys: string; press: string };
export const SERVICES: Service[] = [
  { id: "anthropic", title: "Anthropic", logo: "claude", baseUrl: "", keys: "https://platform.claude.com/keys/api-keys", press: "Create key" },
  { id: "openai", title: "OpenAI", logo: "openai", baseUrl: "https://api.openai.com/v1", keys: "https://platform.openai.com/api-keys", press: "Create new secret key" },
  { id: "mistral", title: "Mistral", logo: "mistralai", baseUrl: "https://api.mistral.ai/v1", keys: "https://console.mistral.ai/api-keys", press: "Create new key" },
  { id: "openrouter", title: "OpenRouter", logo: "openrouter", baseUrl: "https://openrouter.ai/api/v1", keys: "https://openrouter.ai/settings/keys", press: "Create API Key" },
];
export const serviceOf = (p: { provider: string; baseUrl?: string }) => (p.provider === "anthropic" && (!p.baseUrl || p.baseUrl === "https://api.anthropic.com") ? SERVICES[0] : SERVICES.find((s) => s.baseUrl && s.baseUrl === p.baseUrl));
export const providerName = (p: Provider) => (p.provider === "cell" ? "This cell" : (serviceOf(p)?.title ?? upper(p.name)));

/** Names a logo of the model's maker may be filed under. */
export function makerOf(model: string): string[] {
  const m = model.toLowerCase();
  const maker = ([[/claude/, "claude"], [/(^|\/)(gpt|o\d|chatgpt|whisper|tts)/, "openai"], [/mistral|voxtral/, "mistralai"], [/qwen/, "qwen"], [/gemini|gemma/, "googlegemini"], [/grok/, "grok"]] as const).find(([is]) => is.test(m));
  return maker ? [maker[1]] : [];
}

const dollars = (n = 0) => n.toLocaleString("en", { style: "currency", currency: "USD", maximumFractionDigits: 3 });
/** What a model costs, as its provider lists it. */
export const costs = (m?: Offered) => (m?.output === undefined ? undefined : `${dollars(m.input)} to read, ${dollars(m.output)} to write a million tokens`);

/** How calls go, saved whole: what is left out would be gone. */
export const route = (now: Models, to: S["ModelRoutingRequest"]) => send("put", "/v0/models/routing", { body: { tokensPerHour: now.tokensPerHour, longContext: now.longContext, ...to } });

/** Runs an open model: by its name where the platform knows it, else with the file its link led to. */
export const run = (m: Open) => send("put", "/v0/models/cell/{name}", { at: { name: m.name }, body: m.says ? {} : { file: m.file, memory: m.memory, storage: m.storage } });

/** Makes one of the cell's own the one that answers first, for all that name no other. */
export async function thinkWith(model: string) {
  const own = (await send("get", "/v0/models")).providers.find((p) => p.provider === "cell");
  const next = (await send("put", "/v0/models", { body: { name: own?.name, provider: "cell", model } })) as Models;
  const name = next.providers.find((p) => p.provider === "cell")?.name;
  if (name && next.providers[0]?.name !== name) await route(next, { order: [name, ...next.providers.map((p) => p.name).filter((n) => n !== name)] });
}

export const money = (n: number, currency: string) => n.toLocaleString("en", { style: "currency", currency, maximumFractionDigits: n !== 0 && Math.abs(n) < 10 ? 2 : 0, minimumFractionDigits: n !== 0 && Math.abs(n) < 10 ? 2 : 0 });
/** An amount as people type it, 1,500 or 1.500 or 12,50; none for what is no amount. Empty is 0.
 * exact: a price, where three digits after the mark are no thousand. */
export function amount(typed: string, exact = false): number | undefined {
  const s = typed.replace(/[^\d.,-]/g, "");
  if (!s) return /\d|[a-z]/i.test(typed) ? undefined : 0;
  const m = /^(.*)[.,](\d+)$/.exec(s);
  const whole = !m || (!exact && m[2]!.length === 3 && m[1] !== "0") ? s : m[1]!;
  const n = Number(whole.replace(/[.,]/g, "") + (whole === s ? "" : `.${m![2]}`));
  return Number.isFinite(n) && n >= 0 ? n : undefined;
}
