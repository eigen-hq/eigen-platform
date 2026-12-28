// How the cell protects itself (E-541), a mail sender held or given a limit
// of its own, and the zones whose DNS the cell may set (E-538): played in
// memory, with the refusals the API gives.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type Refuse = (status: number, text: string, parts?: { code?: string; detail?: string; next?: { text: string; operation?: string }[] }) => Error;
type Reputation = { zone: string; domains?: boolean; keyed?: boolean; name: string; terms: string; termsUrl?: string };
type Settings = {
  bans: boolean; appSec: boolean; communityBlocklist: boolean; office: string[];
  mailHour: number; mailDay: number; mailHold: boolean; bandwidth: number; fanOut: number; aiDay: number;
  reputation: Reputation[]; reputationKey: boolean;
};

// Somebody switched the web firewall off a while ago and forgot it.
let settings: Settings = { bans: true, appSec: false, communityBlocklist: false, office: [], mailHour: 100, mailDay: 500, mailHold: true, bandwidth: 50, fanOut: 1000, aiDay: 10_000_000, reputation: [], reputationKey: false };
let touched = false;

const KNOWN: Reputation[] = [
  { zone: "zen.spamhaus.org", name: "Spamhaus ZEN", terms: "Free only for non-commercial use at modest volume, and never through a public DNS resolver such as 8.8.8.8, which Spamhaus refuses.", termsUrl: "https://www.spamhaus.org/organization/dnsblusage/" },
  { zone: "zen.dq.spamhaus.net", keyed: true, name: "Spamhaus ZEN (Data Query Service)", terms: "Needs the key of a Spamhaus Data Query Service account. The free account is for non-commercial use at modest volume; a company's mail needs a paid one.", termsUrl: "https://www.spamhaus.org/organization/dnsblusage/" },
  { zone: "dbl.dq.spamhaus.net", keyed: true, domains: true, name: "Spamhaus DBL (Data Query Service)", terms: "Needs the key of a Spamhaus Data Query Service account. The free account is for non-commercial use at modest volume; a company's mail needs a paid one.", termsUrl: "https://www.spamhaus.org/organization/dnsblusage/" },
  { zone: "bl.spamcop.net", name: "SpamCop", terms: "SpamCop publishes no terms of use for its list. Read its page before you switch it on.", termsUrl: "https://www.spamcop.net/bl.shtml" },
  { zone: "multi.surbl.org", domains: true, name: "SURBL", terms: "Free for an organisation with fewer than 1,000 people or 250,000 mails a day, never for a provider that filters mail for others; past that, a paid data feed.", termsUrl: "https://www.surbl.org/usage-policy" },
];

/** What each protection that is off leaves open, in the API's words. */
function exposed(p: Settings): string[] {
  return [
    !p.bans && "Bans are off: addresses that scan the cell or guess passwords keep trying, for as long as they like.",
    p.bans && !p.appSec && "The web firewall is off: requests that attack known weaknesses of web apps reach the apps.",
    !p.mailHour && !p.mailDay && "Mail limits are off: a mailbox someone took over sends spam without bound, and the cell's address lands on blocklists.",
    !p.mailHold && "Holding a sender is off: a sender who spams goes on until a person notices.",
    !p.bandwidth && "The bandwidth cap is off: an app someone took over can flood others at the machine's full speed, and the host may disconnect the cell.",
    !p.fanOut && "The fan-out rule is off: an app someone took over can scan the internet without being disconnected.",
    !p.aiDay && "The daily cap on apps' model use is off: an app's AI feature abused by a script spends without bound until the month's budget.",
  ].filter((x): x is string => !!x);
}

/** The settings as this state of the mock reads them: a quiet cell has every
 * protection on, until somebody switches one here. */
const current = (c: Cell): Settings => (c.quiet && !touched ? { ...settings, appSec: true } : settings);

/** GET and PUT /v0/protection answer with this. */
export function protection(c: Cell, guard: S["MailSenders"], banned: number) {
  const s = current(c);
  const off = exposed(s);
  return {
    says: `${off.length ? `${off.length} of the cell's protections are off.` : "Every protection is on."} The ingress refuses ${banned} addresses now; the detection caught 14 in the last day. Most guessed passwords.`,
    settings: { ...s, senders: Object.fromEntries((guard.own ?? []).map((o) => [String(o.address), o])) },
    off,
    today: c.sample ? { banned: 0, caught: 0, reasons: [], refused: 0, days: Array(14).fill(0) } : { banned, caught: 14, reasons: [{ reason: "Guessed passwords", count: 9 }, { reason: "Looked for weak spots", count: 5 }], refused: 312, days: [12, 30, 18, 22, 41, 9, 16, 25, 33, 14, 20, 28, 19, 14] },
    held: c.quiet || c.sample ? [] : (guard.held ?? []),
    apps: [],
  } satisfies S["Protection"];
}

// The zone the cell may set records in, until someone has it forget the key.
let zones: S["DNS"]["zones"] | undefined;
export const zonesOf = (domain: string): S["DNS"]["zones"] => (zones ??= [{ zone: domain, server: "ns1.example.net:53", keyName: "cell-update", algorithm: "hmac-sha256", connected: new Date(Date.now() - 30 * 86_400_000).toISOString() }]);

/** Answers or prepares these calls; undefined leaves the answer to the rest of the mock. */
export function reach(c: Cell, role: string, me: string, guard: S["MailSenders"], refuse: Refuse, method: string, [a, b, d, e]: (string | undefined)[], body: Record<string, unknown>): { answer: unknown } | undefined {
  const admins = (what: string) => {
    if (role !== "admin") throw refuse(403, `only admins ${what}`);
  };
  if (a === "protection" && !b && method === "PUT") {
    admins("change how the cell protects itself");
    const next: Settings = { ...current(c) };
    for (const k of ["bans", "appSec", "communityBlocklist", "mailHold"] as const) {
      const v = body[k];
      if (typeof v === "boolean") next[k] = v;
    }
    const most = { mailHour: 10_000_000, mailDay: 10_000_000, bandwidth: 10_000, fanOut: 10_000_000, aiDay: Number.MAX_SAFE_INTEGER };
    for (const k of Object.keys(most) as (keyof typeof most)[]) {
      const v = body[k];
      if (v === undefined) continue;
      if (typeof v !== "number" || !Number.isInteger(v) || v < 0 || v > most[k]) throw refuse(400, `${k} is a number from 0 (off) up`, { code: "protection-number", detail: `${k} ${String(v)} is out of range.` });
      next[k] = v;
    }
    if (Array.isArray(body.office)) {
      const office = body.office as string[];
      for (const o of office) if (!/^(\d{1,3}\.){3}\d{1,3}(\/\d{1,2})?$|^[0-9a-f:]*:[0-9a-f:]*(\/\d{1,3})?$/i.test(o)) throw refuse(400, "That is not an office address", { code: "protection-office", detail: `"${o}" is no address or range such as 203.0.113.7 or 203.0.113.0/28.` });
      next.office = office;
    }
    if (Array.isArray(body.reputation)) {
      const had = next.reputation.filter((r) => r.keyed).map((r) => r.zone);
      next.reputation = (body.reputation as { zone: string }[]).map(({ zone }) => {
        if (!/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(zone)) throw refuse(400, "That is not a reputation list", { code: "protection-reputation", detail: `"${zone}" is no address DNS can ask, such as bl.spamcop.net.` });
        return KNOWN.find((k) => k.zone === zone) ?? { zone, name: zone, terms: "The cell does not know this list's terms: read them at the list's site before you switch it on." };
      });
      const fresh = next.reputation.filter((r) => r.keyed && !had.includes(r.zone));
      if (fresh.length && !body.reputationKey) throw refuse(400, "Enter the list's key", { code: "protection-reputation-key", detail: `${fresh.map((r) => r.name).join(" and ")} take the key of your account with the list in every query.` });
      next.reputationKey = next.reputation.some((r) => r.keyed);
    }
    settings = next;
    touched = true;
    Object.assign(guard, { hour: next.mailHour, day: next.mailDay, hold: next.mailHold });
    return undefined;
  }
  if (a === "mail" && b === "senders" && d && e === "hold" && method === "POST") {
    admins("hold a sender");
    if (!String(body.why ?? "").trim()) throw refuse(400, "Say why the sender is held", { code: "hold-why" });
    const local = d.split("@")[0]!;
    if (guard.held?.some((h) => h.address === local)) throw refuse(409, `Mail from ${d} is held already`, { code: "hold-already", detail: "An admin decides: release it or lock the mailbox.", next: [{ text: "See the held senders.", operation: "listMailSenders" }] });
    const held: S["HeldSender"] = { address: local, at: new Date().toISOString(), by: me, why: String(body.why), says: `Mail from ${d} waits in the queue until an admin decides.` };
    guard.held = [held, ...(guard.held ?? [])];
    return { answer: { ...held, address: d } };
  }
  if (a === "mail" && b === "sender-limits" && method === "PUT") {
    admins("set a sender's limit");
    const address = String(body.address ?? "").trim().toLowerCase();
    const hour = Number(body.hour), day = Number(body.day);
    if (!/^[^@\s]+@[^@\s]+$/.test(address)) throw refuse(400, "That is no mail address", { code: "sender-address", detail: `"${address}" is no address such as news@example.com.` });
    if (![hour, day].every((n) => Number.isInteger(n) && n >= 0 && n <= 1_000_000)) throw refuse(400, "A limit is a number from 0 to 1,000,000", { code: "sender-limit" });
    const local = address.split("@")[0]!;
    const rest = (guard.own ?? []).filter((o) => o.address !== local);
    guard.own = hour || day ? [...rest, { address: local, hour, day, by: me, at: new Date().toISOString(), ...(body.why ? { why: String(body.why) } : {}) }] : rest;
    return {
      answer: {
        address, hour, day,
        says: hour || day ? `${address} may send ${hour ? `${hour.toLocaleString("en")} mails an hour` : "as many an hour as it likes"} and ${day ? `${day.toLocaleString("en")} a day` : "no limit a day"}; past that the rest waits and goes later.` : `${address} has the same limit as everyone again.`,
        advice: hour || day ? ["Give people a way out: a List-Unsubscribe header and a link in every mail.", "Send it from an address of its own, so people's mail is never held with it."] : [],
      },
    };
  }
  if (a === "dns" && b === "zones" && d && method === "DELETE") {
    admins("change the cell's DNS");
    if (!zones?.some((z) => z.zone === d)) throw refuse(404, `The cell has no key for ${d}`, { code: "dns-zone-unknown", next: [{ text: "See the zones it can update.", operation: "getDNS" }] });
    zones = zones.filter((z) => z.zone !== d);
    return { answer: undefined };
  }
  if (a === "dns" && b === "zones" && d && method === "PUT") {
    admins("change the cell's DNS");
    const q = body as S["DNSZoneRequest"];
    if (q.server.startsWith("wrong")) throw refuse(502, `${q.server} does not answer on TCP`, { code: "dns-server", detail: "Check the server's name and port (53 by default), and that it lets the cell's address in." });
    zones = [...(zones ?? []).filter((z) => z.zone !== d), { zone: d, server: q.server, keyName: q.keyName, algorithm: q.algorithm ?? "hmac-sha256", connected: new Date().toISOString() }];
  }
  return undefined;
}

/** The own names of apps still without a record that lie in a zone the cell has the key for: it adds them. */
export function ownNames(c: Cell, zones: string[]): S["DNSStep"][] {
  return c.apps.flatMap((a) => [...(a.domain ? [a.domain] : []), ...(a.aliases ?? [])].flatMap((d) => {
    const zone = zones.find((z) => d.name.endsWith(`.${z}`));
    return zone && d.state === "Waiting" && d.record ? [{ type: d.record.type, name: d.name, value: d.record.value, for: `${a.title}'s own name`, zone, state: "add" as const }] : [];
  }));
}

/** A name whose record is there: its certificate comes, then it is live. */
export function leads(c: Cell, names: string[]) {
  for (const a of c.apps) for (const d of [...(a.domain ? [a.domain] : []), ...(a.aliases ?? [])]) {
    if (!names.includes(d.name) || d.state !== "Waiting") continue;
    d.state = "Issuing";
    delete d.message;
    setTimeout(() => (d.state = "Live"), 9000).unref();
  }
}

/** What an approved change does to its app where these pages show it: who decides about updates, its version, its internet, its own names. */
export function took(c: Cell, change: Cell["changes"][number]) {
  const a = c.apps.find((x) => x.name === change.app);
  const p = change.patch as { usedFor?: string | null; secondCopy?: boolean; placement?: { site?: string; sensitive?: boolean }; autoUpdate?: boolean; version?: string; needs?: { internet?: boolean; volumes?: { size?: string }[]; database?: { size?: string } }; access?: { domain?: string | null; aliases?: string[]; reach?: string; groups?: string[] } } | null;
  if (!a || !p || change.action !== "update") return;
  const spec = a.spec as { autoUpdate?: boolean; version?: string; needs?: { internet?: boolean } };
  if ("usedFor" in p) a.usedFor = p.usedFor ?? undefined;
  if ("placement" in p) Object.assign(a.spec, { placement: p.placement ?? {} });
  if (typeof p.secondCopy === "boolean") {
    Object.assign(a.spec, { secondCopy: p.secondCopy });
    if (a.data) a.data.secondCopy = p.secondCopy ? "On" : "Off";
  }
  // More room: its volumes and its database hold it at once.
  if (p.needs?.volumes || p.needs?.database) {
    const had = (a.spec as { needs?: { database?: object } }).needs;
    Object.assign(a.spec, { needs: { ...had, ...(p.needs.volumes && { volumes: p.needs.volumes }), ...(p.needs.database && { database: { ...had?.database, ...p.needs.database } }) } });
    if (a.data && p.needs.volumes?.length === 1 && p.needs.volumes[0]!.size) a.data.size = p.needs.volumes[0]!.size;
  }
  if (typeof p.autoUpdate === "boolean") spec.autoUpdate = p.autoUpdate;
  if (typeof p.version === "string") a.version = a.runningVersion = spec.version = p.version;
  if (typeof p.needs?.internet === "boolean") spec.needs = { ...spec.needs, internet: p.needs.internet };
  if (p.access?.groups) a.groups = p.access.groups;
  if (p.access?.reach) Object.assign(a, { reach: p.access.reach });
  if (p.access && ("domain" in p.access || "aliases" in p.access)) {
    const access = { ...(a.spec as { access?: { domain?: string | null; aliases?: string[] } }).access, ...p.access };
    Object.assign(a.spec, { access });
    const had = [...(a.domain ? [a.domain] : []), ...(a.aliases ?? [])];
    const state = (name: string): S["DomainState"] => had.find((d) => d.name === name) ?? { name, state: "Waiting", message: `DNS has no record for ${name} yet`, record: { type: "A", name, value: "203.0.113.7" } };
    if (access.domain) a.domain = state(access.domain);
    else delete a.domain;
    a.aliases = (access.aliases ?? []).map(state);
  }
}
