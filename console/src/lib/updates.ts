// Updates of apps' versions (E-552, Updates): which ran, which run now,
// which come in the window and which wait for a person, all from the
// changes, the apps and the catalog. Other updates of an app (its memory,
// who opens it) are changes, not version updates, and stay out.
import type { components } from "./api/schema";
import { obj, open, type Change } from "./change.ts";
import type { Behind } from "./layers.ts";
import { ago, day } from "./time.ts";

type S = components["schemas"];

/** A change of an app's version. */
export const isVersion = (c: Change) => c.action === "update" && typeof obj(c.patch).version === "string";
export const versionOf = (c: Change) => String(obj(c.patch).version ?? "");
/** It takes a version back that somebody did not want: never told as an update (E-1341). */
export const goesBack = (c: Change) => isVersion(c) && !!c.undoes;
/** The version a person went back from, while the app runs the one before it; empty when nobody did. Changes newest first. */
export function leftBehind(changes: Change[], runs: string): string {
  const last = changes.find((c) => isVersion(c) && c.phase === "Succeeded");
  if (!last || !goesBack(last) || versionOf(last) !== runs) return "";
  const was = changes.find((c) => c.name === last.undoes);
  return was && isVersion(was) && !goesBack(was) && versionOf(was) !== runs ? versionOf(was) : "";
}
/** When a change ran, or was asked for while it has not. */
export const whenOf = (c: Change) => c.finishedAt ?? c.startedAt ?? c.createdAt;

/** Whether version a came after b. */
export const cameAfter = (a: string, b: string) => a.replace(/^v/, "").localeCompare(b.replace(/^v/, ""), "en", { numeric: true }) > 0;

/** How an app that runs a version gets new ones from the catalog, in a person's words; null for one from elsewhere. What it runs already is no news, also when someone took it early. */
export function releases(e: S["App"]["catalog"], auto: boolean, runs = "", now = Date.now()) {
  if (!e) return null;
  const f = e.follows;
  if (!f) return { title: "From the catalog", note: "Its new versions come with updates of the platform." };
  const line = e.version.replace(/^v/, "").split(".");
  const which = f.rule === "releases" ? "Every release" : f.rule === "minor" ? `Every release of version ${line[0]}` : `Every release of ${line.slice(0, 2).join(".")}`;
  const out = f.afterDays ? `, once it is out for ${f.afterDays === 1 ? "a day" : `${f.afterDays} days`}` : ", as soon as it is out";
  const looked = f.lookedAt ? `I looked ${ago(f.lookedAt, now)}.` : "I look every hour.";
  const day = f.from && new Date(f.from).toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short" });
  const known = f.waiting || f.version;
  return {
    title: "From its project",
    note: `${which}${out}. ${looked}`,
    waiting: f.waiting && cameAfter(f.waiting, runs) ? { title: `${f.waiting} is out`, note: auto ? `I give it time to prove itself and take it from ${day}. You can take it now below.` : "It holds its version, so nothing happens until you take it below." } : undefined,
    beyond: f.newest && f.newest !== known && cameAfter(f.newest, runs) ? { title: `${f.newest} is out as well`, note: "A bigger step. It comes with the catalog, once its way over is checked." } : undefined,
    unread: f.unread ? { note: "Whether a newer one is out, I do not know right now. I ask again within the hour.", raw: f.unread } : undefined,
  };
}

/** A failed update that never changed the app: its backup or its start did not work, so it is tried again (E-910). */
export const neverRan = (c: Change) => c.phase === "Failed" && !c.checkedFrom;

/** Apps the catalog has a newer version for, without an update asked or running. Only an app from the catalog has one (E-636); own apps and copies follow their own source. */
export function behind(apps: S["App"][], changes: Change[]): Behind[] {
  return apps.flatMap((a) => {
    if (a.owner || a.copyOf || !a.catalog?.newer) return [];
    const to = a.catalog.version;
    const mine = changes.filter((c) => c.app === a.name && isVersion(c));
    if (mine.some(open)) return [];
    const tried = mine.some((c) => versionOf(c) === to && c.phase === "RolledBack");
    return [{ app: a.name, title: a.title || a.name, from: a.runningVersion || a.version, to, auto: obj(a.spec).autoUpdate === true, tried }];
  });
}

/** The version updates that did not work and that no later one of the same app made good. One whose app is gone needs nobody. */
export function stuck(changes: Change[], now = Date.now(), days = 7): Change[] {
  const latest = new Map<string, Change>();
  for (const c of changes.filter(isVersion).filter((c) => !c.gone && !open(c) && c.phase !== "Rejected")) {
    const was = latest.get(c.app);
    if (!was || whenOf(c) > whenOf(was)) latest.set(c.app, c);
  }
  return [...latest.values()].filter((c) => (c.phase === "RolledBack" || c.phase === "Failed") && now - Date.parse(whenOf(c)) < days * 86_400_000);
}

export type Plan = S["PendingUpdate"];

/** When an update may start, in words: "now", "tonight at 01:00", "Sat night at 01:00". */
export function runsIn(runsAt: string, now = Date.now()): string {
  const t = Date.parse(runsAt);
  if (t - now < 5 * 60_000) return "now, the window is open";
  const hhmm = new Date(t).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
  // From a week on, a weekday alone would name the wrong one.
  if (t - now > 6 * 86_400_000) return `${day(runsAt, now)} at ${hhmm}`;
  const night = later(runsAt);
  return `${night === later(new Date(now).toISOString()) ? "tonight" : night} at ${hhmm}`;
}
export type Item = { id: string; app: string; kind: "done" | "failed" | "run" | "plan" | "wait"; version: string; at?: string; change?: Change; behind?: Behind; plan?: Plan };
export type Slot = { key: string; label: string; when: "past" | "now" | "next" | "later" | "wait"; items: Item[] };

/** The night a postponed update runs, as the slot says it: "Sat night". A window that opens after midnight belongs to the evening before. */
const later = (runsAt: string) => {
  const d = new Date(runsAt);
  if (d.getHours() < 12) d.setDate(d.getDate() - 1);
  return `${d.toLocaleDateString("en", { weekday: "short" })} night`;
};

/**
 * The week of updates as slots, left to right: the four days before, today
 * with what runs now, the next window, and what waits for a person. An
 * app that takes the catalog's version by itself comes in the window; one
 * that holds its version waits. One an admin postponed comes in a slot of
 * its own, on the day the platform says it runs (plans, from /v0/updates).
 */
export function timeline(changes: Change[], held: Behind[], window: string, now = Date.now(), plans: Plan[] = []): Slot[] {
  const midnight = new Date(now);
  midnight.setHours(0, 0, 0, 0);
  const dayStart = (back: number) => {
    const d = new Date(midnight);
    d.setDate(d.getDate() - back);
    return d.getTime();
  };
  const versions = changes.filter(isVersion);
  const ended = versions.filter((c) => c.phase === "Succeeded" || c.phase === "RolledBack" || c.phase === "Failed");
  const item = (c: Change, kind: Item["kind"]): Item => ({ id: c.name, app: c.app, kind, version: versionOf(c), at: whenOf(c), change: c });
  const endedOn = (from: number, to: number) =>
    ended
      .filter((c) => {
        const t = Date.parse(whenOf(c));
        return t >= from && t < to;
      })
      .map((c) => item(c, c.phase === "Succeeded" ? "done" : "failed"));
  const past: Slot[] = [4, 3, 2, 1].map((back) => ({
    key: `d${back}`,
    label: back === 1 ? "Yesterday" : new Date(dayStart(back)).toLocaleDateString("en", { weekday: "short" }),
    when: "past",
    items: endedOn(dayStart(back), dayStart(back - 1)),
  }));
  const runs = versions.filter((c) => c.phase === "Running" || c.phase === "Pending" || c.phase === "").map((c) => item(c, "run"));
  const planOf = (b: Behind) => plans.find((p) => p.app === b.app);
  const behindItem = (b: Behind, kind: Item["kind"]): Item => ({ id: `behind/${b.app}`, app: b.app, kind, version: b.to, behind: b, plan: planOf(b) });
  const postponed = held.filter((b) => b.auto && !b.tried && planOf(b)?.state === "postponed");
  // Without a place for its backup none can start: it waits for one (E-910).
  const placeless = held.filter((b) => b.auto && !b.tried && planOf(b)?.state === "noBackup");
  const nights = [...new Set(postponed.map((b) => later(planOf(b)!.runsAt!)))];
  return [
    ...past,
    { key: "today", label: "Today", when: "now", items: [...endedOn(midnight.getTime(), Infinity), ...runs] },
    // A version that went back once is not tried again by itself: it waits.
    { key: "next", label: window, when: "next", items: held.filter((b) => b.auto && !b.tried && !postponed.includes(b) && !placeless.includes(b)).map((b) => behindItem(b, "plan")) },
    ...nights.map((n): Slot => ({ key: `later/${n}`, label: n, when: "later", items: postponed.filter((b) => later(planOf(b)!.runsAt!) === n).map((b) => behindItem(b, "plan")) })),
    {
      key: "wait",
      label: "Waits for you",
      when: "wait",
      items: [...versions.filter((c) => c.phase === "WaitingForApproval").map((c) => item(c, "wait")), ...held.filter((b) => !b.auto || b.tried || placeless.includes(b)).map((b) => behindItem(b, "wait"))],
    },
  ];
}

/** The day of an update in the small line under its app, where a weekday has no room: "today", "yesterday", "21 Dec". */
export const dayUnder = (iso: string, said: string) => (/\d/.test(said) ? new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short" }).replace(" ", "\u00a0") : said);
