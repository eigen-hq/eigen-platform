// The words around a case in which people's data may have got out (E-1263).
import type { components } from "./api/schema";

export type Case = components["schemas"]["Breach"];

export const hoursLeft = (b: Case, now: number) => (Date.parse(b.dueAt) - now) / 3_600_000;

/** How long is left, as one says it. */
export function leftFor(b: Case, now: number): string {
  const h = hoursLeft(b, now);
  if (h <= 0) return "The 72 hours are over";
  if (h < 1) return "Less than an hour left";
  if (h < 48) return Math.floor(h) === 1 ? "One hour left" : `${Math.floor(h)} hours left`;
  return `${Math.floor(h / 24)} days and ${Math.floor(h % 24)} hours left`;
}

export function ended(b: Case): string {
  if (b.state === "reported") return b.informedAt ? "Reported, and the people know" : "Reported to the authority";
  return b.state === "notNeeded" ? "Closed, nobody had to be told" : "Open";
}
