// A case in which people's data may have got out, in words.
import type { components } from "./api/schema";
import type { Standing } from "../parts/Stand.svelte";
import { many } from "./words";

export type Case = components["schemas"]["Breach"];

/** How long is left of the 72 hours the law gives. */
export function left(b: Case, now = Date.now()): string {
  const h = Math.floor((Date.parse(b.dueAt) - now) / 3_600_000);
  if (Date.parse(b.dueAt) <= now) return "The 72 hours are over";
  if (h < 1) return "Less than an hour";
  return h < 48 ? many(h, "hour") : `${many(Math.floor(h / 24), "day")} and ${many(h % 24, "hour")}`;
}
export function stands(b: Case): Standing {
  if (b.advice.do === "inform") return { say: "Tell the people", tone: "look" };
  if (b.state === "reported") return { say: "Reported" };
  if (b.state === "notNeeded") return { say: "Closed" };
  return Date.parse(b.dueAt) - Date.now() < 24 * 3_600_000 ? { say: "Report it now", tone: "bad" } : { say: "Open", tone: "look" };
}
