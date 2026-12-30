// The cell's layers of protection (E-552, Security): each layer is read
// from what the API says, so "four of five complete" is counted, never
// written. A part the person may not read is no layer; a part that failed
// to load is unknown and keeps the page from saying "protected".
import type { components } from "./api/schema";
import type { IconName } from "@cell/ui/icons";
import { needsYou, type Alert } from "./sensor.ts";
import { staffOf } from "./team.ts";
import { plural } from "./text.ts";
import { holesSaid } from "./vulns.ts";

type S = components["schemas"];
export type Key = "second" | "edge" | "sensor" | "files" | "packages" | "holes" | "updates";
export type Layer = {
  key: Key;
  icon: IconName;
  label: string;
  /** What it does, or what is open, under the label. */
  note: string;
  /** The short state on the right. */
  value: string;
  done: boolean;
  /** Not done yet, but on its way by itself: a new cell's first list or scan. */
  coming?: boolean;
  /** Not done, and the platform closes it by itself: a list it renews, a sensor that starts. Nobody has to do anything (E-1323). */
  mine?: boolean;
  tone: "ok" | "warn" | "bad";
  /** The sentence the head says while it is not done. */
  gap: string;
};

/** An app the catalog has a newer version of. */
/** tried: that version went back once, so it is not tried again by itself. */
export type Behind = { app: string; title: string; from: string; to: string; auto: boolean; tried: boolean };

export type Parts = {
  security?: S["Security"];
  users?: S["User"][];
  policy?: S["LoginPolicyNow"];
  protection?: S["Protection"];
  sensor?: { machines: number; watched: number; alerts: Alert[] };
  quarantine?: S["Quarantine"];
  malware?: S["Malware"];
  vulns?: S["Vulnerabilities"];
  behind?: Behind[];
  /** Who reads it: an admin decides, anyone else waits for one. */
  admin?: boolean;
};

const WORDS = ["No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"];
/** A small count as a word at the start of a sentence: "Four". */
export const Word = (n: number) => WORDS[n] ?? String(n);

/** "Lea", "Lea and Paul", "Lea, Paul and 3 more". */
export function names(list: string[]): string {
  if (list.length <= 2) return list.join(" and ");
  if (list.length === 3) return `${list[0]}, ${list[1]} and ${list[2]}`;
  return `${list.slice(0, 2).join(", ")} and ${list.length - 2} more`;
}

/** A person's first name, or the username when the account has no name. */
export const first = (users: S["User"][] | undefined, username: string) => users?.find((u) => u.username === username)?.name.split(/\s+/)[0] || username;

/** The edge's numbers today (Protection.today has no fixed shape in the schema). */
export function edgeToday(p: S["Protection"]) {
  const t = p.today ?? {};
  const n = (v: unknown) => (typeof v === "number" ? v : 0);
  const reasons = Array.isArray(t.reasons) ? t.reasons.filter((r): r is { reason: string; count: number } => !!r && typeof r.reason === "string" && typeof r.count === "number") : [];
  const unknown = Array.isArray(t.unknown) ? t.unknown.filter((u): u is string => typeof u === "string") : [];
  const days = Array.isArray(t.days) ? t.days.filter((v): v is number => typeof v === "number") : [];
  return { days, caught: n(t.caught), banned: n(t.banned), refused: typeof t.refused === "number" ? t.refused : undefined, reasons, unknown };
}

/** The layers the parts that loaded describe, in the order of the picture, the innermost first. */
export function layers(p: Parts): Layer[] {
  const out: Layer[] = [];
  if (p.security && p.users) {
    const people = staffOf(p.users).filter((u) => u.active);
    const required = p.policy?.secondFactorRequired;
    const missing = p.security.noSecondFactor.filter((n) => people.some((u) => u.username === n && !(required && !u.lastLogin)));
    // Whoever was only invited connects a phone on the way in: no gap, and nothing to do.
    const invited = required ? people.filter((u) => !u.lastLogin && p.security!.noSecondFactor.includes(u.username)).length : 0;
    const who = names(missing.map((n) => first(p.users, n)));
    const off = !!p.policy?.changed?.was.secondFactorRequired && !required;
    out.push({
      key: "second",
      icon: "key",
      label: "Two-factor sign-in",
      note: off ? "turned off outside the platform" : missing.length ? `missing for ${who}${required ? ", asked at their next sign-in" : ""}` : invited ? `everyone who came in signs in with password and phone; ${invited === 1 ? "one more connects theirs" : `${invited} more connect theirs`} at the first sign-in` : "everyone signs in with password and phone",
      value: `${people.length - invited - missing.length} of ${people.length - invited}`,
      done: !missing.length && !off,
      mine: !!missing.length && !!required,
      tone: missing.length || off ? "warn" : "ok",
      gap: off ? "Two-factor sign-in was turned off outside the platform." : `${who} ${missing.length === 1 ? "signs" : "sign"} in with a password alone.`,
    });
  }
  if (p.protection) {
    const t = edgeToday(p.protection);
    const off = p.protection.off ?? [];
    const blind = t.unknown.length > 0 && !t.caught && !t.banned;
    out.push({
      key: "edge",
      icon: "net",
      label: "Attacks",
      note: off.length ? `${plural(off.length, "protection")} ${off.length === 1 ? "is" : "are"} off` : "wrong passwords and scans are blocked for 4 hours",
      value: blind ? "not known" : t.caught ? `${t.caught} caught today` : "quiet today",
      done: !off.length && !blind,
      mine: blind && !off.length,
      tone: off.length || blind ? "warn" : "ok",
      gap: off.length ? `${plural(off.length, "protection")} at the edge ${off.length === 1 ? "is" : "are"} off.` : "I cannot see what the edge caught today.",
    });
  }
  if (p.sensor) {
    const { machines, watched, alerts } = p.sensor;
    const waiting = alerts.filter(needsYou);
    const who = p.admin === false ? "an admin" : "you";
    const all = watched >= machines;
    out.push({
      key: "sensor",
      icon: "eye",
      label: "Running apps",
      note: all ? `the sensor watches every app on ${plural(machines, "machine")}` : `the sensor runs on ${watched} of ${plural(machines, "machine")}`,
      value: waiting.length ? `${waiting.length} ${waiting.length === 1 ? "waits" : "wait"} for ${who}` : all ? "watched" : `${watched} of ${machines}`,
      done: all && !waiting.length,
      mine: !all && !waiting.length,
      tone: waiting.length ? "bad" : all ? "ok" : "warn",
      gap: waiting.length ? `${waiting.length === 1 ? "One alert" : `${Word(waiting.length)} alerts`} ${waiting.length === 1 ? "waits" : "wait"} for ${who}.` : `The sensor does not run on ${plural(machines - watched, "machine")}.`,
    });
  }
  if (p.quarantine) {
    const s = p.quarantine.scanner;
    const held = p.quarantine.finds.filter((f) => f.state === "held").length;
    // Idle: no app and no mailbox needs it, so nothing passes unchecked.
    const done = s.phase === "idle" || (s.phase === "on" && s.checking);
    const coming = !done && s.phase === "starting" && s.mode !== "off";
    out.push({
      key: "files",
      icon: "files",
      label: "Files and mail",
      note: s.phase === "idle" ? "starts once an app or mailbox needs it" : s.mode === "off" ? "the scanner is off: files and mail pass unchecked" : done ? "uploads and mail are checked" : coming ? "the scanner starts for the first time, which takes a few minutes" : "the scanner does not check right now",
      value: held ? `${held} held` : s.phase === "on" ? "checked" : s.phase === "idle" ? "not needed" : s.mode === "off" ? "off" : coming ? "starting" : "not checking",
      done,
      coming,
      mine: !done && s.mode !== "off" && s.phase !== "noRoom",
      tone: done || coming ? "ok" : "warn",
      gap: s.mode === "off" ? "The malware scanner is off, so files and mail pass unchecked." : "The malware scanner does not check files and mail right now.",
    });
  }
  if (p.malware) {
    const open = p.malware.apps.reduce((n, a) => n + (a.malware?.open ?? 0), 0);
    const coming = !open && !p.malware.index.refreshed && !p.malware.index.error;
    const stale = p.malware.index.stale && !coming;
    out.push({
      key: "packages",
      icon: "shield",
      label: "Packages",
      note: coming ? "the first list of known packages is on its way" : stale ? "I am getting a newer list of known packages" : `every app checked against ${p.malware.index.entries.toLocaleString("en")} known ones`,
      value: open ? `${open} found` : coming ? "on its way" : stale ? "renewing my list" : "none found",
      done: !open && !stale && !coming,
      coming,
      mine: stale && !open,
      tone: open ? "bad" : stale ? "warn" : "ok",
      gap: open ? `${open === 1 ? "A package known as malicious was" : `${open} packages known as malicious were`} found in your apps.` : "My list of malicious packages is a few days old. I am getting a newer one.",
    });
  }
  if (p.vulns) {
    // Only an update that waits for a person is something to do: a hole
    // nobody can fix yet, or one the update window takes care of, is not.
    const due = p.vulns.apps.filter((a) => holesSaid(a.check, a.takesUpdates, a.title).act === "update");
    const scanned = p.vulns.apps.filter((a) => a.check).length;
    // The list comes with the first app: without one there is nothing to
    // compare.
    const idle = !p.vulns.apps.length;
    const coming = !idle && !due.length && !p.vulns.database.built && !p.vulns.database.error;
    const stale = !idle && p.vulns.database.stale && !coming;
    const who = p.admin === false ? "an admin" : "you";
    out.push({
      key: "holes",
      icon: "bug",
      label: "Known vulnerabilities",
      note: idle ? "every app is scanned from its first night on" : coming ? "the first list of known vulnerabilities is on its way" : stale ? "I am getting a newer list of known vulnerabilities" : `${plural(scanned, "app")} scanned every night`,
      value: idle ? "no app yet" : due.length ? `${due.length} to update` : coming ? "on its way" : stale ? "renewing my list" : scanned ? "nothing to do" : "not scanned yet",
      done: !due.length && !stale && !coming,
      coming,
      mine: stale && !due.length,
      tone: due.length || stale ? "warn" : "ok",
      gap: due.length
        ? `${due.length === 1 ? `${due[0]!.title} has` : `${Word(due.length)} apps have`} serious vulnerabilities with a fix, and ${due.length === 1 ? "its update waits" : "their updates wait"} for ${who}.`
        : "My list of known vulnerabilities is a few days old. I am getting a newer one.",
    });
  }
  if (p.behind) {
    const n = p.behind.length;
    out.push({
      key: "updates",
      icon: "up",
      label: "Updates",
      note: "each update backs up first and rolls back by itself if it fails",
      value: n ? `${n} to update` : "current",
      done: !n,
      mine: n > 0 && p.behind.every((b) => b.auto && !b.tried),
      tone: n ? "warn" : "ok",
      gap: `${n === 1 ? "One app does" : `${Word(n)} apps do`} not run the catalog's version yet.`,
    });
  }
  return out;
}

/** The layers a person can close: the rest closes by itself. */
export const gaps = (ls: Layer[]) => ls.filter((l) => !l.done && !l.coming && !l.mine);
/** What does not hold right now and the platform is at. */
const mending = (ls: Layer[]) => ls.filter((l) => l.mine && !l.done && !l.coming);
/** What the platform does about them, in a sentence; "" when there are none. */
export function mendingSaid(ls: Layer[]): string {
  const m = mending(ls);
  return !m.length ? "" : m.length === 1 ? `${m[0]!.gap} I take care of it.` : `I am closing ${Word(m.length).toLowerCase()} small gaps myself.`;
}

/** The page's answer: a headline, the line under it, and the dot. Who signs in with a password alone is not said twice when a recommendation on the page says it already (told). */
export function head(ls: Layer[], unknown: number, admin = true, told = false): { title: string; sub: string; dot: "" | "warn" | "wait" | "bad" } {
  const n = ls.length;
  const done = ls.filter((l) => l.done).length;
  const open = gaps(ls);
  const coming = ls.filter((l) => l.coming);
  const later = coming.length ? `${coming.length === 1 ? `${coming[0]!.label} joins` : `${Word(coming.length)} more join`} by ${coming.length === 1 ? "itself" : "themselves"} within a day.` : "";
  const count = n === done ? (n === 1 ? "The one layer I can read is closed." : `All ${Word(n).toLowerCase()} layers are closed.`) : `${done} of ${n} layers are closed.`;
  if (!n) return { title: "I could not check your protection.", sub: "Nothing answered. I try again by myself.", dot: "warn" };
  const bad = open.find((l) => l.tone === "bad");
  if (bad) return { title: admin ? "Something needs your decision." : "Something needs an admin's decision.", sub: bad.gap, dot: admin ? "bad" : "warn" };
  if (unknown) return { title: "I could not check everything.", sub: `${unknown === 1 ? "One part" : `${Word(unknown)} parts`} did not answer.`, dot: "warn" };
  const own = mendingSaid(ls);
  if (!open.length && own) return { title: "You are protected.", sub: own, dot: "" };
  if (!open.length) return { title: "You are protected.", sub: later ? `${done} of ${n} layers are closed. ${later}` : count, dot: "" };
  if (open.length === 1) return { title: "You are protected.", sub: told && open[0]!.key === "second" ? "" : open[0]!.gap, dot: "" };
  return { title: "You are partly protected.", sub: open.filter((l) => !(told && l.key === "second")).slice(0, 2).map((l) => l.gap).join(" "), dot: "warn" };
}

/** Today's sign-ins against the month: unusual when far more tries fail than on a usual day. */
export function signInsSaid(s: S["SignIns"]): { statement: string; unusual: boolean; failed: number; people: number; today: S["SignIns"]["days"][number] | undefined } {
  const today = s.days.at(-1);
  const before = s.days.slice(0, -1);
  const usual = before.length ? before.reduce((n, d) => n + d.failed, 0) / before.length : 0;
  const unusual = !!today && today.failed >= 10 && today.failed > 3 * Math.max(1, usual);
  return {
    statement: unusual ? "More failed sign-ins than usual today" : "Nothing unusual",
    unusual,
    failed: s.days.reduce((n, d) => n + d.failed, 0),
    people: today?.people ?? 0,
    today,
  };
}
