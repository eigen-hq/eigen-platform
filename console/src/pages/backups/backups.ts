// Backups in plain words (E-552): the head, the nights and what each night
// can bring back, the restore tests. Pure, so every number is the
// platform's and the logic is tested.
import type { components } from "../../lib/api/schema";
import type { Change } from "../../lib/change.ts";
import { incomplete, kindTitle } from "../../lib/backup.ts";
import { lastBackup } from "../../lib/home.ts";
import { plural } from "../../lib/text.ts";
import { day } from "../../lib/time.ts";
import { nights as strip } from "../start.ts";

type S = components["schemas"];
type App = S["App"];
type Backup = S["Backup"];
type Gap = S["BackupGap"];
type Target = S["BackupTarget"];

const DAY = 864e5;
const clock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });
/** "today", "yesterday", "on Fri, 4 Dec": a day inside a sentence. */
export function onDay(iso: string, now = Date.now()): string {
  const d = day(iso, now);
  return d === "Today" || d === "Yesterday" ? d.toLowerCase() : `on ${d}`;
}
/** What a person reads of a failure: the platform's sentences, without the evidence after "Details:". */
export const plainOf = (message?: string) => (message ?? "").split(" Details:")[0]!.trim();
/** A reason as a sentence: a capital first, a full stop last, the evidence after "Details:" kept as it is. */
export function sentenceOf(message?: string): string {
  const [said = "", raw] = (message ?? "").split(/ Details: (.*)$/s);
  const t = said.trim();
  return (t ? `${t[0]!.toUpperCase()}${t.slice(1)}${/[.!?]$/.test(t) ? "" : "."}` : "It gave no reason.") + (raw ? ` Details: ${raw}` : "");
}
/** A failure in our own words, with what an outside server or an app answered kept apart after "Details:".
 * Failure hands only that part to the agent as quoted data, so a server's answer never reads as the person's words. */
export const quoted = (said: string, message?: string) => (message?.trim() ? `${said} Details: ${message.trim()}` : said);
/** A place that did not pass its check, as Failure reads it. */
export const checkFailed = (target: string, message?: string) => quoted(`${target} did not pass its check. Nothing was added: fix it and try again.`, message);
/** "today at 5:00", "yesterday at 5:00", "Fri, 4 Dec at 5:00". */
export function when(iso: string, now = Date.now()): string {
  const d = day(iso, now);
  return `${d === "Today" || d === "Yesterday" ? d.toLowerCase() : d} at ${clock(iso)}`;
}
/** A copy's time as a tag: "3:04" today, else the day ("yesterday", "Mon, 7 Dec"). */
export function stamp(iso: string, now = Date.now()): string {
  const d = day(iso, now);
  return d === "Today" ? clock(iso) : d === "Yesterday" ? "yesterday" : d;
}
export const running = (b: Backup) => b.phase === "" || b.phase === "Pending" || b.phase === "Running";
/** Apps the platform backs up: not a person's own app, not a copy (E-189, E-318). */
export const backedUp = (a: App) => !a.owner && !a.copyOf;
const at = (b: Backup) => b.completedAt ?? b.createdAt;

export type Night = { at: number; state: "ok" | "late" | "miss"; label: string; backups: Backup[] };

/** The last nights, oldest first, as the Start tile shows them, each with its backups. */
export function nightsOf(backups: Backup[], now = Date.now(), n = 14): Night[] {
  // Tonight's backup has not run yet while the last one is under a day old:
  // the strip ends with last night instead of a night that is not over.
  const today = new Date(now).toDateString();
  const fresh = backups.some((b) => b.phase === "Completed" && now - Date.parse(at(b)) < DAY);
  if (fresh && !backups.some((b) => new Date(at(b)).toDateString() === today)) now -= DAY;
  const s = strip(backups, now, n);
  return s.map((x, j) => {
    const t = now - (s.length - 1 - j) * DAY;
    const key = new Date(t).toDateString();
    return { ...x, at: t, backups: backups.filter((b) => new Date(at(b)).toDateString() === key) };
  });
}

/** What a night holds for each app: its backup that completed then, else the one that failed. */
export type Kept = { app: App; ok?: Backup; failed?: Backup };
export function keptOn(n: Night, apps: App[]): Kept[] {
  return apps.filter(backedUp).map((a) => {
    const own = n.backups.filter((b) => b.app === a.name).sort((x, y) => at(y).localeCompare(at(x)));
    return { app: a, ok: own.find((b) => b.phase === "Completed"), failed: own.find((b) => b.phase === "Failed") };
  });
}

/** One line about a night: when it ran, how many apps, how long, what failed. */
export function nightLine(n: Night, apps: App[]): string {
  const k = keptOn(n, apps);
  const done = n.backups.filter((b) => b.phase === "Completed");
  if (!done.length) return n.backups.some(running) ? "running now" : n.backups.length ? "every backup failed" : "no backup ran";
  const first = done.map(at).sort()[0]!;
  const start = Math.min(...done.map((b) => Date.parse(b.createdAt)));
  const end = Math.max(...done.map((b) => Date.parse(at(b))));
  const minutes = Math.round((end - start) / 6e4);
  const got = k.filter((x) => x.ok).length;
  const failed = k.filter((x) => x.failed && !x.ok).length;
  const caught = k.filter((x) => x.failed && x.ok).length;
  return [
    `backed up at ${clock(first)}`,
    got === k.length ? `all ${plural(got, "app")}` : `${got} of ${plural(k.length, "app")}`,
    minutes > 0 && plural(minutes, "minute"),
    failed && `${failed} failed`,
    caught && `${caught} failed first, then caught up`,
  ]
    .filter(Boolean)
    .join(" · ");
}

/** What the strip says above itself: every night fine, or which was not. */
export function stripLines(ns: Night[]): { title: string; caption: string } {
  if (!ns.length) return { title: "No backup yet", caption: "The first one runs tonight; then a night appears here each day." };
  const miss = ns.filter((n) => n.state === "miss"), late = ns.filter((n) => n.state === "late");
  const name = (n: Night) => day(new Date(n.at).toISOString());
  const list = (ns: Night[]) => {
    const w = ns.map((n, i) => (i ? name(n).replace(/^(Today|Yesterday)$/, (x) => x.toLowerCase()) : name(n)));
    return w.length > 1 ? `${w.slice(0, -1).join(", ")} and ${w.at(-1)}` : w[0]!;
  };
  const tap = "Tap a night to see what it can bring back.";
  if (!miss.length && !late.length) return { title: ns.length === 1 ? "Backed up last night" : `Backed up every night`, caption: tap };
  if (!miss.length) return { title: "Backed up every night", caption: `${list(late)}: a backup failed first and was caught up. ${tap}` };
  return { title: `${plural(miss.length, "night")} without a backup`, caption: `${list(miss)}: nothing completed. ${tap}` };
}

/** Why an app is not backed up as it should be, in plain words. */
export function gapLine(g: Gap, now = Date.now()): string {
  const copy = g.lastCopy ? `the newest copy is from ${when(g.lastCopy, now)}` : "there is no copy yet";
  if (g.state === "failed") return `The last backup failed${g.failedAt ? ` ${when(g.failedAt, now)}` : ""}; ${copy}.`;
  if (g.state === "incomplete") return "The newest copy holds the data but not the app's keys, so a new cell may not open it. The next backup takes them along.";
  if (g.state === "late") return `It is late: ${copy}.`;
  return g.schedule === "none" ? "No copy yet, and no schedule: backups start only by hand." : "No copy since it was installed.";
}

export type Head = { title: string; sub: string; dot: "" | "warn" | "bad"; acting: boolean };

/** The page's one answer to "is everything backed up?". */
export function head(d: { apps: App[]; backups: Backup[]; target?: Target; gaps?: Gap[]; changes?: Change[] }, now = Date.now()): Head {
  const t = (app: string) => d.apps.find((a) => a.name === app)?.title || app;
  const names = (xs: { app: string }[]) => (xs.length === 1 ? t(xs[0]!.app) : plural(xs.length, "app"));
  if (d.target && !d.target.configured) return { title: "Nothing is backed up yet.", sub: "Backups need a place outside the cell. Until there is one, no app is copied.", dot: "bad", acting: false };
  const re = d.target?.recheck;
  if (re?.state === "failed" && re.target === d.target?.where) return { title: "The backups cannot reach their target.", sub: `${d.target ? kindTitle(d.target) : "The target"} did not answer the last check. New backups wait until it answers.`, dot: "bad", acting: false };
  const restoring = (d.changes ?? []).filter((c) => c.action === "restore" && c.phase === "Running" && !c.path);
  if (restoring.length) return { title: `${names(restoring)} ${restoring.length === 1 ? "comes" : "come"} back from a backup.`, sub: `I am bringing ${restoring.length === 1 ? "it" : "them"} back now and check that ${restoring.length === 1 ? "it starts" : "they start"}. You need not do anything.`, dot: "warn", acting: true };
  const busy = d.backups.filter(running);
  if (busy.length) return { title: busy.length === 1 ? `${t(busy[0]!.app)} is being backed up.` : `${busy.length} apps are being backed up.`, sub: "The apps keep running meanwhile. You need not do anything.", dot: "warn", acting: true };
  const gaps = d.gaps ?? [];
  const bad = gaps.filter((g) => (g.state === "failed" || g.state === "none") && !g.running);
  if (bad.length) return { title: `${names(bad)} ${bad.length === 1 ? "is" : "are"} not backed up.`, sub: bad.length === 1 ? gapLine(bad[0]!, now) : "Each one says why below.", dot: "bad", acting: false };
  const late = lateOf(d.target);
  if (late.length) return { title: late.length === 1 ? `The copy to ${placeTitle(late[0]!)} is behind.` : `${late.length} copies of the backups are behind.`, sub: late.length === 1 ? lateLine(late[0]!, now) : "Each one says why below.", dot: "bad", acting: false };
  const soft = gaps.filter((g) => g.state === "late" || g.state === "incomplete");
  const last = lastBackup(d.backups);
  if (!last) return { title: "No backup yet.", sub: "The first one runs tonight.", dot: "", acting: false };
  const n = d.target?.configured ? 1 + (d.target.places?.length ?? 0) : 0;
  const where = n ? `, in ${n === 1 ? "one place" : `${n} places`} outside the cell` : "";
  if (soft.length) return { title: "Almost everything is backed up.", sub: `${names(soft)}: ${soft.length === 1 ? gapLine(soft[0]!, now) : "a copy is late or lacks its keys."}`, dot: "warn", acting: false };
  return { title: "Everything is backed up.", sub: `Last backup ${when(last.at, now)}${last.ok ? ", complete" : ""}${where}.`, dot: last.ok ? "" : "warn", acting: false };
}

/** The restore tests (E-275): each app's last one, and those that could not run. */
export function tests(apps: App[]): { app: App; at: string; passed: boolean; message?: string }[] {
  return apps
    .filter((a) => backedUp(a) && a.restoreTest)
    .map((a) => ({ app: a, at: a.restoreTest!.at, passed: a.restoreTest!.passed, message: a.restoreTest!.message }))
    .sort((x, y) => y.at.localeCompare(x.at));
}

/** A backup the person may bring back or open as a copy: completed, in the target in use. */
export const restorable = (b?: Backup): b is Backup => !!b && b.phase === "Completed" && !b.formerTarget;
/** A copy needs the app's keys in the backup (E-501). */
export const copyable = (b?: Backup): b is Backup => restorable(b) && !incomplete(b);

// More than one place (E-565): the target holds the backups, each place a
// copy of them that the cell makes after the backups.
type Place = S["BackupPlace"];
export const placeTitle = (p: Place) => p.title || p.bucket || p.name;

/** A place's state in a few words, and whether it needs a look. */
export function placeTag(p: Place, now = Date.now()): { tag: string; bad?: boolean; behind?: boolean } {
  const c = p.copy;
  if (!c) return { tag: "first copy soon", behind: true };
  if (c.state === "failed") return { tag: "copy failed", bad: true };
  if (c.state === "copying") return { tag: c.copied ? "copying the newest" : "first copy running", behind: true };
  return c.current ? { tag: `complete, ${when(c.copied ?? c.ended ?? c.started, now)}` } : { tag: `behind since ${when(c.copied ?? c.started, now)}`, behind: true };
}

/** The places that have lacked a backup for more than a day (the API's late, E-570): fewer copies than the admin set. */
export const lateOf = (t?: Target) => (t?.places ?? []).filter((p) => !!p.late);

/** Why a place is behind, in plain words. */
export function lateLine(p: Place, now = Date.now()): string {
  const kept = "The backups are safe, there is just one copy fewer than you set.";
  if (!p.copy?.copied) return `Nothing has reached it since it was added ${onDay(p.added, now)}. ${kept}`;
  return `It lacks the backups since ${p.late ? when(p.late, now) : "a while"}. ${kept}`;
}

/** The folder a list of paths shares, without a trailing slash; "" when none. */
export function commonFolder(paths: string[]): string {
  if (!paths.length) return "";
  const parts = paths.map((p) => p.split("/").slice(0, -1));
  const first = parts[0]!;
  let n = first.length;
  for (const p of parts) {
    let i = 0;
    while (i < n && i < p.length && p[i] === first[i]) i++;
    n = i;
  }
  return first.slice(0, n).join("/");
}

/** Where a file came back, from the change's output: its name, and whether it took its own name (it was gone) or one next to the original. */
export function broughtAs(path: string, output?: string): { name: string; beside: boolean } | undefined {
  if (!output) return undefined;
  const name = output.split("/").pop()!;
  return { name, beside: output !== path };
}

/** A list in a sentence: "A", "A and B", "A, B and C". */
const and = (xs: string[]) => (xs.length > 1 ? `${xs.slice(0, -1).join(", ")} and ${xs.at(-1)}` : (xs[0] ?? ""));

/** What the section of copies says: where the backups are, and what needs a look. */
export function copiesLine(t?: Target): { statement: string; caption: string; need: boolean } {
  if (!t?.configured) return { statement: "Only in the cell", caption: "Without a place outside, a lost cell takes the data with it.", need: true };
  const places = t.places ?? [];
  const failing = t.recheck?.state === "failed" && t.recheck.target === t.where;
  if (failing) return { statement: "The copy outside does not answer", caption: `${kindTitle(t)} did not answer the last check. ${places.length ? `The copies in ${and(places.map(placeTitle))} stay as they were.` : "New backups wait until it answers."}`, need: true };
  if (!places.length) return { statement: "A copy outside the cell", caption: "Each backup leaves the cell, encrypted. A lost cell loses nothing that was backed up.", need: false };
  const n = places.length + 1;
  const failed = places.filter((p) => p.copy?.state === "failed");
  const local = places.filter((p) => p.local).map(placeTitle);
  const base = `${n === 2 ? "Two" : n === 3 ? "Three" : n} copies outside the cell, encrypted with your key.${local.length ? ` ${and(local)} ${local.length === 1 ? "stands" : "stand"} with you.` : ""}`;
  if (failed.length) return { statement: failed.length === 1 ? `The copy to ${placeTitle(failed[0]!)} failed` : `${failed.length} copies failed`, caption: `${base} The backups are safe in the others; I try again within the hour.`, need: true };
  const behind = places.filter((p) => placeTag(p).behind);
  return {
    statement: `In ${n} places outside the cell`,
    caption: `${base} If one place fails, ${n - 1} remain.${behind.length ? ` ${and(behind.map(placeTitle))} ${behind.length === 1 ? "catches" : "catch"} up after the newest backup.` : ""}`,
    need: false,
  };
}

/** A place's name for the API from what people call it: "Office NAS" is office-nas. */
export function placeName(title: string, taken: string[]): string {
  const base =
    title
      .toLowerCase()
      .normalize("NFKD")
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "")
      .slice(0, 26)
      .replace(/-+$/, "") || "place";
  let name = base;
  for (let i = 2; taken.includes(name); i++) name = `${base}-${i}`;
  return name;
}
