// Where a login the cell needs is made, step by step: the page, what to press
// there and what to pay attention to. Display data only: the cell speaks to
// every provider through the same standards. Checked at the providers' own
// documentation in December 2026.

/** A service people know that answers the way OpenAI's does. Its pages stand in internal/api/aiprovider.go too, for what a refused key leads to. */
export type AiService = { id: string; title: string; logo: string; baseUrl: string; keys: string; press: string; credit?: string };

export const ANTHROPIC: AiService = { id: "anthropic", title: "Anthropic", logo: "claude", baseUrl: "", keys: "https://platform.claude.com/keys/api-keys", press: "Create key", credit: "https://platform.claude.com/settings/billing" };
export const AI_SERVICES: AiService[] = [
  { id: "openai", title: "OpenAI", logo: "openai", baseUrl: "https://api.openai.com/v1", keys: "https://platform.openai.com/api-keys", press: "Create new secret key", credit: "https://platform.openai.com/settings/organization/billing" },
  { id: "mistral", title: "Mistral", logo: "mistralai", baseUrl: "https://api.mistral.ai/v1", keys: "https://console.mistral.ai/api-keys", press: "Create new key", credit: "https://admin.mistral.ai/organization/billing" },
  { id: "openrouter", title: "OpenRouter", logo: "openrouter", baseUrl: "https://openrouter.ai/api/v1", keys: "https://openrouter.ai/settings/keys", press: "Create API Key", credit: "https://openrouter.ai/settings/credits" },
];

/** The one a provider of the cell is, "Anthropic" or by its address. */
export const serviceOf = (p: { provider: string; baseUrl?: string }) => (p.provider === "anthropic" && (!p.baseUrl || p.baseUrl === "https://api.anthropic.com") ? ANTHROPIC : AI_SERVICES.find((s) => s.baseUrl === p.baseUrl));

export const HETZNER = "https://console.hetzner.com";

/** A name for a bucket nobody else has: they are shared by everyone at a storage provider. */
export function bucketName(company: string, random: () => number = Math.random): string {
  const plain = company.toLowerCase().replace(/ä/g, "ae").replace(/ö/g, "oe").replace(/ü/g, "ue").replace(/ß/g, "ss").normalize("NFKD").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 30).replace(/-+$/, "");
  return `${plain || "cell"}-backups-${Math.floor(random() * 36 ** 4).toString(36).padStart(4, "0")}`;
}
