// The round an agent makes by itself (E-891), in words.
import type { components } from "./api/schema";
import { whenAt } from "./time.ts";
import { word } from "./soul.ts";

export type Rounds = components["schemas"]["Rounds"];
type Letter = NonNullable<Rounds["letter"]>;

export const RHYTHMS: [Rounds["every"], string][] = [["day", "Daily"], ["week", "Weekly"], ["month", "Monthly"], ["off", "When I ask"]];

const STATEMENT: Record<Rounds["every"], string> = {
  day: "I look after everything each morning",
  week: "I look after everything each Monday",
  month: "I look after everything once a month",
  off: "I look after everything when you ask me to",
};

/** The section's statement, and when the next round comes or why none does. */
export function rhythm(r: Rounds, now = Date.now()): { statement: string; next: string } {
  const next = r.next ? `The next time ${whenAt(r.next, now)}. A warning never waits for it.` : r.every === "off" ? "Warnings I handle at once in any case." : (r.why ?? "");
  return { statement: STATEMENT[r.every], next };
}

/** What a letter holds, before one opens it. */
export const letterLine = (l: Letter) => (l.recommends ? `I recommend ${word(l.recommends)} ${l.recommends === 1 ? "thing" : "things"}.` : "Nothing for you to do.");

/** The letter a person read last, on this device: from then on it is no news. */
const KEY = (user: string) => `cell.start.letter.${user}`;
export const lastRead = (user: string) => localStorage.getItem(KEY(user)) ?? "";
export const markRead = (user: string, task: string) => localStorage.setItem(KEY(user), task);

/** The line on Start about a letter not read yet, a week at most: then it is no news. */
export function unread(r: Rounds | undefined, read: string, now = Date.now()): { line: string; task: string } | null {
  const l = r?.letter;
  if (!l || l.task === read || now - Date.parse(l.at) > 7 * 864e5) return null;
  return { line: l.recommends ? `I looked after everything and recommend ${word(l.recommends)} ${l.recommends === 1 ? "thing" : "things"}.` : "I looked after everything, and all is well.", task: l.task };
}
