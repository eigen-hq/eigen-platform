// People's computers in words (E-623): the one line over the page, and what
// each computer says about itself as three signs. Pure, so it is tested.
import type { components } from "../../lib/api/schema";
import type { IconName } from "../../ds/icons";
import type { Part } from "../../ds/viz/Anatomy.svelte";
import { Word } from "../../lib/layers.ts";
import { sizeOf as big } from "../../lib/room.ts";
import { plural } from "../../lib/text.ts";

export type Device = components["schemas"]["Device"];
export type Devices = components["schemas"]["Devices"];
/** The line that joins one computer, and how long it works. */
export type Code = { command: string; expiresAt: string };
type Issue = Device["issues"][number]["key"];

/** What a person calls it: the name it gave itself, or that it is new. */
export const titleOf = (d: Device) => d.name || "New computer";
/** "Ubuntu 24.04.3 LTS", without the release's code name. */
export const systemOf = (d: Device) => [d.os, d.version?.replace(/\s*\(.*\)$/, "")].filter(Boolean).join(" ");
export const makeOf = (d: Device) => [d.vendor, d.model].filter(Boolean).join(" ");

/** One join: a computer that joins again keeps its id. */
export const joinOf = (d: Device) => `${d.id} ${d.joined}`;

/** The line over the page. mine: the reader's own computers only. */
export function head(all: Device[], mine: boolean): { title: string; dot: "" | "warn" } {
  const n = (s: Device["state"]) => all.filter((d) => d.state === s).length;
  const one = mine && all.length === 1;
  const say = (k: number, does: string, do_: string) => (one ? `Your computer ${does}` : `${Word(k)} ${k === 1 ? "computer" : "computers"} ${k === 1 ? does : do_}`);
  if (!all.length) return { title: mine ? "Your computer is not here yet." : "Is every computer safe?", dot: "" };
  if (n("attention")) return { title: `${say(n("attention"), "needs", "need")} a hand.`, dot: "warn" };
  if (n("quiet")) return { title: `${say(n("quiet"), "has", "have")} gone quiet.`, dot: "" };
  if (n("unknown")) return { title: `${say(n("unknown"), "could", "could")} not tell everything.`, dot: "" };
  if (n("waiting") === all.length) return { title: "The first word is on its way.", dot: "" };
  return { title: one ? "Your computer is fine." : "Every computer is fine.", dot: "" };
}

export type Sign = { key: string; icon: IconName; label: string; say: string; tone: "ok" | "warn" | "open" };

/** Encrypted, up to date, room: each sound, something to do, or not known. */
export function signs(d: Device): Sign[] {
  const issue = (...keys: Issue[]) => d.issues.find((i) => keys.includes(i.key));
  const sign = (key: string, icon: IconName, label: string, bad: ReturnType<typeof issue>, known: string | undefined): Sign => ({ key, icon, label, say: bad?.say ?? known ?? "It could not tell", tone: bad ? "warn" : known ? "ok" : "open" });
  return [
    sign("encryption", "lock", "Encryption", issue("encryption"), d.encrypted ? "The disk is encrypted" : undefined),
    sign("updates", "up", "Updates", issue("updates", "restart"), d.updated ? "The system is up to date" : undefined),
    sign("room", "db", "Room", issue("room"), d.size ? `${big(d.free ?? 0)} of ${big(d.size)} free` : undefined),
  ];
}

/** What a computer tells, as the picture of it shows before anyone joined: what one gets from knowing it. */
export const PROMISE: Part[] = [
  { key: "whose", icon: "user", label: "Whose it is", say: "Name, model, serial number", tone: "ok", story: "Someone leaves. You know which computer has to come back." },
  { key: "system", icon: "desktop", label: "What runs on it", say: "The system and its version", tone: "ok", story: "Someone asks for help. You see what they have in front of them." },
  { key: "encryption", icon: "lock", label: "Locked disk", say: "Whether the disk is encrypted", tone: "ok", story: "A laptop is stolen. You know at once whether anyone can read it." },
  { key: "updates", icon: "up", label: "Up to date", say: "Last update, waiting restart", tone: "ok", story: "A security hole is in the news. You see whose computer is still open." },
  { key: "room", icon: "db", label: "Room left", say: "How full the disk is", tone: "ok", story: "A disk fills up. You hear of it before updates stop fitting." },
];

/** What no computer ever tells. */
export const PRIVATE: { icon: IconName; label: string }[] = [
  { icon: "files", label: "Files" },
  { icon: "globe", label: "Websites" },
  { icon: "chat", label: "Messages" },
  { icon: "apps", label: "Programs" },
  { icon: "map", label: "Location" },
];

/** The same picture of one computer, with what it told. */
export function partsOf(d: Device, ago: (t: string) => string): Part[] {
  const [lock, up, room] = signs(d);
  return [
    { key: "whose", icon: "user", label: titleOf(d), say: makeOf(d) || "It did not say its model", tone: "ok" },
    { key: "system", icon: "desktop", label: systemOf(d) || "Unknown system", say: `Heard from ${ago(d.seen)}`, tone: "ok" },
    { key: "encryption", icon: "lock", label: "Disk", say: lock!.tone === "ok" ? "Encrypted: nobody reads it without the password" : lock!.say, tone: lock!.tone },
    { key: "updates", icon: "up", label: "Updates", say: up!.tone === "ok" ? `Up to date, last ${ago(d.updated!)}` : up!.say, tone: up!.tone },
    { key: "room", icon: "db", label: "Room", say: d.size ? `${big(d.free ?? 0)} of ${big(d.size)} free` : room!.say, tone: room!.tone, ...(d.size ? { full: 1 - (d.free ?? 0) / d.size } : {}) },
  ];
}

export type Lens = "encryption" | "updates" | "room";
/** Each question an admin asks of all computers at once, with how many can say yes. */
export function lenses(all: Device[]): { key: Lens; label: string; ok: number; warn: number; of: number }[] {
  const told = all.filter((d) => d.state !== "waiting").map(signs);
  return (["Encrypted", "Up to date", "Room left"] as const).map((label, i) => {
    const s = told.map((t) => t[i]!);
    return { key: s[0]?.key as Lens ?? (["encryption", "updates", "room"] as const)[i]!, label, ok: s.filter((x) => x.tone === "ok").length, warn: s.filter((x) => x.tone === "warn").length, of: s.length };
  });
}

/** A mail to people who have no computer here yet, with the way to add it. */
export function inviteMail(emails: string[], link: string): string {
  const body = ["Hi,", "", "please add your work computer. It takes about a minute, and then the company knows that it is safe:", "", link, "", "It says whether the disk is encrypted, the system is up to date and there is room left. It never tells about files, websites or messages.", "", "Thank you!"].join("\n");
  return `mailto:${emails.length === 1 ? encodeURIComponent(emails[0]!).replace("%40", "@") : ""}?${emails.length > 1 ? `bcc=${encodeURIComponent(emails.join(",")).replaceAll("%40", "@")}&` : ""}subject=${encodeURIComponent("Add your work computer")}&body=${encodeURIComponent(body)}`;
}

/** One line under a computer: what to do first, else when it was last heard. */
export const noteOf = (d: Device, ago: (t: string) => string): string =>
  d.state === "waiting" ? "First report on its way" : d.state === "quiet" ? `Last heard ${ago(d.seen)}` : d.issues.length > 1 ? `${plural(d.issues.length, "thing")} to do` : (d.issues[0]?.say ?? (d.state === "unknown" ? "Could not tell everything" : "All well"));

/** A mail to the computer's person with what to do, ready to send. */
export function mailTo(d: Device, email: string, first: string): string {
  const body = [`Hi ${first},`, "", `your computer ${titleOf(d)} needs a hand:`, "", ...d.issues.flatMap((i) => [`- ${i.say}. ${i.do}`]), "", "Thank you!"].join("\n");
  return `mailto:${encodeURIComponent(email).replace("%40", "@")}?subject=${encodeURIComponent(`Your computer ${titleOf(d)}`)}&body=${encodeURIComponent(body)}`;
}
