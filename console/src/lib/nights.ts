// How the nights of backups went (E-189), for the strip on the start page, an app's and the page of backups.
import { calls } from "./apps.ts";
import type { components } from "./api/schema";

type S = components["schemas"];
const DAY = 864e5;
const localDay = (t: number) => new Date(t).toDateString();

/** A night: ok, late (all of it, some only after a second try), part (an app is not in it), miss (none). */
export type NightState = "ok" | "late" | "part" | "miss";

const endOf = (b: S["Backup"]) => b.completedAt ?? b.createdAt;

/** How a day's backup of one app went, from all of its backups: out when the
 * app is not in it. Undefined when none was due, as far as its past tells. */
export function went(own: S["Backup"][], day: number, now = Date.now()): "ok" | "late" | "out" | undefined {
  const today = localDay(day) === localDay(now);
  const that = own.filter((b) => localDay(Date.parse(endOf(b))) === localDay(day)).sort((x, y) => endOf(x).localeCompare(endOf(y)));
  const ok = that.findLastIndex((b) => b.phase === "Completed"), failed = that.findIndex((b) => b.phase === "Failed");
  // One that failed after the day's good one leaves the app without a current copy today; a past night keeps its good one.
  if (ok >= 0) return today && that.slice(ok).some((b) => b.phase === "Failed") ? "out" : failed >= 0 && failed < ok ? "late" : "ok";
  if (failed >= 0) return "out";
  if (today || that.length) return undefined;
  // Nothing ran: missing only where the two before came a night apart, not for one backed up weekly or by hand.
  const [a, b] = own.filter((x) => x.phase === "Completed" && Date.parse(endOf(x)) < day).map((x) => Date.parse(endOf(x))).sort((x, y) => y - x);
  return a && b && a - b < 1.5 * DAY ? "out" : undefined;
}

/** The last nights, oldest first, from the first night anything was backed up.
 * With the apps, one that is gone counts no more, and a paused one is not missing. */
export function nights(backups: S["Backup"][], now = Date.now(), n = 14, apps?: S["App"][]): { state: NightState; label: string; day: string; /** Which apps are missing, when some are. */ out?: string }[] {
  // Tonight's backup has not run yet while the last one is under a day old:
  // the strip ends with last night instead of a night that is not over.
  const real = now;
  const early = backups.some((b) => b.phase === "Completed" && now - Date.parse(endOf(b)) < DAY) && !backups.some((b) => localDay(Date.parse(endOf(b))) === localDay(now));
  if (early) now -= DAY;
  const first = Math.min(...backups.map((b) => Date.parse(b.createdAt)));
  const by = new Map<string, S["Backup"][]>();
  for (const b of backups) by.set(b.app, [...(by.get(b.app) ?? []), b]);
  const known = apps && new Map(apps.map((a) => [a.name, a])), called = calls(apps ?? []).short;
  const out: ReturnType<typeof nights> = [];
  for (let i = n - 1; i >= 0; i--) {
    const day = now - i * DAY;
    if (!Number.isFinite(first) || (day < first && localDay(day) !== localDay(first))) continue;
    const that = backups.filter((b) => localDay(Date.parse(endOf(b))) === localDay(day));
    const how = [...by].filter(([a]) => !known || known.has(a)).map(([a, own]) => ({ a, is: known?.get(a)?.phase === "Paused" && !that.some((b) => b.app === a) ? undefined : went(own, day, real) }));
    const missing = how.filter((x) => x.is === "out").map((x) => called(x.a));
    const state: NightState = !that.some((b) => b.phase === "Completed") ? "miss" : missing.length ? "part" : how.some((x) => x.is === "late") ? "late" : "ok";
    const k = early ? i + 1 : i;
    const when = k === 0 ? "Today" : k === 1 ? "Yesterday" : `${k} days ago`;
    const gone = missing.length > 2 ? `${missing.length} apps` : missing.join(" and ");
    const say = { ok: "backed up", late: "backed up, after a second try", part: `backed up, except ${gone}`, miss: "no backup" }[state];
    out.push({ state, label: `${when}: ${say}`, day: localDay(day), ...(state === "part" ? { out: gone } : {}) });
  }
  return out;
}
