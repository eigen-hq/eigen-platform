// The models an app calls (E-447): what answers each of its names, the
// logo to show and its usage in words.
import type { components } from "./api/schema";

type Models = components["schemas"]["Models"];
export type ModelUsage = components["schemas"]["ModelsUsage"]["accounts"][number]["models"][number];
export type AppModel = { name: string; model?: string };

/** The model that answers an entry: default unless it names one. */
export const target = (m: AppModel) => m.model || "default";

/** The provider's name for the model that answers target, as usage names it. */
export function answering(target: string, models: Models | null): string {
  if (target === "default") return models?.providers[0]?.model ?? models?.model ?? "";
  if (target === "fast") return models?.providers[0]?.fast ?? answering("default", models);
  if (target.startsWith("cell-")) return target;
  const slash = target.indexOf("/");
  return slash < 0 ? target : target.slice(slash + 1);
}

/** What answers the cell's fast model first (E-485), as provider/model: the usual one where the provider has no fast one. */
export function fastModel(models: Models | null): string {
  const p = models?.providers[0];
  return p?.fast ? `${p.name}/${p.fast}` : (models?.model ?? "");
}

/** Who answers target, in words. */
export function answeredBy(target: string, models: Models | null): string {
  if (target === "default") return models?.model ? `the cell's model, ${models.model}` : "the cell's model";
  if (target === "fast") return models?.model ? `the cell's fast model, ${fastModel(models)}` : "the cell's fast model";
  if (target.startsWith("cell-")) return `${target}, which the cell runs itself`;
  const slash = target.indexOf("/");
  if (slash > 0) return `${target.slice(slash + 1)} from ${target.slice(0, slash)}`;
  const hosted = models?.providers.find((p) => p.provider !== "cell");
  return hosted ? `${target} from ${hosted.name}` : target;
}

/** Names a logo of the model's maker may be filed under. */
export function modelLogo(model: string): string[] {
  const m = model.toLowerCase();
  if (m.includes("claude")) return ["claude", "anthropic"];
  if (/(^|\/)(gpt|o\d|chatgpt|whisper|tts)/.test(m)) return ["openai"];
  if (m.includes("mistral") || m.includes("voxtral")) return ["mistralai"];
  if (m.includes("qwen")) return ["qwen"];
  if (/gemini|gemma|banana|imagen|veo/.test(m)) return ["googlegemini"];
  if (/seedance|seedream|bytedance/.test(m)) return ["bytedance"];
  if (/hailuo|minimax/.test(m)) return ["minimax"];
  if (/kling|kuaishou/.test(m)) return ["kuaishou"];
  if (m.includes("grok")) return ["grok"];
  return [];
}

/** The usage of the model that answers, matched by name or a dated name. */
export function usageOf(name: string, usage: ModelUsage[]): ModelUsage[] {
  return name ? usage.filter((u) => u.operation === "chat" && (u.model === name || u.model.startsWith(`${name}-`))) : [];
}

/** What a person calls the model of a usage line. */
export const modelTitle = (u: Pick<ModelUsage, "model" | "operation">) => (u.operation === "transcription" ? "The cell's speech model" : u.operation === "speech" ? "The cell's voice" : u.model);

const n = (v: number) => v.toLocaleString("en");

/** One line of what an account did with a model. */
export function usageLine(u: Pick<ModelUsage, "operation" | "requests" | "inputTokens" | "outputTokens">): string {
  const calls = u.requests === 1 ? "1 call" : `${n(u.requests)} calls`;
  switch (u.operation) {
    case "transcription":
      return u.requests === 1 ? "1 recording written down" : `${n(u.requests)} recordings written down`;
    case "speech":
      return u.requests === 1 ? "1 text read aloud" : `${n(u.requests)} texts read aloud`;
    case "embeddings":
      return `${n(u.inputTokens)} tokens embedded, ${calls}`;
    default:
      return `${n(u.inputTokens)} in, ${n(u.outputTokens)} out, ${calls}`;
  }
}

/** The sum of several usage lines of chat. */
export function sum(us: ModelUsage[]): Pick<ModelUsage, "operation" | "requests" | "inputTokens" | "outputTokens"> {
  return us.reduce((a, u) => ({ operation: "chat", requests: a.requests + u.requests, inputTokens: a.inputTokens + u.inputTokens, outputTokens: a.outputTokens + u.outputTokens }), {
    operation: "chat",
    requests: 0,
    inputTokens: 0,
    outputTokens: 0,
  });
}
