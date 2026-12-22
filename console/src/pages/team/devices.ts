// People's computers in words (E-623): the one line over the page, and what
// each computer says about itself as three signs. Pure, so it is tested.
import type { components } from "../../lib/api/schema";
import type { IconName } from "../../ds/icons";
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
  if (!all.length) return { title: mine ? "Your computer is not here yet." : "No computer here yet.", dot: "" };
  if (n("attention")) return { title: `${say(n("attention"), "needs", "need")} a hand.`, dot: "warn" };
  if (n("quiet")) return { title: `${say(n("quiet"), "has", "have")} gone quiet.`, dot: "" };
  if (n("unknown")) return { title: `${say(n("unknown"), "keeps", "keep")} something open.`, dot: "" };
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

/** One line under a computer: what to do first, else when it was last heard. */
export const noteOf = (d: Device, ago: (t: string) => string): string =>
  d.state === "waiting" ? "First report on its way" : d.state === "quiet" ? `Last heard ${ago(d.seen)}` : d.issues.length > 1 ? `${plural(d.issues.length, "thing")} to do` : (d.issues[0]?.say ?? (d.state === "unknown" ? "Could not tell everything" : "All well"));

/** A mail to the computer's person with what to do, ready to send. */
export function mailTo(d: Device, email: string, first: string): string {
  const body = [`Hi ${first},`, "", `your computer ${titleOf(d)} needs a hand:`, "", ...d.issues.flatMap((i) => [`- ${i.say}. ${i.do}`]), "", "Thank you!"].join("\n");
  return `mailto:${encodeURIComponent(email).replace("%40", "@")}?subject=${encodeURIComponent(`Your computer ${titleOf(d)}`)}&body=${encodeURIComponent(body)}`;
}
