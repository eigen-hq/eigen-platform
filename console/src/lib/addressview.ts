// The Addresses page's facts (E-552), from the API only: every address of
// the cell by how open it is, and what its DNS still needs.
import type { components } from "./api/schema";

type S = components["schemas"];
type App = S["App"];

/** 0: open to anyone, no sign-in; 1: from anywhere, with a sign-in; 2: only from the company's network. */
export type Zone = 0 | 1 | 2;

export type Address = {
  key: string;
  host: string;
  url: string;
  /** What it is, in people's words: the app's title, or Mail. */
  what: string;
  app?: App;
  zone: Zone;
  /** The app's own name, while or once it leads to it. */
  own?: S["DomainState"];
  aliases: S["DomainState"][];
};

/** Where an app sits (E-528): empty reach is no address people open. */
export function zoneOf(a: Pick<App, "reach" | "open">): Zone | null {
  if (a.reach === "network") return 2;
  if (a.reach === "signedIn") return 1;
  if (a.reach === "anyone") return a.open ? 0 : 1;
  return null;
}

/** The company's addresses: each app people open in a browser (no personal app, no copy), and the mail server's name. */
export function addresses(apps: App[], mail?: S["MailServer"]): Address[] {
  const out: Address[] = [];
  for (const a of apps) {
    const zone = zoneOf(a);
    if (zone === null || a.owner || a.copyOf || !a.url?.startsWith("https://")) continue;
    out.push({ key: a.name, host: new URL(a.url).host, url: a.url, what: a.title || a.name, app: a, zone, own: a.domain, aliases: a.aliases ?? [] });
  }
  if (mail) out.push({ key: "mail", host: mail.host, url: "", what: "Mail", zone: 1, aliases: [] });
  return out.sort((x, y) => x.zone - y.zone || x.host.localeCompare(y.host));
}

/** A name of an app's own that does not lead to it yet. */
export const waiting = (a: Address): S["DomainState"][] => [...(a.own ? [a.own] : []), ...a.aliases].filter((d) => d.state !== "Live");

/** The DNS records by what the cell does about them. */
export function records(dns: S["DNS"]) {
  const by = (s: S["DNSStep"]["state"]) => dns.records.filter((r) => r.state === s);
  return { set: by("set"), add: by("add"), change: by("change"), hand: by("hand"), spare: by("spare"), unknown: by("unknown") };
}

export type Cert = S["Certificates"]["certificates"][number];

/** The certificate a host is served with (E-566): the one of its exact name, else the wildcard of its domain. */
export function certOf(host: string, certs: Cert[]): Cert | undefined {
  const parent = host.slice(host.indexOf(".") + 1);
  return certs.find((c) => c.names.includes(host)) ?? certs.find((c) => c.names.includes(`*.${parent}`));
}

/** The cell's wildcard: one certificate every address of the cell shares, its services' too (E-604). */
export const shared = (c: Cert) => c.names.some((n) => n.startsWith("*."));

/** What a certificate is for, in people's words. */
export const certFor = (c: Cert) => (shared(c) ? "all your cell's addresses" : (c.names[0] ?? c.name));

/** How much of a certificate's life is over, 0 to 100; 0 before it is issued. */
export function lifeOver(c: Cert, now = Date.now()): number {
  if (!c.notBefore || !c.notAfter) return 0;
  const a = Date.parse(c.notBefore), b = Date.parse(c.notAfter);
  return b > a ? Math.min(100, Math.max(0, ((now - a) / (b - a)) * 100)) : 100;
}

/** A date on a card: "3 Mar", with the year when it is another year. */
export function shortDay(iso: string, now = Date.now()): string {
  const d = new Date(iso);
  return d.toLocaleDateString("en-GB", { day: "numeric", month: "short", ...(d.getFullYear() === new Date(now).getFullYear() ? {} : { year: "numeric" }) });
}

/** What a step of the way from the browser to the app says (E-577). */
export type Step = { key: "browser" | "name" | "cert" | "door" | "app"; state: "ok" | "wait" | "bad" | "later"; note: string };

/**
 * The way of one address: the browser, its name, its certificate, the door
 * and the app. An own name that does not lead there yet goes first: it is
 * the one that needs a look. What comes after the first gap waits for it.
 */
export function wayOf(a: Address, cert?: Cert, now = Date.now()): { host: string; steps: Step[] } {
  const w = waiting(a)[0];
  const ends = cert?.notAfter;
  const over = !!ends && Date.parse(ends) < now;
  const name: Step = { key: "name", state: w?.state === "Waiting" ? "wait" : "ok", note: w?.state === "Waiting" ? "no record leads here yet" : "leads to your cell" };
  const lock: Step = w
    ? { key: "cert", state: w.state === "Waiting" ? "later" : "wait", note: w.state === "Waiting" ? "comes by itself after the record" : "on its way" }
    : cert?.late
      ? { key: "cert", state: over ? "bad" : "wait", note: ends ? `did not renew, ${over ? "ended" : "ends"} ${shortDay(ends, now)}` : "not issued yet" }
      : { key: "cert", state: "ok", note: ends ? `until ${shortDay(ends, now)}, renews itself` : "renews itself" };
  const after = w || lock.state === "bad" ? "later" : "ok";
  return {
    host: w?.name ?? a.host,
    steps: [
      { key: "browser", state: "ok", note: "someone types it in" },
      name,
      lock,
      { key: "door", state: after, note: ["open to everyone", "asks to sign in", "only in your office"][a.zone]! },
      { key: "app", state: after, note: a.what },
    ],
  };
}

/** What a record is for in a word or two; the API says it in a sentence. */
export function recordWord(r: { type: string; name: string; for: string }): string {
  if (/SPF/.test(r.for)) return "Who may send mail";
  if (/DKIM/.test(r.for)) return "Mail signature";
  if (/DMARC/.test(r.for)) return "Forged mail";
  if (r.type === "PTR") return "Mail server, way back";
  if (r.type === "MX") return "Incoming mail";
  if (r.name.startsWith("*.")) return "Every app";
  return r.for.replace(/^mail: /, "").replace(/^the /, "").replace(/^./, (c) => c.toUpperCase());
}
