// How the cell protects itself (E-541), each protection in plain words:
// what it keeps out, and what could go wrong while it is off. The settings
// and the sentences of what is off come from the API; this file only names
// them and knows the value each starts with.
import type { components } from "./api/schema";
import type { IconName } from "@cell/ui/icons";

type S = components["schemas"];
export type Reputation = { zone: string; name: string; terms: string; termsUrl?: string; keyed?: boolean; domains?: boolean };
export type Settings = {
  bans: boolean;
  appSec: boolean;
  communityBlocklist: boolean;
  office: string[];
  mailHour: number;
  mailDay: number;
  mailHold: boolean;
  bandwidth: number;
  fanOut: number;
  aiDay: number;
  reputation: Reputation[];
};
export type Change = Partial<Omit<Settings, "reputation">> & { reputation?: { zone: string }[]; reputationKey?: string };

const num = (v: unknown) => (typeof v === "number" ? v : 0);
const texts = (v: unknown) => (Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : []);

/** Protection.settings has no fixed shape in the schema: read what is there. */
export function settingsOf(p: S["Protection"]): Settings {
  const s = p.settings ?? {};
  return {
    bans: s.bans === true,
    appSec: s.appSec === true,
    communityBlocklist: s.communityBlocklist === true,
    office: texts(s.office),
    mailHour: num(s.mailHour),
    mailDay: num(s.mailDay),
    mailHold: s.mailHold === true,
    bandwidth: num(s.bandwidth),
    fanOut: num(s.fanOut),
    aiDay: num(s.aiDay),
    reputation: Array.isArray(s.reputation) ? s.reputation.filter((r): r is Reputation => !!r && typeof r.zone === "string" && typeof r.name === "string" && typeof r.terms === "string") : [],
  };
}

/** What whoever hosts the cell allows at most; 0 for no ceiling. */
export const ceiling = (p: S["Protection"], k: Field) => num(p.ceilings?.[k]);

export type Field = "mailHour" | "mailDay" | "bandwidth" | "fanOut" | "aiDay";
export type Key = "bans" | "appSec" | "communityBlocklist" | "mail" | "mailHold" | "bandwidth" | "fanOut" | "aiDay";
export type Guard = {
  key: Key;
  icon: IconName;
  label: string;
  /** What comes to its gate, as the picture names it. */
  what: string;
  /** stop: nothing of it passes. narrow: only so much fits through. */
  way: "stop" | "narrow";
  side: "in" | "out";
  /** What it keeps out while it is on. */
  does: string;
  /** What could go wrong while it is off. */
  risk: string;
  /** How the agent says that it is off, in six words or so. */
  gap: string;
  /** Its numbers, with what each counts. */
  fields: { key: Field; unit: string }[];
  /** Switches it on again, as a new cell has it. */
  on: Change;
  off: Change;
  /** Off from the start: no gap while it is off. */
  extra?: boolean;
};

export const GUARDS: Guard[] = [
  { key: "bans", icon: "lock", label: "Keep attackers out", what: "Attackers", way: "stop", side: "in", does: "An address that guesses passwords or looks for weak spots is refused for 4 hours.", risk: "They can try passwords for ever.", gap: "Attackers may try for ever.", fields: [], on: { bans: true }, off: { bans: false } },
  { key: "appSec", icon: "shield", label: "Stop known attacks", what: "Known attacks", way: "stop", side: "in", does: "A request that uses a known vulnerability in web software is stopped before it reaches an app.", risk: "A known vulnerability in an app gives them access.", gap: "Known attacks reach your apps.", fields: [], on: { appSec: true }, off: { appSec: false } },
  { key: "communityBlocklist", icon: "team", label: "Learn from others", what: "Attackers others met", way: "stop", side: "in", does: "Addresses that attacked other servers are refused here too. In return your cell shares the addresses it caught.", risk: "Your cell then knows only its own attackers.", gap: "", fields: [], on: { communityBlocklist: true }, off: { communityBlocklist: false }, extra: true },
  { key: "mail", icon: "mail", label: "Limit each mail sender", what: "Mail per sender", way: "narrow", side: "out", does: "Past the limit the rest waits and goes out later. Nothing is lost.", risk: "A stolen mailbox can send spam without end.", gap: "One mailbox may send without end.", fields: [{ key: "mailHour", unit: "an hour" }, { key: "mailDay", unit: "a day" }], on: { mailHour: 100, mailDay: 500 }, off: { mailHour: 0, mailDay: 0 } },
  { key: "mailHold", icon: "mx", label: "Hold a sender who spams", what: "Spam from inside", way: "stop", side: "out", does: "A mailbox that suddenly sends far more than usual is held, and you decide.", risk: "Spam goes on until a person notices.", gap: "Nobody stops spam from inside.", fields: [], on: { mailHold: true }, off: { mailHold: false } },
  { key: "bandwidth", icon: "out", label: "Slow down a flood", what: "Traffic per app", way: "narrow", side: "out", does: "Each app sends out at most this much, so nobody can use it to flood others.", risk: "A hijacked app can flood others at full speed.", gap: "Any app may flood others.", fields: [{ key: "bandwidth", unit: "Mbit/s" }], on: { bandwidth: 50 }, off: { bandwidth: 0 } },
  { key: "fanOut", icon: "net", label: "Disconnect an app that scans", what: "Scans from an app", way: "stop", side: "out", does: "An app that contacts more servers than this in a minute goes off the network at once.", risk: "A hijacked app can look for victims.", gap: "An app may scan the internet.", fields: [{ key: "fanOut", unit: "servers a minute" }], on: { fanOut: 1000 }, off: { fanOut: 0 } },
  { key: "aiDay", icon: "ai", label: "Cap each app's AI", what: "AI per app", way: "narrow", side: "out", does: "An app's AI stops for the day at this amount, so a script cannot run up your bill.", risk: "A script can spend your month's budget.", gap: "An app's AI has no limit.", fields: [{ key: "aiDay", unit: "tokens a day" }], on: { aiDay: 10_000_000 }, off: { aiDay: 0 } },
];

export function isOn(s: Settings, k: Key): boolean {
  if (k === "mail") return s.mailHour > 0 || s.mailDay > 0;
  // Known attacks are caught by the same watch that bans.
  if (k === "appSec") return s.bans && s.appSec;
  return !!s[k];
}

/** The protections that are off and should not be, the first to close first. */
export const gaps = (s: Settings) => GUARDS.filter((g) => !g.extra && !isOn(s, g.key) && !(g.key === "appSec" && !s.bans));

/** What puts g back as it is now: its part of the settings. */
export function was(s: Settings, g: Guard): Change {
  return Object.fromEntries(Object.keys(g.on).map((k) => [k, s[k as keyof typeof s]]));
}

// The lists people know, with the terms the API gives for each
// (internal/cell/reputation.go): what someone reads before switching one
// on. Any other list works by its address.
const SPAMHAUS = "https://www.spamhaus.org/organization/dnsblusage/";
export const LISTS: Reputation[] = [
  { zone: "zen.dq.spamhaus.net", name: "Spamhaus, addresses", keyed: true, terms: "Needs the key of your Spamhaus account. The free account is for non-commercial use; a company's mail needs a paid one.", termsUrl: SPAMHAUS },
  { zone: "dbl.dq.spamhaus.net", name: "Spamhaus, domains", keyed: true, terms: "Needs the key of your Spamhaus account. The free account is for non-commercial use; a company's mail needs a paid one.", termsUrl: SPAMHAUS },
  { zone: "bl.spamcop.net", name: "SpamCop", terms: "Publishes no terms of use. Read its page before you turn it on.", termsUrl: "https://www.spamcop.net/bl.shtml" },
  { zone: "multi.surbl.org", name: "SURBL", terms: "Free for fewer than 1,000 people or 250,000 mails a day. Past that, a paid data feed.", termsUrl: "https://www.surbl.org/usage-policy" },
  { zone: "multi.uribl.com", name: "URIBL", terms: "Free only for non-commercial use with fewer than 100,000 questions a day. Past that, a paid data feed.", termsUrl: "https://uribl.com/about.shtml" },
];
