// A person's own app keys (E-535) and the tokens each account used per day,
// as the API answers them, played in memory. Outside the quiet states one
// app uses far more than its usual day, so the pages that say so can be
// walked.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";
import { Refused } from "./server.ts";

type S = components["schemas"];
const SCHEMES = ["Bearer", "token", "Token", "Basic"];

// Whoever signs in gave one key, three weeks ago.
let keys: S["AppKey"][] | undefined;

function tokens(c: Cell): S["ModelsTokens"] {
  const now = new Date();
  const start = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() - 29);
  const loud = c.quiet ? undefined : c.modelsUsage.accounts.find((a) => a.account.startsWith("app-"))?.account;
  // Made-up days: each account's tokens spread over 30 days, less at weekends.
  const accounts = [...c.modelsUsage.accounts.map((a) => ({ account: a.account, sum: a.inputTokens + a.outputTokens })), { account: "assistant-jonas", sum: 90_000 }, { account: "assistant-lea", sum: 140_000 }].map(({ account, sum }, k) => {
    const days = Array.from({ length: 30 }, (_, i) => ({ day: new Date(start + i * 864e5).toISOString(), tokens: Math.round((sum / 30) * ([0, 6].includes(new Date(start + i * 864e5).getUTCDay()) ? 0.2 : 0.6 + ((i * 7 + k * 3) % 5) * 0.2)) }));
    const usualDay = Math.round(days.slice(22, 29).reduce((s, x) => s + x.tokens, 0) / 7);
    if (account === loud) days[29]!.tokens = usualDay * 4;
    const last24h = days[29]!.tokens;
    return { account, days, last24h, usualDay, ...(usualDay >= 1000 ? { growth: Math.round((last24h / usualDay) * 10) / 10 } : {}) };
  });
  return { since: new Date(start).toISOString(), accounts: accounts.sort((x, y) => (y.growth ?? 0) - (x.growth ?? 0)) };
}

/** Answers /v0/me/app-keys for everyone and /v0/models/tokens; undefined for any other path. */
export function ai(c: Cell, role: string, method: string, a: string | undefined, b: string | undefined, d: string | undefined, body: Record<string, unknown>): { answer: unknown } | undefined {
  if (a === "models" && b === "tokens" && method === "GET" && role !== "none") return { answer: tokens(c) };
  if (a !== "me" || b !== "app-keys") return undefined;
  const of = (name: string) => c.apps.find((x) => x.name === name);
  keys ??= [of("forgejo")].flatMap((x) => (x ? [{ app: x.name, title: x.title || x.name, scheme: "token", at: new Date(Date.now() - 21 * 864e5).toISOString() }] : []));
  if (method === "GET" && !d) return { answer: { data: keys } };
  const app = d ? of(d) : undefined;
  if (method === "DELETE" && d) {
    keys = keys.filter((k) => k.app !== d);
    return { answer: undefined };
  }
  if (method !== "PUT" || !d) throw new Refused(404, `No route ${method} /v0/me/app-keys${d ? `/${d}` : ""}.`);
  if (!app) throw new Refused(404, `app "${d}": not found`);
  const title = app.title || app.name;
  if ((app.spec as { access?: { auth?: string } }).access?.auth === "none") throw new Refused(400, `This needs no key | ${title} has no sign-in. | Leave the key empty.`);
  const scheme = body.scheme === undefined ? "Bearer" : String(body.scheme);
  const key = typeof body.key === "string" ? body.key : "";
  if (!SCHEMES.includes(scheme)) throw new Refused(400, "scheme: Bearer, token, Token or Basic");
  if (!key || key.length > 4096 || !/^[\x20-\x7e]+$/.test(key) || (scheme !== "Basic" && key.includes(" "))) throw new Refused(400, "This is not a whole key | It is empty, or has spaces or line breaks in it. | Copy it again, all of it at once.");
  if (scheme === "Basic" && !/^[^:]+:.+$/.test(key)) throw new Refused(400, "This key needs two parts | A name and a password with a colon between, like anna:app-password. | Enter both.");
  const kept = { app: d, title, scheme, at: new Date().toISOString() };
  keys = [...keys.filter((k) => k.app !== d), kept];
  return { answer: kept };
}
