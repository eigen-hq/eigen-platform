// The words and choices of the Databases page (E-534, E-552, E-577).
import { headline, type Change } from "../../lib/change";
import type { components } from "../../lib/api/schema";

type S = components["schemas"];
export type Db = S["Database"];
export type Client = S["DatabaseClient"];

export const when = (t: number | string) => new Date(t).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

/** The stretches a database goes back to, the one it writes to now up to this minute. */
export const reaches = (x: Db, now = Date.now()) => x.restore.map((s) => ({ from: Date.parse(s.from), to: s.now ? now : Date.parse(s.to) }));
export const within = (x: Db, t: number, now = Date.now()) => reaches(x, now).some((s) => t >= s.from && t <= s.to);

/** Who may do what from where, with a tool's login. */
export const reach = (c: Client) => `${c.write ? "reads and changes" : "reads"}, ${c.public ? "from the internet" : "from the cell's network"}`;

/**
 * Moments a person means when something broke: an hour ago, this morning,
 * yesterday evening, and the minute before the app's latest changes.
 */
export function moments(x: Db, changes: Change[], title: string, now = Date.now()): { at: number; label: string }[] {
  const clock = (days: number, hour: number) => new Date(now).setHours(hour, 0, 0, 0) - days * 864e5;
  const before = changes
    .filter((c) => c.app === x.app && c.action === "update" && c.startedAt && c.phase === "Succeeded")
    .sort((a, b) => b.startedAt!.localeCompare(a.startedAt!))
    .slice(0, 1)
    .map((c) => ({ at: Date.parse(c.startedAt!) - 6e4, label: `Before: ${headline(c, title)}` }));
  return [{ at: now - 36e5, label: "An hour ago" }, { at: clock(0, 8), label: "This morning at eight" }, { at: clock(1, 17), label: "Yesterday at five" }, ...before]
    .map((m) => ({ ...m, at: Math.floor(m.at / 6e4) * 6e4 }))
    .filter((m) => m.at < now - 6e4 && within(x, m.at, now));
}
