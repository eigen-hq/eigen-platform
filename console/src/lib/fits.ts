// Whether what somebody wants has room on the machines, and what helps when
// it has none: the API's one rule (POST /v0/room), said in the setup, in the
// catalog and after an install in the same words. Pure, for the tests.
import { money } from "./deploy.ts";
import type { components } from "./api/schema";
import { listed } from "./onboard.ts";
import { sizeOf } from "./room.ts";
import { SPOKEN } from "./spoken.ts";

export type RoomCheck = components["schemas"]["RoomCheck"];
export type Fit = RoomCheck["wishes"][number];
export type Way = RoomCheck["ways"][number];

export const waiting = (r: RoomCheck | undefined) => (r?.wishes ?? []).filter((w) => w.fits === "no");
/** What the others take that have room. */
export const takes = (r: RoomCheck | undefined) => (r?.wishes ?? []).reduce((n, w) => n + (w.fits === "no" ? 0 : (w.memory ?? 0)), 0);

/** None of the machines can ever run it, so more room does not start it. */
export const nowhere = (w: Pick<Fit, "code"> | undefined) => w?.code === "placement";
/** One more machine gives it no room: it needs the mail server, which runs on the first one only (E-797). */
export const onFirst = (w: Pick<Fit, "code"> | undefined) => w?.code === "first-machine";
const called = (w: Pick<Fit, "title" | "name" | "kind">) => (w.kind === "service" && w.name === "mail" ? "The mail server" : w.title || w.name);

/** "Files, Tasks and Wiki"; services of the cell are written small after the first: "Files and voice input". */
export const named = (x: Pick<Fit, "name" | "title" | "kind">[]) => listed(x.map((w, i) => (i && w.kind === "service" ? called(w).toLowerCase() : called(w))));

/** What has no room, as a headline. */
export function roomless(waits: Pick<Fit, "name" | "title" | "kind" | "code">[]): string {
  const names = named(waits), one = waits.length === 1;
  if (waits.every((w) => w.kind === "step")) return "The first machine is full right now.";
  if (waits.every(nowhere)) return `${names} ${one ? "has" : "have"} no machine to run on yet.`;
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
  // Enough in all, and still none for them.
  if (need <= left && waits.every(onFirst)) return "They send mail through your cell's mail server, and the first machine, the only one it runs on, has no room for it.";
  if (need <= left) return waits.some((w) => w.code === "spare") ? "With them less than a fifth of the memory would stay free, which the apps need when they get busy." : "Together the machines have enough memory, but none of them has enough in one piece.";
  return `Together they need ${sizeOf(need)} of memory, and ${takes(r) ? "beside the rest " : ""}only ${sizeOf(left)} are ${takes(r) ? "left" : "free"}.`;
}

/**
 * What one presses to make room, and what comes of it: "Pause Wiki", "Its
 * data stays, and it frees 512 MB."
 */
export function making(w: Way): { does: string; then: string } {
  const [does = "", ...rest] = w.text.replace(/\.$/, "").split(/\. (?=[A-Z])/);
  return { does: does.replace(SPOKEN.unneeded, ""), then: rest.length ? `${rest.join(". ")}.` : w.memory ? `It frees ${sizeOf(w.memory)}.` : "" };
}

/** What the machine that helps has to be, or costs. */
export function machineFor(w: Way): string {
  if (w.kind === "book") return `${w.price && w.currency ? `From about ${money(w.price, w.currency)} a month. ` : ""}You see what you get and what it costs before you pay.`;
  const least = [w.memory && `${sizeOf(w.memory)} of memory`, w.disk && `${sizeOf(w.disk)} of disk`].filter(Boolean).join(" and ");
  return least ? `Any server with Ubuntu and at least ${least} will do, rented or your own. It joins with one line.` : "It joins with one line, rented or your own.";
}

/** An install that stays noted until a machine has room for it. */
export const waitsForRoom = (c: { action: string; waitsFor?: string }) => c.action === "install" && c.waitsFor === "no-room";
