// Backups in plain words (E-552): the head, the nights and what each night
// can bring back, the restore tests. Pure, so every number is the
// platform's and the logic is tested.
import type { components } from "../../lib/api/schema";
import type { Change } from "../../lib/change.ts";
import { incomplete, kindTitle } from "../../lib/backup.ts";
import { lastBackup } from "../../lib/home.ts";
import { list, plural } from "../../lib/text.ts";
import { day, dayIn, onDay } from "../../lib/time.ts";
import { nights as strip, went, type NightState } from "../start.ts";

type S = components["schemas"];
type App = S["App"];
type Backup = S["Backup"];
type Gap = S["BackupGap"];
type Target = S["BackupTarget"];

const DAY = 864e5;
const clock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });
/** What a person reads of a failure: the platform's sentences, without the evidence after "Details:". */
export const plainOf = (message?: string) => (message ?? "").split(" Details:")[0]!.trim();
/** A reason as a sentence: a capital first, a full stop last, the evidence after "Details:" kept as it is. */
export function sentenceOf(message?: string): string {
  const [said = "", raw] = (message ?? "").split(/ Details: (.*)$/s);
  const t = said.trim();
  return (t ? `${t[0]!.toUpperCase()}${t.slice(1)}${/[.!?]$/.test(t) ? "" : "."}` : "It gave no reason.") + (raw ? ` Details: ${raw}` : "");
}
/** A failure in our own words, with the cause right after what happened: that is what one reads and hears next.
 * What an outside server or an app answered stays apart after "Details:". Failure hands all of it to the agent as quoted data. */
export function quoted(said: string, message?: string) {
  if (!message?.trim()) return said;
  const [, what = said, then = ""] = /^(.*?[.?!])(?: (?=\p{Lu})(.*))?$/su.exec(said) ?? [], [cause = "", raw] = sentenceOf(message).split(/ Details: (.*)$/s);
  return [what, cause, then].filter(Boolean).join(" ") + (raw ? ` Details: ${raw}` : "");
}
/** Why the place outside takes nothing: the cell's plain words where it has them (E-907). */
export const causeOf = (t: Target | undefined, message?: string) => (message?.trim() ? sentenceOf(plainOf(message)) : `${t ? kindTitle(t) : "The target"} did not answer the last check.`);
/** A place that did not pass its check, as Failure reads it. */
export const checkFailed = (target: string, message?: string) => quoted(`${target} did not pass its check. Nothing was added: fix it and try again.`, message);
/** "today at 5:00", "yesterday at 5:00", "Fri, 4 Dec at 5:00". */
export const when = (iso: string, now = Date.now()) => `${dayIn(iso, now)} at ${clock(iso)}`;
/** A copy's time as a tag: "3:04" today, else the day ("yesterday", "Mon, 7 Dec"). */
export const stamp = (iso: string, now = Date.now()) => (new Date(iso).toDateString() === new Date(now).toDateString() ? clock(iso) : dayIn(iso, now));
export const running = (b: Backup) => b.phase === "" || b.phase === "Pending" || b.phase === "Running";
/** Apps the platform backs up: not a person's own app, not a copy (E-189, E-318). */
export const backedUp = (a: App) => !a.owner && !a.copyOf;
const at = (b: Backup) => b.completedAt ?? b.createdAt;

export type Night = { at: number; state: NightState; label: string; backups: Backup[] };

/** The last nights, oldest first, as the Start tile shows them, each with its backups. */
export function nightsOf(backups: Backup[], now = Date.now(), n = 14, apps?: App[]): Night[] {
  const real = now;
  // Tonight's backup has not run yet while the last one is under a day old:
  // the strip ends with last night instead of a night that is not over.
  const today = new Date(now).toDateString();
  const fresh = backups.some((b) => b.phase === "Completed" && now - Date.parse(at(b)) < DAY);
  if (fresh && !backups.some((b) => new Date(at(b)).toDateString() === today)) now -= DAY;
  const s = strip(backups, real, n, apps);
  return s.map((x, j) => {
    const t = now - (s.length - 1 - j) * DAY;
    const key = new Date(t).toDateString();
    return { ...x, at: t, backups: backups.filter((b) => new Date(at(b)).toDateString() === key) };
  });
}

/** What a night holds for each app: its backup that completed then, else the one that failed. */
type Kept = { app: App; ok?: Backup; failed?: Backup };
function keptOn(n: Night, apps: App[]): Kept[] {
  return apps.filter(backedUp).map((a) => {
    const own = n.backups.filter((b) => b.app === a.name).sort((x, y) => at(y).localeCompare(at(x)));
    return { app: a, ok: own.find((b) => b.phase === "Completed"), failed: own.find((b) => b.phase === "Failed") };
  });
}

/** When the platform tries a failed backup again, as the operator does it
 * (E-265, E-633): ten minutes after the first failure, then every four hours,
 * unless the schedule comes first. Undefined when only a person starts one. */
export function nextTry(failed: Backup, schedule: Gap["schedule"]): number | undefined {
  const every = { none: 0, hourly: 36e5, daily: DAY, weekly: 7 * DAY }[schedule];
  if (!every) return undefined;
  return Math.min(Date.parse(at(failed)) + (failed.reason === "retry" ? 4 * 36e5 : 6e5), Date.parse(failed.createdAt) + every);
}

const named = (apps: App[]) => list(apps.map((a) => a.title || a.name));

/** What a person wants to know of a night: which apps are backed up, which
 * are not (out) and when the platform tries again. An app that
 * was not there yet, or keeps nothing, is not missing. */
export function nightSays(n: Night, d: { apps: App[]; backups: Backup[]; gaps?: Gap[] }, now = Date.now()): { said: string; out: App[] } {
  const today = new Date(n.at).toDateString() === new Date(now).toDateString();
  const [is, are] = today ? ["is", "are"] : ["was", "were"];
  const gap = (a: App) => d.gaps?.find((g) => g.app === a.name);
  const older = (a: App) => d.backups.some((b) => b.app === a.name && b.phase === "Completed" && Date.parse(at(b)) < n.at);
  const newest = (a: App) => d.backups.filter((b) => b.app === a.name).sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0];
  // One that failed after the night's good one: not what the next copy needs today, no second try on a past night.
  const all = keptOn(n, d.apps).map((k) => (k.ok && k.failed && k.failed.createdAt > k.ok.createdAt ? (today ? { ...k, ok: undefined } : { ...k, failed: undefined }) : k));
  const ok = all.filter((k) => k.ok);
  const busy = today ? all.filter((k) => !k.ok && d.backups.some((b) => b.app === k.app.name && running(b))) : [];
  const rest = all.filter((k) => !k.ok && !busy.includes(k));
  // Nothing tried today and nothing amiss: its next backup is not due yet.
  const due = today ? rest.filter((k) => !k.failed && !gap(k.app) && older(k.app)) : [];
  // Installed within the hour: no copy yet, and nothing wrong.
  const fresh = today ? rest.filter((k) => gap(k.app)?.state === "new") : [];
  const out = rest.filter((k) => !due.includes(k) && !fresh.includes(k) && (today ? k.failed || older(k.app) || gap(k.app) : k.app.phase === "Paused" && !k.failed ? false : went(d.backups.filter((b) => b.app === k.app.name), n.at, now) === "out"));
  const total = ok.length + busy.length + due.length + fresh.length + out.length;
  if (!total) return { said: "No backup ran.", out: [] };

  const says: string[] = [];
  const late = ok.filter((k) => k.failed);
  const second = late.length ? `, ${named(late.map((k) => k.app))} after a second try` : "";
  // An app whose next backup is not due yet has a current one, as the page's head says.
  const safe = ok.length + due.length;
  if (due.length && (safe > 1 || ok.length)) {
    says.push(safe === total ? `${total === 2 ? "Both" : `All ${total}`} apps are backed up.` : `${safe} of ${total} apps ${safe === 1 ? "is" : "are"} backed up.`);
    const rest = due.length > 2 && ok.length ? `the other ${due.length} follow` : `${named(due.map((k) => k.app))} ${due.length === 1 ? "follows" : "follow"}`;
    says.push(ok.length ? `Today's backup is done for ${named(ok.map((k) => k.app))}${second}, ${rest} on schedule.` : `Today's backups follow on schedule.`);
  } else if (due.length) says.push(`${named(due.map((k) => k.app))} is backed up. Today's backup follows on schedule.`);
  else if (ok.length === total) says.push(total === 1 ? `${named([ok[0]!.app])} ${is} backed up${late.length ? ", after a second try" : ""}.` : `${total === 2 ? "Both" : `All ${total}`} apps ${are} backed up${second}.`);
  else if (ok.length) says.push(`${ok.length} of ${total} apps ${ok.length === 1 ? is : are} backed up${second}.`);
  if (fresh.length) says.push(`${named(fresh.map((k) => k.app))} ${fresh.length === 1 ? "is new, its first backup follows" : "are new, their first backups follow"}.`);
  if (busy.length) says.push(`${named(busy.map((k) => k.app))} ${busy.length === 1 ? "is" : "are"} being backed up now.`);
  if (out.length) {
    const who = named(out.map((k) => k.app));
    // Only the app's newest backup is tried again, also when midnight has passed since.
    const tries = out.flatMap((k) => {
      const last = newest(k.app);
      return last?.phase === "Failed" && (today || last === k.failed) ? (nextTry(last, gap(k.app)?.schedule ?? "daily") ?? []) : [];
    });
    const next = Math.min(...tries);
    const again = !tries.length ? "" : next <= now + 6e4 ? ", I try again in a moment" : `, I try again at about ${clock(new Date(next).toISOString())}`;
    says.push(`${who} ${out.length === 1 ? is : are} not${safe ? "" : " backed up"}${again}.`);
  }
  return { said: says.join(" "), out: out.map((k) => k.app) };
}

/** What the strip says above itself: every night fine, or which was not. */
export function stripLines(ns: Night[]): { title: string; caption: string } {
  if (!ns.length) return { title: "No backup yet", caption: "The first one comes as soon as an app runs; then a night appears here each day." };
  const miss = ns.filter((n) => n.state === "miss"), part = ns.filter((n) => n.state === "part"), late = ns.filter((n) => n.state === "late");
  const list = (ns: Night[]) => {
    const w = ns.map((n, i) => (i ? dayIn : day)(new Date(n.at).toISOString()));
    return w.length > 1 ? `${w.slice(0, -1).join(", ")} and ${w.at(-1)}` : w[0]!;
  };
  const tap = "Tap a night to see what it can bring back.";
  if (!miss.length && !part.length && !late.length) return { title: ns.length === 1 ? "Backed up last night" : `Backed up every night`, caption: tap };
  // Each night's own line names the app.
  if (!miss.length && part.length) return { title: "A backup every night, not always of every app", caption: `${list(part)}: an app is missing. ${tap}` };
  if (!miss.length) return { title: "Backed up every night", caption: `${list(late)}: a second try was needed. ${tap}` };
  return { title: `${plural(miss.length, "night")} without a backup`, caption: `${list(miss)}: nothing completed. ${tap}` };
}

/** Why an app is not backed up as it should be, in plain words. */
export function gapLine(g: Gap, now = Date.now()): string {
  const copy = g.lastCopy ? `the newest copy is from ${when(g.lastCopy, now)}` : "there is no copy yet";
  if (g.state === "failed") return `The last backup failed${g.failedAt ? ` ${when(g.failedAt, now)}` : ""}; ${copy}.`;
  if (g.state === "incomplete") return "The newest copy holds the data but not the app's keys, so a new cell may not open it. The next backup takes them along.";
  if (g.state === "new" && g.schedule !== "none") return "It is new, and its first backup comes as soon as it runs.";
  if (g.state === "late") return `It is late: ${copy}.`;
  return g.schedule === "none" ? "No copy yet, and no schedule: backups start only by hand." : "No copy since it was installed.";
}

export type Head = { title: string; sub: string; dot: "" | "warn" | "bad"; acting: boolean };

/** The page's one answer to "is everything backed up?". */
export function head(d: { apps: App[]; backups: Backup[]; target?: Target; gaps?: Gap[]; changes?: Change[] }, now = Date.now()): Head {
  const t = (app: string) => d.apps.find((a) => a.name === app)?.title || app;
  const names = (xs: { app: string }[]) => (xs.length === 1 ? t(xs[0]!.app) : plural(xs.length, "app"));
  if (d.target && !d.target.configured) return { title: "Nothing is backed up yet.", sub: "Choose a place outside the cell, and I back up everything every night.", dot: "bad", acting: false };
  const re = d.target?.recheck;
  if (re?.state === "failed" && re.target === d.target?.where) return { title: "The backups cannot reach their target.", sub: `${causeOf(d.target, re.message)} New backups wait until then.`, dot: "bad", acting: false };
  const restoring = (d.changes ?? []).filter((c) => c.action === "restore" && c.phase === "Running" && !c.path);
  if (restoring.length) return { title: `${names(restoring)} ${restoring.length === 1 ? "comes" : "come"} back from a backup.`, sub: `I am bringing ${restoring.length === 1 ? "it" : "them"} back now and check that ${restoring.length === 1 ? "it starts" : "they start"}. `, dot: "warn", acting: true };
  const busy = d.backups.filter(running);
  if (busy.length) return { title: busy.length === 1 ? `${t(busy[0]!.app)} is being backed up.` : `${busy.length} apps are being backed up.`, sub: "The apps keep running meanwhile.", dot: "warn", acting: true };
  const gaps = d.gaps ?? [];
  const bad = gaps.filter((g) => (g.state === "failed" || g.state === "none") && !g.running);
  if (bad.length) return { title: `${names(bad)} ${bad.length === 1 ? "is" : "are"} not backed up.`, sub: bad.length === 1 ? gapLine(bad[0]!, now) : "Each one says why below.", dot: "bad", acting: false };
  const late = lateOf(d.target);
  if (late.length) return { title: late.length === 1 ? `The copy to ${placeTitle(late[0]!)} is behind.` : `${late.length} copies of the backups are behind.`, sub: late.length === 1 ? lateLine(late[0]!, now) : "Each one says why below.", dot: "bad", acting: false };
  const soft = gaps.filter((g) => g.state === "late" || g.state === "incomplete");
  const last = lastBackup(d.backups);
  if (!last) return { title: "No backup yet.", sub: "The first one comes as soon as an app runs.", dot: "", acting: false };
  const fresh = gaps.filter((g) => g.state === "new" && !g.running);
  if (fresh.length && !soft.length) return { title: "Almost everything is backed up.", sub: fresh.length === 1 ? `${names(fresh)} is new, and its first backup comes as soon as it runs.` : `${names(fresh)} are new, and their first backups come as soon as they run.`, dot: "", acting: false };
  if (soft.length) return { title: "Almost everything is backed up.", sub: `${names(soft)}: ${soft.length === 1 ? gapLine(soft[0]!, now) : "a copy is late or lacks its keys."}`, dot: "warn", acting: false };
  return { title: "Everything is backed up.", sub: d.target && last.ok ? `The last copy is from ${when(last.at, now)}, and it lies outside this server. If the server breaks, I bring your data back from there.` : `Last backup ${when(last.at, now)}.`, dot: last.ok ? "" : "warn", acting: false };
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

/** What a place that is behind means for the backups. */
export const oneFewer = "The backups are safe, there is just one copy fewer than you set.";

/** Why a place is behind, in plain words. */
export function lateLine(p: Place, now = Date.now()): string {
  if (!p.copy?.copied) return `Nothing has reached it since it was added ${onDay(p.added, now)}. ${oneFewer}`;
  return `It lacks the backups since ${p.late ? when(p.late, now) : "a while"}. ${oneFewer}`;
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
  return { name, beside: output !== path.replace(/\/$/, "") };
}

/** A list in a sentence: "A", "A and B", "A, B and C". */
const and = (xs: string[]) => (xs.length > 1 ? `${xs.slice(0, -1).join(", ")} and ${xs.at(-1)}` : (xs[0] ?? ""));

/** What the section of copies says: where the backups are, and what needs a look. */
export function copiesLine(t?: Target): { statement: string; caption: string; need: boolean } {
  if (!t?.configured) return { statement: "Only in the cell", caption: "", need: true };
  const places = t.places ?? [];
  const failing = t.recheck?.state === "failed" && t.recheck.target === t.where;
  if (failing) return { statement: "Nothing gets to the copy outside", caption: `${causeOf(t, t.recheck?.message)} ${places.length ? `The copies in ${and(places.map(placeTitle))} stay as they were.` : "New backups wait until then."}`, need: true };
  if (!places.length) return { statement: "A copy outside the cell", caption: "", need: false };
  const n = places.length + 1;
  const failed = places.filter((p) => p.copy?.state === "failed");
  if (failed.length) return { statement: failed.length === 1 ? `The copy to ${placeTitle(failed[0]!)} failed` : `${failed.length} copies failed`, caption: "", need: true };
  return { statement: `In ${n} places outside the cell`, caption: "", need: false };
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
