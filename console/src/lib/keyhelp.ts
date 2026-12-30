// The AI services people know, by name, logo and address: display data only,
// the cell speaks to every one through the same standard. How a key is made
// says the step ai-key, for any of them (E-1880).

/** A service people know that answers the way OpenAI's does. */
export type AiService = { id: string; title: string; logo: string; baseUrl: string };

export const ANTHROPIC: AiService = { id: "anthropic", title: "Anthropic", logo: "claude", baseUrl: "" };
export const AI_SERVICES: AiService[] = [
  { id: "openai", title: "OpenAI", logo: "openai", baseUrl: "https://api.openai.com/v1" },
  { id: "mistral", title: "Mistral", logo: "mistralai", baseUrl: "https://api.mistral.ai/v1" },
  { id: "openrouter", title: "OpenRouter", logo: "openrouter", baseUrl: "https://openrouter.ai/api/v1" },
];

/** The one a provider of the cell is, "Anthropic" or by its address. */
export const serviceOf = (p: { provider: string; baseUrl?: string }) => (p.provider === "anthropic" && (!p.baseUrl || p.baseUrl === "https://api.anthropic.com") ? ANTHROPIC : AI_SERVICES.find((s) => s.baseUrl === p.baseUrl));
