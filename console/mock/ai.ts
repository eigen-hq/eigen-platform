// A person's own app keys (E-535) and the tokens each account used per day,
// as the API answers them, played in memory. Outside the quiet states one
// app uses far more than its usual day, so the pages that say so can be
// walked.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";
import { Refused } from "./server.ts";

type S = components["schemas"];

/** An AI provider that does not answer, or refuses the cell (E-1055): what the agents work on waits. */
export function awayAI(c: Cell, reason: "away" | "limit" | "refused" | "credit" | "unknown"): void {
  const since = new Date(Date.now() - 25 * 60_000).toISOString();
  const waits = { away: "the AI provider, which does not answer", limit: "the next hour, because the cell's own limit of tokens per hour is used up; an admin can raise it on the AI page, under Models and budgets", refused: "a new key for the AI provider, which refuses the one it has", credit: "credit at the AI provider", unknown: "another model, because the AI provider does not have the one chosen" };
  for (const t of c.tasks) if (t.phase === "Running") Object.assign(t, { phase: "Pending", waits: { for: waits[reason], reason, since, until: new Date(Date.now() + 14 * 60_000).toISOString() } });
  const p = c.models.providers[0];
  if (reason === "away" || reason === "limit" || !p) return;
  c.models.providers = [p];
  const [what, next] = {
    refused: [`The AI provider ${p.name} no longer takes the key the cell has. It was deleted there, or it ran out.`, `What to do: make a new key in your account at ${p.name}, then open AI in the console and enter it there.`],
    credit: [`The AI provider ${p.name} says that your account there has no credit left, or reached a limit set there.`, `What to do: add credit in your account at ${p.name}, or raise the limit there. The agents notice it by themselves within an hour.`],
    unknown: [`The AI provider ${p.name} does not have the model that is chosen for it.`, `What to do: open AI in the console and choose another model for ${p.name}.`],
  }[reason];
  const detail = `${what} Until this is solved, what the agents work on waits, and apps get no answers from it. Nothing is lost: the agents go on where they were.`;
  p.refused = { reason, since, detail, next: next! };
  c.health.findings.push({ id: `models/${p.name}`, layer: "platform", component: p.name, severity: "warn", detail: `${detail} ${next}`, since, confirmed: false });
}

/** The AI budget of the month is used up (E-1037): what the agents work on waits, and the admins decide whether it goes on. */
export function brokeAI(c: Cell): void {
  const now = new Date(), since = new Date(Date.now() - 25 * 60_000).toISOString();
  const until = new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString();
  const b = c.modelsBudget;
  b.monthly = 130;
  b.spent = { ...b.spent, reached: true, nearly: true };
  for (const t of c.tasks) if (t.phase === "Running") Object.assign(t, { phase: "Pending", waits: { for: "the next month, because the budget for AI is used up for this one; an admin can raise it on the AI page, under Models and budgets", reason: "budget", since, until } });
}

/** There is money again: what waited for it goes on. */
export function paidAgain(c: Cell): S["Task"][] {
  const on = c.tasks.filter((t) => t.waits?.reason === "budget");
  for (const t of on) Object.assign(t, { phase: "Running", waits: undefined });
  return on;
}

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

// How the made-up tasks went (E-772), by the API's rules; each task's cost
// goes with its steps, and one answer was not what the person meant.
function report(c: Cell): S["AIReport"] {
  const own = c.tasks.filter((t) => !t.parent);
  const ended = (t: Cell["tasks"][number]) => t.phase === "Succeeded" || t.phase === "Failed";
  const wrong = c.quiet ? undefined : own.find((t) => t.kind === "ask" && t.phase === "Succeeded");
  const failed = (t: Cell["tasks"][number]) => t.phase === "Failed" && !t.stopped;
  const score = (ts: Cell["tasks"]) => ({
    tasks: ts.length,
    helped: ts.filter((t) => t.phase === "Succeeded" && t !== wrong).length,
    failed: ts.filter(failed).length,
    stopped: ts.filter((t) => t.stopped).length,
    open: ts.filter((t) => !ended(t)).length,
    up: Math.floor(ts.filter((t) => t.kind === "ask" && t.phase === "Succeeded").length / 2),
    down: ts.filter((t) => t === wrong).length,
    spent: ts.reduce((s, t) => s + 0.03 + t.steps.length * 0.02, 0),
    tokens: ts.reduce((s, t) => s + 12_000 + t.steps.length * 9_000, 0),
    seconds: ts.some(ended) ? 180 : 0,
  });
  const kinds = [...new Set(own.map((t) => t.kind))];
  return {
    since: new Date(Date.now() - 30 * 864e5).toISOString(),
    days: 30,
    currency: "EUR",
    ...score(own),
    unpriced: [],
    purposes: kinds.map((kind) => ({ kind, ...score(own.filter((t) => t.kind === kind)) })).sort((x, y) => y.tasks - x.tasks),
    traces: c.apps.filter((a) => a.name === "langfuse").map((a) => ({ app: a.name, last: new Date(Date.now() - 6e5).toISOString() })),
    missed: own.filter((t) => t === wrong || failed(t)).map((t) => ({ task: t.name, kind: t.kind, app: t.app, at: t.finishedAt ?? t.createdAt, why: t === wrong ? ("down" as const) : ("failed" as const), said: t === wrong ? "I meant the other server, not this one." : t.result.slice(0, 300) })).sort((x, y) => y.at.localeCompare(x.at)),
  };
}

/** Answers /v0/ai/report, /v0/me/app-keys for everyone and /v0/models/tokens; undefined for any other path. */
export function ai(c: Cell, role: string, method: string, a: string | undefined, b: string | undefined, d: string | undefined, body: Record<string, unknown>): { answer: unknown } | undefined {
  if (a === "models" && b === "tokens" && method === "GET" && role !== "none") return { answer: tokens(c) };
  if (a === "ai" && b === "report" && method === "GET" && role === "admin") return { answer: report(c) };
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
