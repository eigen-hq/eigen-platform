// Whose own AI assistant does the agents' work (E-893), in words.
import type { components } from "./api/schema";
import { ago } from "./time.ts";
import { plural } from "./text.ts";

export type Duty = components["schemas"]["Duty"];

/** How often it comes, from the hours between its visits. */
export function often(hours: number): string {
  if (hours <= 1) return "every hour";
  if (hours < 20) return `about every ${hours} hours`;
  if (hours <= 28) return "once a day";
  const days = Math.round(hours / 24);
  return days >= 6 ? "about once a week" : `about every ${days} days`;
}

/** Whose it is: "Your assistant", "Anna's assistant". */
export const whose = (d: Pick<Duty, "by" | "yours">) => (d.yours ? "Your assistant" : `${(d.by ?? "").charAt(0).toUpperCase()}${(d.by ?? "").slice(1)}'s assistant`);

/** The state in one line, and what stands behind it. */
export function dutySays(d: Duty, now = Date.now()): { statement: string; last: string; work: string } {
  const who = whose(d), last = `Last here ${d.last ? ago(d.last, now) : "never"}`;
  if (d.late) return { statement: `${who} stays away`, last, work: d.waits ? `${plural(d.waits, "thing")} ${d.waits === 1 ? "waits" : "wait"} for it.` : "Nothing waits for it yet." };
  const did = d.done ? `${plural(d.done, "thing")} done so far` : "Nothing was to do yet";
  return { statement: `${who} comes by ${often(d.hours ?? 24)}`, last, work: `${did}${d.waits ? `, ${d.waits} ${d.waits === 1 ? "waits" : "wait"} for its next visit` : ""}.` };
}
