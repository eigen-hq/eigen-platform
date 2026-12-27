// Who gets in to a made-up app, and how much (E-541, E-545): its reach
// rules with the check that answers for them, the cell's places, limits,
// what it sends out and the visitor check; and the apps it uses for people.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";
import { answer, Refused } from "./server.ts";

type S = components["schemas"];
type Rule = S["ReachRule"];
type Match = S["RuleMatch"];
type Me = { username: string; role: string };
type From = { address?: string; country?: string; person?: string; mesh?: boolean };
type Spec = { rules?: Rule[]; access?: { groups?: string[]; limits?: S["RouteLimit"][]; ports?: { name: string }[] }; needs?: { bandwidth?: number | null; internet?: boolean } };
type Attack = { app: string; title: string; paths?: string[]; since: string; until: string; by: string; why?: string };

const ORDER = "A deny wins, also for every path below its own. Then the allow rules of the most specific path or port that has any are its whole list: one that holds lets the visitor in, and the least it asks of them wins. Without allow rules the app's reach decides who opens it and what it needs decides where it connects. Limits and the visitor check add up.";
let places: { name: string; addresses: string[]; why?: string }[] = [
  { name: "Office Berlin", addresses: ["203.0.113.0/28"], why: "The office's line" },
  { name: "Nordlicht", addresses: ["198.51.100.20"], why: "Our partner, reads our calendars" },
];
let attacks: Attack[] = [];
let seeded: Cell | undefined;
// What an approved change writes: the mock's approve knows nothing of it.
const waits = new Map<string, () => void>();

const specOf = (a: S["App"]) => a.spec as Spec;
const usersOf = (c: Cell, place: string) => c.apps.filter((a) => specOf(a).rules?.some((r) => [...(r.when ?? []), ...(r.except ?? [])].some((m) => m.places?.includes(place)))).map((a) => a.name);
export const underAttack = () => (attacks = attacks.filter((x) => Date.parse(x.until) > Date.now()));

// 203.0.113.0/28 holds its addresses; IPv4 is enough for the mock.
const num = (ip: string) => ip.split(".").reduce((n, p) => n * 256 + Number(p), 0);
const within = (ip: string, range: string) => {
  const [base = "", bits = "32"] = range.split("/");
  const size = 2 ** (32 - Number(bits));
  return Math.floor(num(ip) / size) === Math.floor(num(base) / size);
};
const isAddress = (x: string) => /^(\d{1,3}\.){3}\d{1,3}(\/\d{1,2})?$/.test(x) || /^[0-9a-f:]+(\/\d{1,3})?$/i.test(x);

function where(m: Match, f: From): boolean {
  const ip = f.mesh ? "" : (f.address ?? "");
  return (
    (!m.mesh || !!f.mesh) &&
    (!m.network || !!f.mesh || within(ip, "203.0.113.0/28")) &&
    (!m.places?.length || m.places.some((n) => ip && places.find((p) => p.name === n)?.addresses.some((r) => within(ip, r)))) &&
    (!m.addresses?.length || m.addresses.some((r) => ip && within(ip, r))) &&
    (!m.countries?.length || (!f.mesh && m.countries.includes(f.country ?? "")))
  );
}
const identity = (m: Match) => !!m.signedIn || !!m.groups?.length || !!m.people?.length;
const holds = (r: Rule, f: From) => (!r.when?.length || r.when.some((m) => where(m, f))) && !r.except?.some((m) => where(m, f));

function judge(c: Cell, a: S["App"], rules: Rule[], f: From, path: string, port: string): S["ReachAnswer"] {
  const groups = f.person ? (c.users.find((u) => u.username === f.person)?.groups ?? []) : [];
  const here = rules.filter((r) => (r.direction ?? "in") === "in" && (port ? r.port === port : !r.port && path.startsWith(r.path ?? "")));
  const deny = !f.mesh && here.find((r) => r.effect === "deny" && holds(r, f));
  if (deny) return { allow: false, rule: deny.name, why: `rule "${deny.name}" keeps it out` };
  const allows = here.filter((r) => r.effect === "allow" || r.effect === "signIn");
  const best = Math.max(-1, ...allows.map((r) => (r.path ?? "").length));
  const list = allows.filter((r) => (r.path ?? "").length === best);
  const own = specOf(a).access?.groups ?? a.groups;
  let d: S["ReachAnswer"] | undefined;
  if (list.length) {
    let ask: S["ReachAnswer"] | undefined;
    for (const r of list) {
      if (!f.mesh && r.except?.some((m) => where(m, f))) continue;
      for (const m of r.when?.length ? r.when : [{}]) {
        if (d || (!f.mesh && !where(m, f))) continue;
        if (r.effect !== "signIn" && !identity(m)) d = { allow: true, rule: r.name, why: `rule "${r.name}" lets it in` };
        else if (f.person && (!m.groups?.length || m.groups.some((g) => groups.includes(g))) && (!m.people?.length || m.people.includes(f.person))) d = { allow: true, signIn: true, rule: r.name, why: `rule "${r.name}" lets ${f.person} in, signed in` };
        else if (!f.person) ask ??= { allow: true, signIn: true, rule: r.name, groups: m.groups, people: m.people, why: `rule "${r.name}" lets in who signs in` };
      }
    }
    const names = list.map((r) => `"${r.name}"`).join(", ");
    d ??= ask ?? { allow: false, why: f.person ? `signed in as ${f.person}, but no allow rule of this target lets them in (${names})` : `only the allow rules of this target let people in (${names}), and none holds` };
  } else if (port) d = { allow: true, why: "its port is open to everyone who reaches the cell's address" };
  else if (a.reach === "network" && !f.mesh && !within(f.address ?? "", "203.0.113.0/28")) d = { allow: false, why: "its reach is the company network alone" };
  else d = { allow: true, ...(a.open ? {} : { signIn: true, groups: own }), why: `its reach: ${a.reach === "network" ? "the company network and the mesh" : a.open ? "anyone who reaches the cell" : "people signed in to the cell"}` };
  if (d.allow && d.signIn && f.person && own.length && !own.some((g) => groups.includes(g))) return { allow: false, rule: d.rule, why: `${f.person} is in none of the app's groups (${own.join(", ")})` };
  if (d.allow && !f.mesh) for (const r of here) if ((r.effect === "limit" || r.effect === "check") && holds(r, f)) Object.assign(d, r.effect === "limit" ? { limits: [...(d.limits ?? []), r.name] } : { check: true });
  return d;
}

// What the platform refuses before anything is set, the common cases of it.
function fit(a: S["App"], rules: Rule[]) {
  const no = (code: string, msg: string, detail: string, next: { text: string; operation?: string }[] = []) => new Refused(409, msg, { code, detail, next });
  if (a.owner || a.copyOf) throw no("rule-personal", "A personal app takes no rules", "Only its owner opens it, from anywhere.");
  for (const [i, r] of rules.entries()) {
    if (rules.findIndex((x) => x.name === r.name) !== i) throw new Refused(400, "Two rules have one name", { code: "rule-name", detail: `"${r.name}" is named twice: answers name the rule that decided.` });
    if (r.path && !r.path.startsWith("/")) throw new Refused(400, "That is no path a rule can hold", { code: "rule-path", detail: `"${r.path}": a path starts with /.` });
    if (r.direction !== "out" && !r.port && !a.url) throw no("rule-no-web", "The app has no web address", "Nobody opens it in a browser: the apps that use it reach it inside the cell.");
    if (r.effect === "deny" && [...(r.when ?? [])].some(identity)) throw no("rule-identity", "The cell's sign-in lets people in; it keeps nobody out", `Rule "${r.name}" keeps out by who someone is: let in the others instead.`);
    for (const n of [...(r.when ?? []), ...(r.except ?? [])].flatMap((m) => m.places ?? []))
      if (!places.some((p) => p.name === n)) throw no("rule-place", `There is no place "${n}"`, `Rule "${r.name}" names it.`, [{ text: "Make the place first.", operation: "setPlace" }]);
    if ((r.direction ?? "in") === "in" && r.effect === "deny" && !r.when?.length && !r.except?.length)
      throw no("rule-locks-out", `Nobody would open ${r.path ?? "the app"}`, `Rule "${r.name}" keeps everyone out.`, [{ text: "Say who may still get in, or pause the app." }]);
  }
}

const list = (x: string[]) => x.join(" or ");
function matchWords(m: Match): string {
  const who = m.groups?.length ? `members of ${list(m.groups)}` : m.people?.length ? list(m.people) : m.signedIn ? "people signed in" : "";
  const at = [m.places?.length && `from ${list(m.places)}`, m.countries?.length && `from ${list(m.countries)}`, m.addresses?.length && `from ${list(m.addresses)}`, m.network && "from the company network", m.mesh && "in the mesh", m.internet && "the internet", m.apps && "the cell's other apps", m.names?.length && list(m.names)].filter(Boolean).join(" ");
  return [who, at].filter(Boolean).join(" ") || "everyone";
}
const words = (r: Rule) => (r.when?.length ? r.when.map(matchWords).join(", or ") : "everyone") + (r.except?.length ? `, but not ${r.except.map(matchWords).join(" or ")}` : "");
function lines(a: S["App"], rules: Rule[]): S["RuleLine"][] {
  const target = (path: string, port = ""): S["RuleLine"] => {
    const here = rules.filter((r) => (r.direction ?? "in") === "in" && (port ? r.port === port : !r.port && (path || "/").startsWith(r.path ?? "")));
    const best = Math.max(-1, ...here.filter((r) => r.effect === "allow" || r.effect === "signIn").map((r) => (r.path ?? "").length));
    const lets = here.filter((r) => (r.effect === "allow" || r.effect === "signIn") && (r.path ?? "").length === best);
    const parts = here.filter((r) => r.effect === "deny").map((r) => `nobody ${words(r)} gets in (rule "${r.name}")`);
    parts.push(lets.length ? `only ${lets.map(words).join("; or ")} (rule ${lets.map((r) => `"${r.name}"`).join(", ")})` : "people signed in to the cell (its reach)");
    return { target: port ? `port:${port}` : path ? `web:${path}` : "web", text: `${port ? `Port ${port}` : path || "The app"}: ${parts.join("; ")}.`, rules: here.map((r) => r.name), raw: [`route ${path || "/"} from ${lets.length ? lets.flatMap((r) => (r.when ?? []).flatMap((m) => [...(m.addresses ?? []), ...(m.places ?? []).flatMap((n) => places.find((p) => p.name === n)?.addresses ?? []), ...(m.countries ?? []).map((x) => `country ${x}`)])).join(", ") || "everyone" : "everyone"}: sign-in, then the app`] };
  };
  const out = rules.filter((r) => r.direction === "out");
  return [
    ...(a.url ? [target(""), ...[...new Set(rules.filter((r) => r.path).map((r) => r.path!))].map((p) => target(p))] : []),
    ...(specOf(a).access?.ports ?? []).map((p) => target("", p.name)),
    { target: "out", text: out.length ? `It connects ${out.map((r) => `${r.effect === "deny" ? "never to" : "only to"} ${words(r)} (rule "${r.name}")`).join("; ")}.` : "It connects to what it needs: the internet on ports 80 and 443, and the cell's other apps.", rules: out.map((r) => r.name), raw: [] },
  ];
}

/** Answers the app's rules, limits, places and visitor check; undefined for any other path. */
export function doors(c: Cell, me: Me, method: string, a: string, b: string | undefined, d: string | undefined, e: string | undefined, body: Record<string, unknown>): { answer: unknown } | undefined {
  const admin = me.role === "admin", reads = admin || me.role === "auditor" || me.role === "agent";
  if (seeded !== c) {
    seeded = c;
    const cloud = c.apps.find((x) => x.name === "nextcloud");
    if (cloud)
      specOf(cloud).rules = [
        { name: "Germany and the office", effect: "allow", when: [{ countries: ["DE"] }, { places: ["Office Berlin"] }], why: "Nobody works abroad" },
        { name: "Calendars for the partner", path: "/remote.php/dav", effect: "allow", when: [{ places: ["Nordlicht"] }, { signedIn: true, countries: ["DE"] }] },
      ];
  }
  for (const [name, write] of waits) {
    const phase = c.changes.find((x) => x.name === name)?.phase;
    if (phase === "Succeeded") write();
    if (phase !== "WaitingForApproval") waits.delete(name);
  }
  const may = (ok: boolean) => {
    if (!ok) throw new Refused(403, "admins only");
  };
  if (a === "promises" && !b && method === "GET") {
    may(admin);
    return { answer: answer(c, "GET", "/v0/me/promises", new URLSearchParams(), {}) };
  }
  if (a === "places") {
    may(method === "GET" ? reads : admin);
    if (method === "GET" && !b) return { answer: { places: places.map((p) => ({ ...p, usedBy: usersOf(c, p.name) })) } satisfies S["Places"] };
    if (method === "PUT" && b) {
      const addresses = (body.addresses as string[] | undefined) ?? [];
      if (!/^[A-Za-z0-9 .\-_&]{1,63}$/.test(b)) throw new Refused(400, "Name the place in words", { code: "place-name", detail: `"${b}": up to 63 letters, digits, spaces and . - _ &, such as Office Berlin.` });
      const bad = addresses.find((x) => !isAddress(x));
      if (bad || !addresses.length) throw new Refused(400, bad ? "That is no address or range" : "A place holds 1 to 64 addresses or ranges", { code: "place-addresses", detail: `${bad ? `"${bad}". ` : ""}Give the office's or partner's addresses, such as 203.0.113.7 or 203.0.113.0/28, IPv6 alike.` });
      const p = { name: b, addresses, ...(body.why ? { why: String(body.why) } : {}) };
      places = places.some((x) => x.name === b) ? places.map((x) => (x.name === b ? p : x)) : [...places, p];
      return { answer: p };
    }
    if (method === "DELETE" && b) {
      if (!places.some((x) => x.name === b)) throw new Refused(404, `There is no place "${b}"`, { code: "place-none", next: [{ text: "See the places.", operation: "listPlaces" }] });
      const used = usersOf(c, b);
      if (used.length) throw new Refused(409, `${b} is named by the rules of ${used.join(", ")}`, { code: "place-in-use", detail: "A rule without its place would let in, or keep out, nobody: change those rules first.", next: [{ text: "Change the apps' rules.", operation: "setReachRules" }] });
      places = places.filter((x) => x.name !== b);
      return { answer: { says: `${b} is gone` } };
    }
    return undefined;
  }
  if (a !== "apps" || !b || !d || !["rules", "limits", "bandwidth", "under-attack", "app-tools"].includes(d)) return undefined;
  const app = c.apps.find((x) => x.name === b);
  if (!app) throw new Refused(404, `app ${b}: not found`);
  const title = app.title || app.name, spec = specOf(app);
  const rules = spec.rules ?? [];
  const change = (patch: Record<string, unknown>, reason: string, write: () => void) => {
    const ch = answer(c, "PATCH", `/v0/apps/${b}`, new URLSearchParams(), { patch, reason: String(body.reason || reason) }) as S["ChangeRequest"];
    waits.set(ch.name, write);
    return { answer: ch };
  };
  if (d === "rules" && e === "check" && method === "POST") {
    may(reads);
    const from = body.from as From | undefined;
    if (!from?.address && !from?.mesh && !from?.country) throw new Refused(400, "Say who asks, or where the app connects", { code: "check-what", detail: "from (an address, a country, or the mesh, and the person if it matters) with a path or a port, or to (an address or the cell's apps, with a port)." });
    if (from.person && !c.users.some((u) => u.username === from.person)) throw new Refused(404, `Nobody in the cell is called "${from.person}"`, { code: "check-person", detail: "Name them by their username." });
    if (body.rules) fit(app, body.rules as Rule[]);
    const path = String(body.path || "/");
    const ahead = [
      ...(app.cutOff ? ["the app is disconnected for a malicious package: nobody reaches it until an admin puts it back"] : []),
      ...(app.firstSignIn.pending ? ["until an admin marks its setup done, only the cell's admins open it"] : []),
      ...(underAttack().some((x) => x.app === b) ? ["it is under attack: every browser passes the visitor check first"] : []),
      ...(spec.access?.limits ?? []).filter((l) => path.startsWith(l.path)).map((l) => `its limit on ${l.path} holds for each visitor (setRouteLimits)`),
      "an address the cell's detection caught is refused for 4 hours whatever the rules say (listBans)",
    ];
    return { answer: { ...judge(c, app, (body.rules as Rule[] | undefined) ?? rules, from, path, String(body.port ?? "")), ahead, order: ORDER, tried: body.rules ? "the rules sent, not set" : "the app's rules" } satisfies S["ReachAnswer"] };
  }
  if (d === "rules" && !e && method === "GET") {
    may(reads);
    return { answer: { app: b, title, reach: app.reach, rules, lines: lines(app, rules), order: ORDER, places: places.filter((p) => usersOf(c, p.name).includes(b)) } satisfies S["ReachRules"] };
  }
  may(admin);
  if (d === "rules" && !e && method === "PUT") {
    const next = (body.rules as Rule[] | undefined) ?? [];
    if (JSON.stringify(next) === JSON.stringify(rules)) throw new Refused(409, `${title} has these rules already`, { code: "rule-same", detail: "Nothing to change.", next: [{ text: "See them in words.", operation: "getReachRules" }] });
    fit(app, next);
    return change({ rules: next.length ? next : null }, next.length ? `set who reaches ${title} and where it connects: ${next.length} rules` : `take ${title}'s reach rules away: its reach and needs decide again`, () => (spec.rules = next));
  }
  if (d === "limits" && method === "PUT") {
    const limits = (body.limits as S["RouteLimit"][] | undefined) ?? [];
    if (!app.url) throw new Refused(409, `${title} has no web address`, { code: "limits-no-web", detail: "Limits hold for visitors of a web address; the apps that use it reach it inside the cell." });
    for (const l of limits) {
      if (!/^\/[A-Za-z0-9._~%/-]*$/.test(l.path)) throw new Refused(400, "That is no path of the app", { code: "limits-path", detail: `"${l.path}": a path starts with / and holds letters, digits and . _ ~ % / - only.` });
      if (limits.filter((x) => x.path === l.path).length > 1) throw new Refused(400, "A path has one limit", { code: "limits-path", detail: `${l.path} is named twice.` });
      if (!l.perMinute && !l.perDay && !l.maxBody) throw new Refused(400, "This limit has no number yet", { code: "limits-empty", detail: `Say for ${l.path} how many requests a minute or a day one visitor may make, or how large an upload may be.` });
    }
    return change({ access: { limits: limits.length ? limits : null } }, `limit what one visitor does on ${title}`, () => (spec.access = { ...spec.access, limits }));
  }
  if (d === "bandwidth" && method === "PUT") {
    const mbit = Number(body.mbit);
    if (!Number.isInteger(mbit) || mbit < 0 || mbit > 10000) throw new Refused(400, "An app sends at most 10000 Mbit/s", { code: "bandwidth-range", detail: `${String(body.mbit)} Mbit/s is out of range; 0 takes the cell's own, 50 Mbit/s.` });
    return change({ needs: { bandwidth: mbit || null } }, `let ${title} send at most ${mbit || 50} Mbit/s`, () => (spec.needs = { ...spec.needs, bandwidth: mbit || undefined }));
  }
  if (d === "under-attack" && method === "PUT") {
    if (!app.url) throw new Refused(409, `${title} has no web address`, { code: "attack-no-web", detail: "Only visitors of a web address can be checked." });
    const was = attacks.find((x) => x.app === b);
    attacks = attacks.filter((x) => x.app !== b);
    if (!body.on) return { answer: { app: b, on: false, says: `${title} lets every visitor in again without a check.` } };
    const minutes = Number(body.minutes ?? 60), paths = body.paths as string[] | undefined, now = Date.now();
    if (!(minutes >= 1 && minutes <= 10080)) throw new Refused(400, "The check lasts from a minute to a week", { code: "attack-minutes", detail: `${minutes} minutes is out of range; it ends by itself and can be switched on again.` });
    const until = new Date(now + minutes * 60_000).toISOString();
    attacks.push({ app: b, title, paths, since: was?.since ?? new Date(now).toISOString(), until, by: me.username, ...(body.reason ? { why: String(body.reason) } : {}) });
    return { answer: { app: b, on: true, paths, until, says: `${title} checks its visitors on ${paths?.length ? paths.join(", ") : "every page"}: every browser solves a small sum once, invisibly, before it gets in. It takes about half a minute to start.` } };
  }
  if (d === "app-tools" && method === "PUT") {
    const uses = (body.appTools as { app: string; groups?: string[] }[] | undefined) ?? [];
    return change({ access: { appTools: uses.length ? uses : null } }, `set the apps ${title} uses for people`, () => (app.appTools = uses.map((u) => ({ app: u.app, title: c.apps.find((x) => x.name === u.app)?.title || u.app, groups: u.groups ?? [], here: true, tools: true }))));
  }
  return undefined;
}
