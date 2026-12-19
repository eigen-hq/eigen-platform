// The agents' manner in words and pictures (E-554 to E-557): quiet hours
// as a day, an offer of what an agent learned as a question. Pure, so the
// tests run under node.
import type { components } from "./api/schema";

type Offer = components["schemas"]["LearningOffer"];

/** An hour as a clock shows it: 18:00, 08:00, and 20.5 as 20:30. */
export const hh = (h: number) => {
  const m = ((Math.round(h * 60) % 1440) + 1440) % 1440;
  return `${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
};

/** The quiet parts of a day as [from, until) hours; the same hour twice is none, and quiet past midnight wraps. */
export function quiet(from: number, until: number): [number, number][] {
  if (from === until) return [];
  const parts: [number, number][] = from < until ? [[from, until]] : [[0, until], [from, 24]];
  return parts.filter(([a, b]) => b > a);
}

/** The hour now in a time zone, with minutes as a fraction: 14.5 at half past two. */
export function hourIn(timeZone: string, now = new Date()): number {
  try {
    const p = new Intl.DateTimeFormat("en-GB", { timeZone, hour: "numeric", minute: "numeric", hourCycle: "h23" }).formatToParts(now);
    const n = (t: string) => Number(p.find((x) => x.type === t)?.value ?? 0);
    return n("hour") + n("minute") / 60;
  } catch {
    // A zone the browser does not know: its own clock is the nearest guess.
    return now.getHours() + now.getMinutes() / 60;
  }
}

const WORDS = ["no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"];
/** A count as a person says it: "two", "13". */
export const word = (n: number) => WORDS[n] ?? String(n);
export const Word = (n: number) => word(n)[0]!.toUpperCase() + word(n).slice(1);

const name = (a: string) => a[0]!.toUpperCase() + a.slice(1);
/** A sentence of the API that starts with an agent's name, as a sentence starts. */
export const sentence = (t: string) => (t ? name(t) : t);

/** What an offer asks and what each answer sets (askFirst for the agent's kind). */
export function offerWords(o: Offer): { title: string; question: string; why: string; yes: string; no: string; take: boolean; keep: boolean; taken: string } {
  const A = name(o.agent);
  const does = o.kind === "update" ? "updates" : "restarts";
  const title = `${o.kind === "update" ? "Updates" : "Restarts"} by ${A}`;
  if (o.offer === "alone")
    return { title, question: `I would let ${A} ${o.kind} apps alone.`, why: `An admin said yes ${times(o.count)}. Only what can be undone.`, yes: `${name(o.kind)} alone`, no: "Keep asking", take: false, keep: true, taken: `${A} now ${does} apps alone where it can be undone.` };
  return { title, question: `${A} should ask before it ${does} an app.`, why: `An admin undid it ${times(o.count)}.`, yes: "Ask me first", no: "Keep it as it is", take: true, keep: false, taken: `${A} now asks you first.` };
}
const times = (n: number) => (n === 1 ? "once" : n === 2 ? "twice" : `${n} times`);
