// Whether what somebody wants has room on the machines, and what helps when
// it has none: the API's one rule (POST /v0/room), said in the setup, in the
// catalog and after an install in the same words. Pure, for the tests.
import type { components } from "./api/schema";
import { listed } from "./onboard.ts";
import { sizeOf } from "./room.ts";

export type RoomCheck = components["schemas"]["RoomCheck"];
export type Fit = RoomCheck["wishes"][number];
export type Way = RoomCheck["ways"][number];

export const waiting = (r: RoomCheck | undefined) => (r?.wishes ?? []).filter((w) => w.fits === "no");
/** What the others take that have room. */
export const takes = (r: RoomCheck | undefined) => (r?.wishes ?? []).reduce((n, w) => n + (w.fits === "no" ? 0 : (w.memory ?? 0)), 0);

/** "Files, Tasks and Wiki"; services of the cell are written small after the first: "Files and voice input". */
export const named = (x: Pick<Fit, "title" | "kind">[]) => listed(x.map((w, i) => (i && w.kind === "service" ? w.title.toLowerCase() : w.title)));

/** What has no room, as a headline. */
export function roomless(waits: Pick<Fit, "title" | "kind" | "code">[]): string {
  const names = named(waits), one = waits.length === 1;
  if (waits.every((w) => w.code === "placement")) return `${names} ${one ? "has" : "have"} no machine to run on yet.`;
  return `${names} ${one ? "has" : "have"} no room yet.`;
}

/** Why, in one sentence with the numbers that decide. */
export function why(r: RoomCheck): string {
  const waits = waiting(r);
  if (waits.length === 1 && waits[0]!.why) return waits[0]!.why;
  if (waits.every((w) => w.code === "disk")) {
    const need = waits.reduce((n, w) => n + (w.disk ?? 0), 0);
    return `Together they need ${sizeOf(need)} of disk, and ${r.free.disk === undefined ? "that is more than is left" : `only ${sizeOf(r.free.disk)} are free`}.`;
  }
  const need = waits.reduce((n, w) => n + (w.memory ?? 0), 0), left = Math.max(0, r.free.memory - takes(r));
  return `Together they need ${sizeOf(need)} of memory, and ${takes(r) ? "beside the rest " : ""}only ${sizeOf(left)} are ${takes(r) ? "left" : "free"}.`;
}

/** An install that stays noted until a machine has room for it. */
export const waitsForRoom = (c: { action: string; waitsFor?: string }) => c.action === "install" && c.waitsFor === "no-room";
