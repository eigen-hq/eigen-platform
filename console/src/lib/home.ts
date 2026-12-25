// The Home overview in plain words: what the headline says, how many
// people can open each app, and when the cell last backed up.
import type { components } from "./api/schema";
import { ended, headline, open } from "./change.ts";
import type { Finding } from "./finding.ts";
import { appStatus, tagTone } from "./phase.ts";
import { plain } from "./prose.ts";
import { needsYou } from "./rights.ts";
import { itemPath } from "./route.ts";
import { task, type Task } from "./task.ts";
import { plural } from "./text.ts";

type App = components["schemas"]["App"];
type Change = components["schemas"]["ChangeRequest"];
type User = components["schemas"]["User"];
type Group = components["schemas"]["Group"];
type Backup = components["schemas"]["Backup"];

/** How many people can open an app: everyone, or the members of its groups. */
export function reach(app: App, people: User[], groups: Group[]): number {
  if (app.open || app.groups.length === 0) return people.length;
  const names = new Set(people.map((p) => p.username));
  const members = new Set(groups.filter((g) => app.groups.includes(g.name)).flatMap((g) => g.members));
  return [...members].filter((m) => names.has(m)).length;
}

/** Whether people can use the app now: its last health check passed. A paused app is as asked, but nobody uses it (E-569). */
export const isUp = (a: App) => a.phase !== "Paused" && a.conditions.some((c) => c.type === "Ready" && c.status === "True");

/** Runs, and only the certificate of its address is missing: the platform asks for it by itself (E-477). */
export const waitsForCert = (a: App) => a.conditions.some((c) => c.type === "Ready" && c.status === "False" && !!c.reason?.startsWith("Certificate"));

/** Runs, and only the sign-in in front of it starts anew, as after a change of who may open it: over by itself within minutes (E-75). */
export const startsAgain = (a: App) => a.phase === "Ready" && a.conditions.some((c) => c.type === "Ready" && c.status === "False" && c.reason === "LoginProxyPending");

/** What needs a look: the platform waits out the time an app may take before
 * it says NeedsAttention, so until then a check that fails is a moment of a
 * start, not a fault. A certificate held up says so at once. */
export const faults = (a: App) => (a.phase === "NeedsAttention" || waitsForCert(a) ? a.conditions.filter((c) => c.status === "False" && c.message) : []);

/** Down: the platform gave up on it and its health check fails. NeedsAttention
 * alone can also mean a failed change on an app that still runs. */
export const isDown = (a: App) => a.phase === "NeedsAttention" && !isUp(a) && !waitsForCert(a);

/** Down before it ever ran: a new app whose start failed. Nobody lost anything
 * that worked. */
const neverRan = (a: App) => isDown(a) && !a.runningVersion;
export const downSaid = (a: App, name: string) => (neverRan(a) ? `${name} did not start.` : `${name} is down.`);

/** An app's state for people: down and silent come from its health check. */
export function appState(a: App): { label: string; tone: "ok" | "wait" | "bad" | "none" } {
  // Cut off for a malicious package (E-463): what else it does follows from that.
  if (a.cutOff) return { label: "Cut off", tone: "bad" };
  if (isDown(a)) return { label: neverRan(a) ? "Did not start" : "Down", tone: "bad" };
  if (waitsForCert(a) && a.phase !== "Removing") return { label: "Waits for certificate", tone: "wait" };
  if (startsAgain(a)) return { label: "Starting again", tone: "wait" };
  if (a.phase === "Ready" && !isUp(a)) return { label: "Not answering", tone: "wait" };
  return appStatus(a.phase);
}

const busy: Partial<Record<App["phase"], string>> = {
  "": "is starting", Installing: "is installing", Updating: "is updating", RollingBack: "is rolling back", Restoring: "is coming back from a backup", Removing: "is being removed",
};

/** Where the cell stands: it needs the admin, the platform is busy with it, or all is well. */
type Mood = "you" | "busy" | "good";
/** Its headline; well when everything runs, empty when there is no app yet. */
type Hero = { lines: [string, string]; mood: Mood; well?: true; empty?: true };

/** The two lines at the top of Home and where the cell stands; problems counts what the platform found under the apps. */
/** hero answers "is everything fine?". planned, when set, is planned work
 * on a machine and what it is in a sentence (E-421): what is down then is
 * expected. others counts what else waits for the person, such as an
 * agent's question. agents says whether there is a model for one to look. */
export function hero(apps: App[], changes: Change[], title: (app: string) => string, problems = 0, planned?: { machine: string; apps: string[]; line: string }, others = 0, agents = true): Hero {
  const waiting = changes.filter((c) => c.phase === "WaitingForApproval");
  const needs = waiting.length + others;
  const wait = others ? `${plural(needs, "thing waits", "things wait")} for you.` : waiting.length ? `${plural(waiting.length, "change waits", "changes wait")} for your OK.` : "";
  const fixFor = (a: App) => waiting.some((c) => c.app === a.name);
  const name = (list: App[]) => title(list[0]!.name);
  const cut = apps.filter((a) => a.cutOff);
  if (cut.length)
    return {
      lines: [cut.length === 1 ? `${name(cut)} is cut off from the network.` : `${cut.length} apps are cut off from the network.`, `${cut.length === 1 ? "It brought" : "They brought"} a malicious package: see what to change.`],
      mood: "you",
    };
  const down = apps.filter(isDown);
  // An app the planned work takes down is expected; a problem that counts is not.
  // Apps on a machine with planned work wait for it; anything else that
  // needs a person comes first.
  if (planned && !problems) {
    const out = apps.filter((a) => planned.apps.includes(a.name) && !isUp(a));
    const rest = hero(apps.filter((a) => !out.includes(a)), changes, title, 0, undefined, others, agents);
    if (!rest.well && apps.length) return rest;
    const on = `planned work on ${planned.machine}`;
    const first = !out.length ? `Planned work on ${planned.machine}.` : out.length === 1 ? `${name(out)} waits for ${on}.` : `${out.length} apps wait for ${on}.`;
    return { lines: [first, planned.line], mood: "busy" };
  }
  if (down.length === 1) return { lines: [downSaid(down[0]!, name(down)), fixFor(down[0]!) ? "A fix is waiting for your OK." : agents ? "Ops can find out why." : "See what I know about it."], mood: "you" };
  if (down.length > 1) return { lines: [`${down.length} apps are down.`, "Open them to see why."], mood: "you" };
  const stuck = apps.filter((a) => a.phase === "NeedsAttention" && !waitsForCert(a));
  if (stuck.length) {
    const one = stuck.length === 1;
    return {
      lines: [one ? `${name(stuck)} needs a look.` : `${stuck.length} apps need a look.`, fixFor(stuck[0]!) ? "A fix is waiting for your OK." : one ? "A change did not go through; it still runs." : "Changes did not go through; they still run."],
      mood: "you",
    };
  }
  const moving = apps.filter((a) => busy[a.phase]);
  if (moving.length) {
    const first = moving.length === 1 ? `${name(moving)} ${busy[moving[0]!.phase]}.` : `${moving.length} apps are changing.`;
    return { lines: [first, wait || "The platform is on it."], mood: needs ? "you" : "busy" };
  }
  const uncertified = apps.filter(waitsForCert);
  if (uncertified.length) {
    const one = uncertified.length === 1;
    const first = one ? `${name(uncertified)} waits for its certificate.` : `${uncertified.length} apps wait for their certificates.`;
    return { lines: [first, wait || `${one ? "Its address opens" : "Their addresses open"} once the platform has it.`], mood: needs ? "you" : "busy" };
  }
  const again = apps.filter(startsAgain);
  if (again.length) return { lines: [again.length === 1 ? `${name(again)} is starting again.` : `${again.length} apps are starting again.`, wait || "Usually done within a minute or two."], mood: needs ? "you" : "busy" };
  // Ready but failing its health check: the platform waits out the timeout
  // before it acts.
  const silent = apps.filter((a) => a.phase !== "Paused" && !isUp(a));
  if (silent.length) {
    const first = silent.length === 1 ? `${name(silent)} does not answer.` : `${silent.length} apps do not answer.`;
    return { lines: [first, wait || "The platform keeps checking and acts if this goes on."], mood: needs ? "you" : "busy" };
  }
  if (problems) return { lines: [problems === 1 ? "The cell has a problem." : `The cell has ${problems} problems.`, wait || "See what the checks found."], mood: "you" };
  if (needs) return { lines: ["Everything is running.", wait], mood: "you", well: true };
  if (!apps.length) return { lines: ["The cell is ready.", "Add the first app."], mood: "good", empty: true };
  return { lines: ["Everything is running.", "Nothing waits for you."], mood: "good", well: true };
}

/** The newest finished backup over all apps, or the newest failed one if that came later. */
export function lastBackup(backups: Backup[]): { at: string; ok: boolean } | null {
  const ended = backups
    .filter((b) => b.phase === "Completed" || b.phase === "Failed")
    .map((b) => ({ at: b.completedAt ?? b.createdAt, ok: b.phase === "Completed" }))
    .sort((x, y) => y.at.localeCompare(x.at));
  return ended[0] ?? null;
}

/** What the agent made of something the platform found, once it ended. */
type Looked = { task: Task; text: string; why: string; at: string; state: "solved" | "open" | "failed" };

/**
 * What agents looked into without anyone asking (E-460), newest first: the
 * tasks the platform opened that ended within a day, or whose warning is
 * still there. One whose change, to-do or right waits for a person is that row,
 * and one that asks or works has a row of its own.
 */
export function looked(tasks: Task[], changes: Change[], findings: Finding[], apps: App[], title: (app: string) => string, now = Date.now()): Looked[] {
  const out: Looked[] = [];
  for (const t of tasks) {
    if (t.kind !== "diagnose" || t.requester.kind !== "Operator" || (t.phase !== "Succeeded" && t.phase !== "Failed")) continue;
    if (changes.some((c) => c.task === t.name && open(c)) || needsYou(t)) continue;
    const here = findings.some((f) => f.task === t.name);
    const at = t.finishedAt ?? t.createdAt;
    if (!here && now - Date.parse(at) > 86400_000) continue;
    const app = apps.find((a) => a.name === t.app);
    const still = here || (!t.finding && !!app && !isUp(app));
    out.push({
      task: t,
      text: t.finding ? task(t, t.app && title(t.app)) : `${t.app ? title(t.app) : "The cell"} needed a look`,
      why: plain(t.answer?.summary ?? t.result).split("\n")[0] ?? "",
      at,
      state: t.phase === "Failed" ? "failed" : still ? "open" : "solved",
    });
  }
  return out.sort((x, y) => y.at.localeCompare(x.at));
}

/** One line of "Done lately"; key names the resource, so two at the same time stay apart. */
type Done = { key: string; at: string; text: string; href: string; by: "agent" | "person" | "operator"; who: string; app?: string; tag?: { label: string; tone: "ok" | "warn" | "neutral" } };

/** Finished changes and backups, newest first, at most eight. A night's
 * backups that went well are one line: they would fill the list. */
export function doneLately(changes: Change[], backups: Backup[], title: (app: string) => string, who: (c: Change) => string): Done[] {
  const fromChanges = changes
    .filter((c) => !open(c))
    .map((c): Done => {
      const e = ended(c);
      return {
        key: `change/${c.name}`,
        at: c.finishedAt ?? c.startedAt ?? c.createdAt,
        text: headline(c, title(c.app)),
        href: itemPath("/changes", c.name),
        by: c.requester.kind === "Agent" ? "agent" : c.requester.kind === "Operator" ? "operator" : "person",
        who: who(c),
        app: c.app,
        tag: e.tone === "ok" ? undefined : { label: e.label, tone: tagTone(e.tone) },
      };
    });
  const nights = new Map<string, Backup[]>();
  for (const b of backups) {
    if (b.phase !== "Completed" || b.reason !== "scheduled") continue;
    const day = (b.completedAt ?? b.createdAt).slice(0, 10);
    nights.set(day, [...(nights.get(day) ?? []), b]);
  }
  const many = [...nights].filter(([, l]) => l.length > 1);
  const grouped = new Set(many.flatMap(([, l]) => l));
  const fromNights = many.map(([day, l]): Done => ({
    key: `night/${day}`,
    at: l.map((b) => b.completedAt ?? b.createdAt).sort().at(-1)!,
    text: `Backed up ${l.length} apps`,
    href: "/backups",
    by: "operator",
    who: "Operator",
  }));
  const fromBackups = backups
    .filter((b) => (b.phase === "Completed" || b.phase === "Failed") && !grouped.has(b))
    .map((b): Done => ({
      key: `backup/${b.name}`,
      at: b.completedAt ?? b.createdAt,
      text: `Backed up ${title(b.app)}`,
      href: "/backups",
      by: "operator",
      who: "Operator",
      app: b.app,
      tag: b.phase === "Failed" ? { label: "Failed", tone: "warn" } : undefined,
    }));
  return [...fromChanges, ...fromNights, ...fromBackups].sort((x, y) => y.at.localeCompare(x.at)).slice(0, 8);
}
