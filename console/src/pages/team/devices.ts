// People's computers in words (E-623): the one line over the page, and what
// each computer says about itself as three signs. Pure, so it is tested.
import type { components } from "../../lib/api/schema";
import type { IconName } from "@cell/ui/icons";
import type { Part } from "../../ds/viz/Anatomy.svelte";
import { Word } from "../../lib/layers.ts";
import { sizeOf as big } from "../../lib/room.ts";
import { plural } from "../../lib/text.ts";

export type Device = components["schemas"]["Device"];
export type Devices = components["schemas"]["Devices"];
/** The program that joins one computer, and how long it works. */
export type Code = { packages: { kind: "deb" | "rpm"; arch: "amd64" | "arm64"; url: string }[]; command: string; expiresAt: string };
type Issue = Device["issues"][number]["key"];

/** What a person calls it: the name it gave itself, or that it is new. */
export const titleOf = (d: Device) => d.name || "New computer";
/** "Ubuntu 24.04.3 LTS", without the release's code name. */
export const systemOf = (d: Device) => [d.os, d.version?.replace(/\s*\(.*\)$/, "")].filter(Boolean).join(" ");
export const makeOf = (d: Device) => [d.vendor, d.model].filter(Boolean).join(" ");

/** Its person left, and nobody said yet that the company has it (E-898). */
export const toCome = (d: Device) => d.state === "left" && !d.back;

/** One join: a computer that joins again keeps its id. */
export const joinOf = (d: Device) => `${d.id} ${d.joined}`;

/** The line over the page. mine: the reader's own computers only. */
export function head(all: Device[], mine: boolean): { title: string; dot: "" | "warn" } {
  const n = (s: Device["state"]) => all.filter((d) => d.state === s).length;
  const one = mine && all.length === 1;
  const say = (k: number, does: string, do_: string) => (one ? `Your computer ${does}` : k === 1 ? `One computer ${does}` : `${Word(k)} computers ${do_}`);
  if (!all.length) return { title: mine ? "Your computer is not here yet." : "Is every computer safe?", dot: "" };
  const todo = n("attention") + n("closed");
  if (n("lost")) return { title: `${say(n("lost"), "is", "are")} reported lost.`, dot: todo ? "warn" : "" };
  if (todo) return { title: `${say(todo, "needs", "need")} a hand.`, dot: "warn" };
  const out = all.filter(toCome).length;
  if (out) return { title: `${Word(out)} ${out === 1 ? "computer has" : "computers have"} to come back.`, dot: "" };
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
  { key: "updates", icon: "up", label: "Up to date", say: "Last update, waiting restart", tone: "ok", story: "A security vulnerability is in the news. You see whose computer is still open." },
  { key: "room", icon: "db", label: "Room left", say: "How full the disk is", tone: "ok", story: "A disk fills up. You hear of it before updates stop fitting." },
];

/** What no computer ever tells. */
export const PRIVATE: { icon: IconName; label: string }[] = [
  { icon: "files", label: "Files" },
  { icon: "globe", label: "Websites" },
  { icon: "chat", label: "Messages" },
  { icon: "apps", label: "Your own programs" },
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

/** Whether it can answer for itself: it told something, is somebody's, and is not wiped. */
export const speaks = (d: Device) => d.state !== "waiting" && d.state !== "erased" && d.state !== "left";

export type Lens = "encryption" | "updates" | "room";
/** Each question an admin asks of all computers at once, with how many can say yes. */
export function lenses(all: Device[]): { key: Lens; label: string; ok: number; warn: number; of: number }[] {
  const told = all.filter(speaks).map(signs);
  return (["Encrypted", "Up to date", "Room left"] as const).map((label, i) => {
    const s = told.map((t) => t[i]!);
    return { key: s[0]?.key as Lens ?? (["encryption", "updates", "room"] as const)[i]!, label, ok: s.filter((x) => x.tone === "ok").length, warn: s.filter((x) => x.tone === "warn").length, of: s.length };
  });
}

/** A mail to people who have no computer here yet, with the way to add it. */
export function inviteMail(emails: string[], link: string): string {
  const body = ["Hi,", "", "please add your work computer. It takes about a minute, and then the company knows that it is safe:", "", link, "", "You download one file and open it. The computer then gets what the company set up for it, such as apps and updates, and says whether it is safe. It never tells about files, websites or messages, and the page shows everything it does.", "", "Thank you!"].join("\n");
  return `mailto:${emails.length === 1 ? encodeURIComponent(emails[0]!).replace("%40", "@") : ""}?${emails.length > 1 ? `bcc=${encodeURIComponent(emails.join(",")).replaceAll("%40", "@")}&` : ""}subject=${encodeURIComponent("Add your work computer")}&body=${encodeURIComponent(body)}`;
}

/** One line under a computer: what to do first, else when it was last heard. */
export function noteOf(d: Device, ago: (t: string) => string): string {
  if (d.state === "waiting") return "First report on its way";
  if (d.state === "erased") return "Erased";
  if (d.state === "lost") return d.erasing ? "Lost, erases itself once it is on" : d.locked ? "Lost, and locked" : "Lost, locks once it is on";
  if (d.state === "left") return d.back ? "Back, unlocks once it is on" : d.erasing ? "Erases itself once it is on" : d.locked ? "Locked, has to come back" : "Has to come back, locks once it is on";
  if (d.state === "closed") return "Company apps are closed";
  if (d.state === "quiet") return `Last heard ${ago(d.seen)}`;
  if (d.closes) return `Company apps close on ${day(d.closes)}`;
  if (d.issues.length) return d.issues.length > 1 ? `${plural(d.issues.length, "thing")} to do` : d.issues[0]!.say;
  return d.state === "unknown" ? "Could not tell everything" : "All well";
}

/** "5 January", as a deadline reads. */
export const day = (t: string) => new Date(t).toLocaleDateString("en-GB", { day: "numeric", month: "long" });

/** The names an app of the store may have its logo under: its own, then its id's last word. */
export const appKeys = (a: { id: string; name: string }) => [a.name, a.name.split(" ")[0]!, a.id.split(".").at(-1)!];

/** On how many of the computers that should have it an app is. */
export function onHow(app: string, all: Device[]): { there: number; of: number; failed: number } {
  const has = all.flatMap((d) => d.apps.filter((a) => a.id === app));
  return { there: has.filter((a) => a.state === "there").length, of: has.length, failed: has.filter((a) => a.state === "failed").length };
}

/** What this browser runs on: a package for it, or what it is instead. */
export function here(ua: string): { kind?: "deb" | "rpm"; arch: "amd64" | "arm64"; other?: string } {
  const arch = /aarch64|arm64/i.test(ua) ? "arm64" : "amd64";
  const other = /Android|iPhone|iPad/.test(ua) ? "a phone" : /Mac/.test(ua) ? "a Mac" : /Windows/.test(ua) ? "a Windows computer" : /CrOS/.test(ua) ? "a Chromebook" : undefined;
  return other ? { arch, other } : { kind: /Fedora|Red Hat|CentOS/i.test(ua) ? "rpm" : "deb", arch };
}

/** A mail to the computer's person with what to do, ready to send. */
export function mailTo(d: Device, email: string, first: string): string {
  const body = [`Hi ${first},`, "", `your computer ${titleOf(d)} needs a hand:`, "", ...d.issues.flatMap((i) => [`- ${i.say}. ${i.do}`]), "", ...(d.state === "closed" ? ["Company apps are closed on it until then. They open again by themselves.", ""] : d.closes ? [`Please do it by ${day(d.closes)}: after that, company apps stay closed on it until it is done.`, ""] : []), "Thank you!"].join("\n");
  return `mailto:${encodeURIComponent(email).replace("%40", "@")}?subject=${encodeURIComponent(`Your computer ${titleOf(d)}`)}&body=${encodeURIComponent(body)}`;
}
