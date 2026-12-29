// A month of AI spend as people read it (E-533): the running sum per day,
// where the month ends at this pace, the next budget a step up or down,
// and who an account of the model gateway is.
import type { components } from "./api/schema";

type Spend = components["schemas"]["ModelsSpend"];

/** The running sum of a list. */
function running(xs: number[]): number[] {
  let s = 0;
  return xs.map((x) => (s += x));
}

/** How many days the month has that the moment iso falls in, in zone. */
export function monthDays(iso: string, zone: string): number {
  const p = new Intl.DateTimeFormat("en", { timeZone: zone || "UTC", year: "numeric", month: "numeric" }).formatToParts(new Date(iso));
  const n = (t: string) => Number(p.find((x) => x.type === t)?.value);
  return new Date(Date.UTC(n("year"), n("month"), 0)).getUTCDate();
}

/**
 * Where the month ends at the pace of its full days: today is under way
 * and counts at least that pace. None before three full days, which say
 * too little.
 */
export function projection(days: number[], length: number): number | undefined {
  const full = days.slice(0, -1);
  if (full.length < 3) return undefined;
  const done = full.reduce((a, b) => a + b, 0);
  const pace = done / full.length;
  return done + Math.max(days.at(-1) ?? 0, pace) + pace * Math.max(0, length - days.length);
}

export type Month = {
  /** The running sum from the 1st to today. */
  sofar: number[];
  /** The running sum of last month. */
  last: number[];
  length: number;
  now: number;
  end?: number;
};

/** This month and the last of what AI costs. */
export function month(s: Spend): Month {
  const sofar = running(s.thisMonth.map((d) => d.all));
  const first = s.thisMonth[0]?.day;
  const length = first ? monthDays(first, s.timeZone) : 30;
  return { sofar, last: running(s.lastMonth.map((d) => d.all)), length, now: sofar.at(-1) ?? 0, end: projection(s.thisMonth.map((d) => d.all), length) };
}

// A budget moves in tens up to 200, in fifties up to 1000, in hundreds beyond.
const unit = (v: number) => (v < 200 ? 10 : v < 1000 ? 50 : 100);

/** The next budget a step up or down; 0 is none. */
export function step(v: number, up: boolean): number {
  if (up) {
    const u = unit(v);
    return Math.floor(v / u) * u + u;
  }
  if (v <= 0) return 0;
  const u = unit(v - 1e-6);
  return Math.max(0, Math.ceil(v / u) * u - u);
}

/** The first step at or above x: a budget that would hold it. */
export function cover(x: number): number {
  let v = step(0, true);
  while (v < x) v = step(v, true);
  return v;
}

export type Who = { kind: "agent" | "app" | "key" | "assistant" | "person" | "own" | "search" | "other"; name: string };

/**
 * Who an account of the model gateway is: cell-agent-<name> an agent,
 * app-<name> an app, client-<name> a key from outside, assistant-<person>
 * a person's assistant, person-<person> what they had made themselves, own-<person>/<app> a person's own app (counted per
 * person), cell-api the knowledge search.
 */
export function who(account: string): Who {
  const by: [string, Who["kind"]][] = [["cell-agent-", "agent"], ["app-", "app"], ["client-", "key"], ["assistant-", "assistant"], ["person-", "person"], ["own-", "own"]];
  for (const [p, kind] of by) if (account.startsWith(p)) return { kind, name: account.slice(p.length).split("/")[0]! };
  return account === "cell-api" ? { kind: "search", name: "" } : { kind: "other", name: account };
}

/** What money counts in until an admin picks another currency, as the API has it. */
export const CURRENCY = "USD";

/** One key per one who spends, across the API's lists. */
/** The sign of a currency before an amount: "$", "€". */
export const signOf = (currency: string) => new Intl.NumberFormat("en", { style: "currency", currency }).formatToParts(0).find((p) => p.type === "currency")?.value ?? currency;

export const whoKey = (w: Who) => `${w.kind}/${w.name}`;
