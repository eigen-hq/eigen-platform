// The apps area in plain words (E-552): what each app is for, how much it
// was used, and the one sentence that answers "do my apps run?". Pure, so
// every number is the platform's and the logic is tested.
import { byWhom } from "./who.ts";
import type { components } from "./api/schema";
import { downSaid, isDown, isUp, lacks, startsAgain, stuck, waitsForCert } from "./home.ts";
import { ago, lastDays } from "./time.ts";
import { plural, decimal } from "./text.ts";

type S = components["schemas"];
type App = S["App"];
type Task = S["Task"];

/** What an app is for: the short word it carries ("Passwords", E-562), else the jobs it does ("Calendar, contacts and more"); empty when nobody said. */
export function purposeName(jobs: S["AppJob"][] | undefined, usedFor?: string): string {
  if (usedFor) return usedFor;
  const t = (jobs ?? []).map((j) => j.title);
  // "AI assistant" keeps its capitals; "Contacts" reads as "contacts" in the middle.
  const low = (s: string) => (/^.[a-z]/.test(s) ? s.charAt(0).toLowerCase() + s.slice(1) : s);
  if (t.length < 2) return t[0] ?? "";
  return `${t[0]}, ${low(t[1]!)}${t.length > 2 ? " and more" : ""}`;
}

/** The word people call an app by: what it is for, none where the company gave it a name of its own (E-1336). */
export const wordOf = (a: Pick<App, "named" | "usedFor">) => (a.named ? "" : (a.usedFor ?? ""));

/** What Start calls an app, the same in every place (E-1334): the word its people use ("Passwords") while no other app has it too, else
 * its name. A button or a change says the app, for "Remove Passwords" would read as something else. */
export function calls(apps: Pick<App, "name" | "title" | "named" | "usedFor">[]) {
  const word = (n: string) => {
    const a = apps.find((x) => x.name === n), w = a && wordOf(a);
    return w && w !== a.title && apps.filter((x) => wordOf(x) === w).length === 1 ? w : "";
  };
  const own = (n: string) => apps.find((x) => x.name === n)?.title || n;
  return {
    /** Under its sign and in lists: "Passwords". */
    short: (n: string) => word(n) || own(n),
    /** What a sentence is about: "the app Passwords". */
    said: (n: string) => (word(n) ? `the app ${word(n)}` : own(n)),
    /** In the name of a change: "Passwords (Vaultwarden)", as the API has it in what people ask for. */
    full: (n: string) => (word(n) ? `${word(n)} (${own(n)})` : own(n)),
  };
}

/** The start of the day a week ago, the same all day long. */
export const lastWeek = (now = Date.now()) => new Date((Math.floor(now / 864e5) - 7) * 864e5).toISOString();

/** Requests through its address on each of the last seven days, oldest first, today last. */
export function perDay(u: S["Usage"], now = Date.now()): number[] {
  // A point averages requests per second over its step.
  return lastDays(u.points, (p) => p.at, 7, now).map((d) => Math.round(d.items.reduce((n, p) => n + (p.requests ?? 0) * u.step, 0)));
}

/**
 * Seconds on each of the last seven days in which the checks from outside
 * could not open it, oldest first. Under a minute a day counts as none: a
 * single missed check is no outage anyone noticed. When everything
 * was away nobody checked either: shut are the times the record says so for the
 * entrance, and they count where they are more.
 */
export function outage(u: S["Usage"], now = Date.now(), shut: S["Action"][] = []): number[] {
  const known = shut.filter((a) => a.action === "noticeOutage" && a.targets[0] === "part/entrance").map((a) => ({ from: Date.parse(a.startedAt), to: a.endedAt ? Date.parse(a.endedAt) : now }));
  return lastDays(u.points, (p) => p.at, 7, now).map((d, i) => {
    const day = new Date(now);
    day.setHours(0, 0, 0, 0);
    day.setDate(day.getDate() - 6 + i);
    const from = day.getTime(), to = day.setDate(day.getDate() + 1);
    const told = known.reduce((n, x) => n + Math.max(0, Math.min(x.to, to) - Math.max(x.from, from)), 0) / 1000;
    const s = Math.round(Math.max(told, d.items.reduce((n, p) => n + (p.available === undefined ? 0 : (1 - p.available) * u.step), 0)));
    return s < 60 ? 0 : s;
  });
}

/** A length of time as people say it: "under a minute", "12 minutes", "2 h 5 min". */
export function took(seconds: number): string {
  const m = Math.round(seconds / 60);
  if (m < 1) return "under a minute";
  if (m < 60) return plural(m, "minute");
  return `${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} min` : ""}`;
}

/** Days an app gets before anyone says that nobody uses it. */
const SETTLES = 14;
const isNew = (u: { installedAt?: string } | undefined) => Date.now() - Date.parse(u?.installedAt ?? "") < SETTLES * 864e5;
/** What it means that nobody signed in to it: a new app only waits for its people. */
export const unused = (u: { installedAt?: string } | undefined) => (isNew(u) ? "Nobody opened it yet" : "Nobody used it in 30 days");

/** How many used it within 30 days, in a few words; empty when the platform has no number. */
export function useLine(u: S["MappedApp"]["use"] | undefined): string {
  if (u?.signedIn === undefined) return "";
  return u.signedIn ? `${plural(u.signedIn, "person", "people")} in 30 days` : isNew(u) ? "New here" : "Nobody in 30 days";
}

/** Hardly used, once it had time to settle in: nobody, or under a fifth of those who may open it, signed in within 30 days. */
export const hardlyUsed = (u: S["MappedApp"]["use"]) => u.signedIn !== undefined && !isNew(u) && (u.signedIn === 0 || (!!u.mayOpen && u.signedIn / u.mayOpen < 0.2));

/** An agent's task on the app that runs or is about to. */
export const workOn = (tasks: Task[], app: string) => tasks.find((t) => t.app === app && (t.phase === "Running" || t.phase === "Pending"));

/**
 * The head of Your apps: the sentence, the line under it, whether the agent
 * acts and the dot. title names an app for people; admin says whether the
 * reader can act on it, or only reads how things stand.
 */
export function appsHead(apps: App[], tasks: Task[], title: (a: App) => string, admin = true, agents = true): { title: string; sub: string; acting: boolean; dot: "" | "warn" | "wait" | "bad" } {
  if (!apps.length) return { title: "No apps yet.", sub: admin ? "Pick one from the catalog, or bring your own. I set it up and look after it." : "An admin adds them from the catalog.", acting: false, dot: "" };
  const name = (list: App[]) => (list.length === 1 ? title(list[0]!) : `${list.length} apps`);
  const are = (list: App[]) => (list.length === 1 ? "is" : "are");
  const cut = apps.filter((a) => a.cutOff);
  if (cut.length) return { title: `${name(cut)} ${are(cut)} disconnected from the network.`, sub: cut.every((a) => a.badPackage) ? `Something malicious came along. The data is untouched${admin ? "" : "; an admin decides"}.` : `Nobody gets in for now. The data is untouched${admin ? "" : "; an admin decides"}.`, acting: false, dot: "bad" };
  const down = apps.filter(isDown);
  const mended = down.filter((a) => workOn(tasks, a.name));
  if (down.length && mended.length === down.length)
    return { title: `${name(down)} ${down.length === 1 ? "does" : "do"} not start.`, sub: `I am repairing ${down.length === 1 ? "it" : "them"} right now.`, acting: true, dot: "warn" };
  if (down.length) return { title: down.length === 1 ? downSaid(down[0]!, title(down[0]!)) : `${name(down)} are down.`, sub: admin && agents ? "Open it to see why." : "Open it to see why.", acting: false, dot: "bad" };
  const hung = apps.filter(stuck);
  if (hung.length) return { title: hung.length === 1 ? `${title(hung[0]!)} needs a look.` : `${hung.length} apps need a look.`, sub: hung.length > 1 ? "They still run." : hung.some(lacks) ? "A part of it is missing; it still runs." : "A change did not go through; it still runs.", acting: false, dot: "warn" };
  const coming = apps.filter((a) => a.phase === "Installing" || a.phase === "");
  if (coming.length) return { title: `${name(coming)} ${coming.length === 1 ? "is" : "are"} on the way.`, sub: `I am setting ${coming.length === 1 ? "it" : "them"} up.`, acting: true, dot: "warn" };
  const up = apps.filter(isUp).length;
  // Paused on purpose (E-569): not running, and nothing is wrong.
  const paused = apps.filter((a) => a.phase === "Paused");
  const busy = apps.filter((a) => !isUp(a) && ["Updating", "RollingBack", "Restoring", "Removing"].includes(a.phase));
  const cert = apps.filter((a) => !isUp(a) && !busy.includes(a) && waitsForCert(a));
  const again = apps.filter(startsAgain);
  const silent = apps.filter((a) => !isUp(a) && ![...busy, ...cert, ...again, ...paused].includes(a));
  const parts = [`${up} running`, paused.length && `${paused.length === 1 ? `${title(paused[0]!)} is` : `${paused.length} are`} paused`, busy.length && `${busy.length} changing`, cert.length && `${cert.length} waiting for ${cert.length === 1 ? "its certificate" : "their certificates"}`, again.length && `${again.length} starting again`, silent.length && `${silent.length} not answering`].filter(Boolean);
  const sub = `${parts.join(", ")}.`;
  if (silent.length) return { title: `${name(silent)} ${silent.length === 1 ? "does" : "do"} not answer.`, sub, acting: false, dot: "warn" };
  if (up < apps.length) return { title: "Your apps are running.", sub, acting: false, dot: "" };
  return { title: apps.length === 1 ? `${title(apps[0]!)} is running.` : "All your apps are running.", sub, acting: false, dot: "" };
}

/** What a pause does, said before the click (E-569); memory is what the app uses now, when the reader may know it. */
export function pauseMeans(title: string, memory?: number): string {
  const size = memory && (memory >= 2 ** 30 ? `${decimal(memory / 2 ** 30, 1, true)} GB` : `${Math.round(memory / 2 ** 20)} MB`);
  return `Pausing stops ${title} until you start it again. Its data and settings stay${size ? `, and it frees about ${size} of memory` : ""}.`;
}

/** How a paused app stands (E-569): who paused it, when, and why if the reader may read it. */
export function pausedLine(p: S["App"]["paused"], now = Date.now()): string {
  const who = [p?.by && `by ${byWhom(p.by)}`, p?.since && ago(p.since, now)].filter(Boolean).join(", ");
  return `Paused${who ? ` ${who}` : ""}${p?.reason ? `: ${p.reason.replace(/\.$/, "")}` : ""}. It keeps its data and settings and uses no memory until it starts again.`;
}

/** The order the apps lie in (E-577): what people use most first, then by name; a paused one rests at the end. */
export function byUse(apps: App[], use: Map<string, S["MappedApp"]["use"]>): App[] {
  const n = (a: App) => use.get(a.name)?.signedIn ?? -1;
  return [...apps].sort((x, y) => Number(x.phase === "Paused") - Number(y.phase === "Paused") || n(y) - n(x) || (x.title || x.name).localeCompare(y.title || y.name));
}

/** The apps somebody means by a few typed letters: by name, by what they are for and by the jobs they do. */
export function appsWith(apps: App[], text: string): App[] {
  const q = text.trim().toLowerCase();
  return q ? apps.filter((a) => [a.title, a.name, a.usedFor, ...(a.purpose?.capabilities ?? []).map((j) => j.title)].some((x) => x?.toLowerCase().includes(q))) : apps;
}
