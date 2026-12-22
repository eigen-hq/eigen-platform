// Whether what somebody wants has room on the machines, and what helps when
// it has none: the API's one rule (POST /v0/room), said in the setup, in the
// catalog and after an install in the same words. Pure, for the tests.
import { listed } from "./onboard.ts";
import { sizeOf } from "./room.ts";

export type Fit = { name: string; title: string; kind: "app" | "service"; memory?: number; disk?: number; fits: "yes" | "no" | "unknown"; tight?: boolean; stops?: string[]; code?: "memory" | "one-machine" | "disk" | "placement"; why?: string };
export type Way = { kind: "book" | "connect" | "remove" | "switchOff"; text: string; operation: string; target?: string; memory?: number; price?: number; currency?: string };
export type Room = { free: { memory: number; disk?: number }; wishes: Fit[]; ways: Way[] };

export const waiting = (r: Room | undefined) => (r?.wishes ?? []).filter((w) => w.fits === "no");
/** What the others take that have room. */
export const takes = (r: Room | undefined) => (r?.wishes ?? []).reduce((n, w) => n + (w.fits === "no" ? 0 : (w.memory ?? 0)), 0);

/** What has no room, as a headline. */
export function roomless(waits: { title: string; code?: Fit["code"] }[]): string {
  const names = listed(waits.map((w) => w.title)), one = waits.length === 1;
  if (waits.every((w) => w.code === "placement")) return `${names} ${one ? "has" : "have"} no machine to run on yet.`;
  return `${names} ${one ? "has" : "have"} no room yet.`;
}

/** Why, in one sentence with the numbers that decide. */
export function why(r: Room): string {
  const waits = waiting(r);
  if (waits.length === 1 && waits[0]!.why) return waits[0]!.why;
  if (waits.every((w) => w.code === "disk")) {
    const need = waits.reduce((n, w) => n + (w.disk ?? 0), 0);
    return `Together they need ${sizeOf(need)} of disk${r.free.disk === undefined ? ", more than is left." : `; ${sizeOf(r.free.disk)} are free.`}`;
  }
  const need = waits.reduce((n, w) => n + (w.memory ?? 0), 0), left = Math.max(0, r.free.memory - takes(r));
  return `Together they need ${sizeOf(need)} of memory; ${sizeOf(left)} ${takes(r) ? "would be left beside the rest" : "are free"}.`;
}
