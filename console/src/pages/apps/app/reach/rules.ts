// An app's reach rules (E-545) in a person's words, and the simple form a
// person picks one with. A rule the form cannot hold whole (an exception, an
// address of its own) is still said in words; changing it goes to the agent.
import type { components } from "../../../../lib/api/schema";
import { groupNames } from "../../../../lib/groupname.ts";

type S = components["schemas"];
export type Rule = S["ReachRule"];
type Match = S["RuleMatch"];
export type Answer = S["ReachAnswer"];
export type From = { address?: string; country?: string; person?: string; mesh?: boolean };

// ISO 3166-1, two letters each; the browser knows their names.
const CODES =
  "AD AE AF AG AI AL AM AO AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GT GU GW GY HK HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TG TH TJ TL TM TN TO TR TT TV TW TZ UA UG US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW";
const region = new Intl.DisplayNames("en", { type: "region" });
export const countryName = (c: string) => region.of(c) ?? c;
export const countries = CODES.split(" ").map((code) => ({ code, name: countryName(code) })).sort((x, y) => x.name.localeCompare(y.name));

export const either = (l: string[]) => (l.length < 2 ? (l[0] ?? "") : `${l.slice(0, -1).join(", ")} or ${l.at(-1)}`);
type Names = Record<string, string>;

function whereWords(m: Match): string {
  return [
    m.countries?.length && `from ${either(m.countries.map(countryName))}`,
    m.places?.length && `from ${either(m.places)}`,
    m.addresses?.length && `from ${m.addresses.length > 2 ? `${m.addresses.length} addresses` : either(m.addresses)}`,
    m.network && "from the company's network",
    m.mesh && "on a device in the cell's network",
  ].filter(Boolean).join(" and ");
}
const whoWords = (m: Match, names: Names) => (m.people?.length ? either(m.people.map((p) => names[p] ?? p)) : m.groups?.length ? `people in ${either(groupNames(m.groups))}` : m.signedIn ? "anyone signed in" : "");

/** Who and where of a rule on who gets in: "people in finance from Germany". */
function inWords(when: Match[], names: Names): string {
  if (!when.length) return "everyone";
  // The same people from several places are one thing to say.
  const who = whoWords(when[0]!, names);
  if (when.every((m) => whoWords(m, names) === who)) return [who || "anyone", either(when.map(whereWords).filter(Boolean))].filter(Boolean).join(" ");
  return either(when.map((m) => [whoWords(m, names) || "anyone", whereWords(m)].filter(Boolean).join(" ")));
}
function outWords(when: Match[]): string {
  if (!when.length) return "the internet";
  return either(
    when.map((m) => {
      const to = [...(m.names ?? []), ...(m.places ?? []), ...(m.addresses ?? []), ...(m.internet ? ["the internet"] : []), ...(m.apps ? ["the cell's other apps"] : [])];
      return `${either(to) || "the internet"}${m.ports?.length ? ` on port ${either(m.ports.map((p) => String(p.port)))}` : ""}`;
    }),
  );
}
const bodySize = (q: string) => q.replace(/^(\d+(?:\.\d+)?)([KMG])i?$/, (_, n: string, u: string) => `${n} ${u}B`);
export function limitWords(l: { perMinute?: number; perDay?: number; maxBody?: string } | undefined): string {
  return [l?.perMinute && `${l.perMinute.toLocaleString("en")} ${l.perMinute === 1 ? "request" : "requests"} a minute`, l?.perDay && `${l.perDay.toLocaleString("en")} a day`, l?.maxBody && `uploads up to ${bodySize(l.maxBody)}`].filter(Boolean).join(", ");
}
const targetWords = (r: { path?: string; port?: string }) => (r.port ? `port ${r.port}` : r.path && r.path !== "/" ? r.path : "");

const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** One rule as a sentence. */
export function ruleWords(r: Rule, names: Names = {}): string {
  if (r.direction === "out") return `${r.effect === "deny" ? "It never connects to" : "It connects only to"} ${outWords(r.when ?? [])}${r.except?.length ? `, but not to ${outWords(r.except)}` : ""}`;
  const who = inWords(r.when ?? [], names);
  const but = r.except?.length ? `, but not ${either(r.except.map((m) => whereWords(m) || "anyone"))}` : "";
  const say = r.effect === "deny" ? `Keeps out ${who}` : r.effect === "limit" ? `${r.limit?.perMinute || r.limit?.perDay ? `At most ${limitWords(r.limit)}` : upper(limitWords(r.limit))} for ${who === "everyone" ? "each visitor" : `each visitor ${who.replace(/^anyone /, "")}`}` : r.effect === "check" ? `Checks the browser of ${who} first` : `Lets in ${who}${r.effect === "signIn" ? ", after signing in" : ""}`;
  const at = targetWords(r);
  return `${at ? `In ${at}: ${say[0]!.toLowerCase()}${say.slice(1)}` : say}${but}`;
}

/** What a person picks: one rule of the common kinds. */
export type Form = {
  dir: "in" | "out";
  effect: "allow" | "deny" | "limit" | "check";
  who: "anyone" | "signedIn" | "groups" | "people";
  groups: string[];
  people: string[];
  countries: string[];
  places: string[];
  network: boolean;
  mesh: boolean;
  /** "" the whole app, "/..." a part of it, "port:<name>" a port. */
  target: string;
  perMinute: number;
  perDay: number;
  /** In MB; 0 for none. */
  upload: number;
  servers: string[];
  internet: boolean;
  apps: boolean;
};
export const blank = (f: Partial<Form> = {}): Form => ({ dir: "in", effect: "allow", who: "anyone", groups: [], people: [], countries: [], places: [], network: false, mesh: false, target: "", perMinute: 0, perDay: 0, upload: 0, servers: [], internet: false, apps: false, ...f });

/** What is missing before the form is a rule; "" when nothing is. */
export function lacks(f: Form): string {
  if (f.dir === "out") return f.servers.length || f.places.length || f.internet || f.apps ? "" : "Say where it may go.";
  if (f.target && !f.target.startsWith("port:") && !/^\/[A-Za-z0-9._~%/-]*$/.test(f.target)) return "A part of the app starts with a slash, such as /api.";
  if (f.who === "groups" && !f.groups.length) return "Pick a group.";
  if (f.who === "people" && !f.people.length) return "Pick a person.";
  if (f.effect === "limit" && !f.perMinute && !f.perDay && !f.upload) return "Say how much one visitor may do.";
  const where = f.countries.length || f.places.length || f.network || f.mesh;
  if (f.effect === "deny" && !where) return "Say from where nobody gets in.";
  if (f.effect === "allow" && !where && f.who === "anyone" && !f.target) return "Say who, or from where.";
  return "";
}

export function toRule(f: Form, others: Rule[], names: Names = {}): Rule {
  const r: Rule = { name: "", effect: f.effect };
  if (f.dir === "out") {
    r.direction = "out";
    r.when = [...(f.servers.length ? [{ names: f.servers }] : []), ...(f.places.length ? [{ places: f.places }] : []), ...(f.internet ? [{ internet: true }] : []), ...(f.apps ? [{ apps: true }] : [])];
  } else {
    // Who someone is counts only where a rule lets in.
    const who: Match = f.effect !== "allow" || f.who === "anyone" ? {} : f.who === "signedIn" ? { signedIn: true } : f.who === "groups" ? { groups: f.groups } : { people: f.people };
    const where: Match[] = [...(f.countries.length ? [{ countries: f.countries }] : []), ...(f.places.length ? [{ places: f.places }] : []), ...(f.network ? [{ network: true }] : []), ...(f.mesh ? [{ mesh: true }] : [])];
    const when = where.length ? where.map((w) => ({ ...who, ...w })) : Object.keys(who).length ? [who] : [];
    if (when.length) r.when = when;
    if (f.target.startsWith("port:")) r.port = f.target.slice(5);
    else if (f.target) r.path = f.target;
    if (f.effect === "limit") r.limit = { ...(f.perMinute && { perMinute: f.perMinute }), ...(f.perDay && { perDay: f.perDay }), ...(f.upload && { maxBody: `${f.upload}Mi` }) };
  }
  // The answers name the rule that decided, so its name is what it does.
  const base = ruleWords(r, names).slice(0, 76);
  let name = base;
  for (let i = 2; others.some((o) => o.name === name); i++) name = `${base} ${i}`;
  return { ...r, name };
}

const canon = (r: Rule) => JSON.stringify([r.direction ?? "in", r.effect, r.path ?? "", r.port ?? "", (r.when ?? []).map((m) => Object.entries(m).sort(([x], [y]) => x.localeCompare(y))), r.except ?? [], r.limit ? [r.limit.perMinute ?? 0, r.limit.perDay ?? 0, r.limit.maxBody ?? ""] : null]);

/** The form of a rule, when the form can hold all of it. */
export function toForm(r: Rule): Form | undefined {
  if (r.effect === "signIn") return undefined;
  const when = r.when ?? [], all = <K extends "countries" | "places" | "names">(k: K) => when.flatMap((m) => m[k] ?? []), m = when[0] ?? {};
  const f = blank({
    dir: r.direction ?? "in",
    effect: r.effect,
    who: m.people?.length ? "people" : m.groups?.length ? "groups" : m.signedIn ? "signedIn" : "anyone",
    groups: m.groups ?? [],
    people: m.people ?? [],
    countries: all("countries"),
    places: all("places"),
    servers: all("names"),
    network: when.some((x) => x.network),
    mesh: when.some((x) => x.mesh),
    internet: when.some((x) => x.internet),
    apps: when.some((x) => x.apps),
    target: r.port ? `port:${r.port}` : (r.path ?? ""),
    perMinute: r.limit?.perMinute ?? 0,
    perDay: r.limit?.perDay ?? 0,
    upload: Number(/^(\d+)Mi$/.exec(r.limit?.maxBody ?? "")?.[1] ?? 0),
  });
  // The form lists places after countries; a rule in another order is the same rule.
  const sorted = (x: Rule) => canon({ ...x, when: [...(x.when ?? [])].sort((a, b) => JSON.stringify(a).localeCompare(JSON.stringify(b))) });
  return sorted(toRule(f, [])) === sorted(r) ? f : undefined;
}

/** Where visitors come from, as the picture shows it: one probe each. */
export type Origin = { key: string; title: string; kind: "place" | "country" | "mesh" | "world"; from: From };
export const countryFrom = (code: string): From => ({ country: code });
export function origins(rules: Rule[], places: { name?: string; addresses?: string[] }[], web: boolean): Origin[] {
  const all = rules.filter((r) => r.direction !== "out").flatMap((r) => [...(r.when ?? []), ...(r.except ?? [])]);
  const named = [...new Set(all.flatMap((m) => m.countries ?? []))];
  return [
    ...places.filter((p) => p.addresses?.length).slice(0, 4).map((p): Origin => ({ key: `place:${p.name}`, title: p.name!, kind: "place", from: { address: p.addresses![0]!.split("/")[0]! } })),
    ...(web ? named.slice(0, 4).map((c): Origin => ({ key: c, title: countryName(c), kind: "country", from: countryFrom(c) })) : []),
    { key: "mesh", title: "Devices in the cell's network", kind: "mesh", from: { mesh: true } },
    // ZZ is no country: whoever no rule names.
    { key: "world", title: all.length ? "The rest of the world" : "The whole world", kind: "world", from: countryFrom("ZZ") },
  ];
}
/** The parts of the app a rule names on its own, the whole app first. */
export function targets(rules: Rule[], ports: string[], web: boolean): [string, string][] {
  const paths = [...new Set(rules.filter((r) => r.direction !== "out" && r.path && r.path !== "/").map((r) => r.path!))].sort();
  return [...(web ? ([["", "The whole app"], ...paths.map((p) => [p, p])] as [string, string][]) : []), ...ports.map((p): [string, string] => [`port:${p}`, `Port ${p}`])];
}
export const targetBody = (t: string) => (t.startsWith("port:") ? { port: t.slice(5) } : t ? { path: t } : {});
/** The platform's reason as a sentence, without the API's names for things. */
export const reason = (t: string) => {
  const s = t.replace(/\s*\([a-z]+[A-Z][A-Za-z]*\)/g, "").trim();
  return s && `${s[0]!.toUpperCase()}${s.slice(1).replace(/\.$/, "")}.`;
};
