// Team and access in plain words (E-552): who is in the company, where each
// person sits, which apps they open, and what stands out about them. Pure,
// so every fact on the pages is the API's and the logic is tested.
import type { components } from "./api/schema";
import { localTimes, whenAt } from "./time.ts";

type S = components["schemas"];
export type User = S["User"];
export type Group = S["Group"];
export type App = S["App"];
export type Agent = S["Agent"];

/** The platform's own groups: the console roles and the agents' accounts. */
export const isRoleGroup = (g: string) => g.startsWith("cell-");
export const AGENTS = "cell-agents";

/** The console roles, by the group that gives each, most rights first; all: what everyone who has it is called. */
export const ROLES = [
  { group: "cell-admins", role: "admin", label: "Admin", all: "Admins", says: "runs the cell: this console with every to-do" },
  { group: "cell-managers", role: "manager", label: "Manager", all: "Managers", says: "decides updates, restarts and restores of their departments' apps" },
  { group: "cell-auditors", role: "auditor", label: "Auditor", all: "Auditors", says: "reads the cell and its record, changes nothing" },
  { group: "cell-viewers", role: "viewer", label: "Viewer", all: "Viewers", says: "reads the state of the apps" },
] as const;
export type Role = (typeof ROLES)[number];

/** The role a person's groups give, as the API reads it: the one that may do most. */
export const roleOf = (u: User): Role | undefined => ROLES.find((r) => u.groups.includes(r.group));

export const initials = (name: string) =>
  name
    .split(/[\s.@_-]+/)
    .filter(Boolean)
    .map((w) => w[0]!.toUpperCase())
    .join("")
    .slice(0, 2) || "?";
export const nameOf = (u: User) => u.name || u.username;
/** The account the installation made: the way in for emergencies, and nobody's own once an admin has one (E-681). */
const isSpare = (u: User, users: User[]) => u.username === "admin" && users.some((x) => x.username !== "admin" && x.active && !x.machine && x.groups.includes("cell-admins"));
export const firstName = (u: User) => nameOf(u).split(/\s+/)[0]!;

/** People: every account but an agent's. */
export const peopleOf = (users: User[]) => users.filter((u) => !u.groups.includes(AGENTS) && !isSpare(u, users));

/** The people of the company, as every page counts them: no script's account, nobody from outside and nobody who was removed. */
export const staffOf = (users: User[]) => peopleOf(users).filter((u) => !u.machine && !u.deleteAt && !u.guest);

/** The people from outside, who open only the apps they were let in to (E-939). */
export const guestsOf = (users: User[]) => users.filter((u) => u.guest && !u.deleteAt);
/** The group that keeps them to these. */
export const GUESTS = "cell-guests";
/** The apps someone from outside can be let in to: the company's own with the cell's sign-in, once they are set up. */
export const letsIn = (apps: App[]) => companyApps(apps).filter((a) => !!a.url && !a.open && !a.copyOf && !a.firstSignIn.pending);
// The year only where the day alone would mislead.
const dayName = (iso: string, now = Date.now()) => new Date(iso).toLocaleDateString("en", { month: "long", day: "numeric", ...(Math.abs(Date.parse(iso) - now) < 300 * 864e5 ? {} : { year: "numeric" }) });
/** Until when someone from outside gets in, in words. */
export const untilWords = (u: Pick<User, "leave">, now = Date.now()) => (u.leave ? `until ${dayName(u.leave.at, now)}` : "no end set");

const dayOf = (iso: string) => new Date(iso).toLocaleDateString("en", { month: "long", day: "numeric" });

/** A person who has not signed in yet: their invitation says why (E-563). */
function newMark(u: User): Mark {
  const i = u.invite;
  if (i?.state === "expired") return { kind: "new", text: `the invitation of ${dayOf(i.sentAt)} ran out unused`, short: "link expired", tone: "warn" };
  if (i?.state === "pending") return { kind: "new", text: `invited ${dayOf(i.sentAt)}${i.expires ? `, the link works until ${dayOf(i.expires)}` : ", the one-time password is still unused"}`, short: "invited", tone: "idle" };
  return { kind: "new", text: "has an account and no invitation yet", short: "not invited yet", tone: "warn" };
}

/** Has an account and was never told: a script or an app made it, or nobody read the one-time password (E-1136). */
export const uninvited = (u: User) => u.active && !u.machine && !u.invite && !u.lastLogin && !u.deleteAt;

/** Invited a moment ago: nobody needs a reminder yet (three days). */
export const justInvited = (u: User, now = Date.now()) => u.invite?.state === "pending" && !u.lastLogin && now - Date.parse(u.invite.sentAt) < 3 * DAY;

/** What stands out about a person, worst first; none when all is well. */
export type Mark = { kind: "leave" | "removed" | "locked" | "new" | "factor" | "away" | "mail"; text: string; short: string; tone: "sleep" | "idle" | "warn" };
const DAY = 864e5;
export function marks(u: User, sec?: { noSecondFactor: string[]; dormant: string[]; dormantAfterDays: number }, now = Date.now(), mailOpen: string[] = []): Mark[] {
  // Shut out while the mail server was away: until it answers, mail is the one door still open.
  if (mailOpen.includes(u.username)) return [...marks(u, sec, now), { kind: "mail", text: "their mail passwords work until the mail server answers again", short: "mail still open", tone: "warn" }];
  // A set date stands before what the person is, and a leave that did not go through before anything else.
  if (u.leave) {
    const { leave, ...rest } = u;
    if (u.guest && !leave.failed) {
      // The end that was agreed is no news before its last week.
      const near = Date.parse(leave.at) - now < 7 * DAY;
      return [...(near ? [{ kind: "leave", text: `gets in ${untilWords(u, now)}`, short: `ends ${dayName(leave.at, now)}`, tone: "idle" } as Mark] : []), ...marks(rest, sec, now)];
    }
    const m: Mark = leave.failed ? { kind: "leave", text: localTimes(leave.failed), short: "leave not complete", tone: "warn" } : { kind: "leave", text: `leaves ${whenAt(leave.at, now)}`, short: `leaves ${whenAt(leave.at, now)}`, tone: "idle" };
    return [m, ...marks(rest, sec, now)];
  }
  if (u.deleteAt) return [{ kind: "removed", text: `removed, deleted on ${new Date(u.deleteAt).toLocaleDateString("en", { month: "long", day: "numeric" })}`, short: "removed", tone: "sleep" }];
  if (!u.active) return [{ kind: "locked", text: "locked, cannot sign in", short: "locked", tone: "sleep" }];
  const out: Mark[] = [];
  // Who was never in has password alone yet: they set it up as they come in.
  if (!u.lastLogin && !u.machine) out.push(newMark(u));
  else if (sec?.noSecondFactor.includes(u.username)) out.push({ kind: "factor", text: "signs in with a password alone", short: "password alone", tone: "warn" });
  if (sec?.dormant.includes(u.username) && u.lastLogin) {
    const days = Math.floor((now - Date.parse(u.lastLogin)) / DAY);
    out.push({ kind: "away", text: `has not signed in for ${days} days`, short: `${days} days away`, tone: "idle" });
  }
  return out;
}

/** The mark a short line shows: an open door before what the person is. */
export const loudest = (m: Mark[]) => m.find((x) => x.kind === "mail") ?? m[0];

/** How a group reaches an app: everyone does, the group itself, or its department. */
export type Reach = "everyone" | "direct" | "parent" | false;
export function reach(a: App, g: Group | undefined): Reach {
  if (a.open || !a.groups.length) return "everyone";
  if (!g) return false;
  if (a.groups.includes(g.name)) return "direct";
  return g.parent && a.groups.includes(g.parent) ? "parent" : false;
}

/** The company's apps: a personal app is its owner's alone. */
export const companyApps = (apps: App[]) => apps.filter((a) => !a.owner);

/** The company apps a person opens: through everyone, their groups or their groups' departments. Until its setup is done an app opens to the admins only. */
export function appsOf(u: User, apps: App[], groups: Group[]): App[] {
  const mine = groups.filter((g) => u.groups.includes(g.name));
  const admin = u.groups.includes("cell-admins");
  // From outside: what they were let in to by name, and what a group of theirs opens.
  if (u.guest) return companyApps(apps).filter((a) => !a.firstSignIn.pending && !a.open && (u.apps?.includes(a.name) || mine.some((g) => ["direct", "parent"].includes(String(reach(a, g))))));
  return companyApps(apps).filter((a) => (a.firstSignIn.pending ? admin : reach(a, undefined) === "everyone" || mine.some((g) => reach(a, g))));
}

/** The apps a person opens more, or no longer, once they are in or out of a group. */
export function swayed(u: User, group: string, apps: App[], groups: Group[]): App[] {
  const has = (gs: string[]) => new Set(appsOf({ ...u, groups: gs }, apps, groups).map((a) => a.name));
  const without = u.groups.filter((g) => g !== group), a = has(without), b = has([...without, group]);
  return companyApps(apps).filter((x) => b.has(x.name) && !a.has(x.name));
}
/** What that means for them, to end a sentence with; "" when it changes no app. */
export function swayWords(apps: App[], on: boolean): string {
  const t = apps.map((a) => a.title || a.name);
  return t.length ? `${on ? " and opens" : " and no longer opens"} ${t.length > 3 ? `${t.length} apps` : t.length > 1 ? `${t.slice(0, -1).join(", ")} and ${t.at(-1)}` : t[0]}` : "";
}

/** The groups that sort people: departments, teams and plain groups, not the roles, nor the people an app opens to one by one (E-1137). */
export const teamsOf = (groups: Group[]) => groups.filter((g) => !isRoleGroup(g.name) && !g.app);

/** Who reads the mail of somebody who leaves, as far as a rule can say it: the one colleague who could, or the one who shares the most
 * groups with them. Undefined when several fit as well, for then it is a person's to say (E-1334). */
export function nextReader(u: User, could: User[], groups: Group[]): User | undefined {
  const sort = new Set(teamsOf(groups).map((g) => g.name)), near = (x: User) => x.groups.filter((g) => sort.has(g) && u.groups.includes(g)).length;
  const [a, b] = [...could].sort((x, y) => near(y) - near(x));
  return a && (!b || near(a) > near(b)) ? a : undefined;
}

/** Departments first, each followed by its teams, then the rest. */
export function ordered(groups: Group[]): Group[] {
  const t = teamsOf(groups);
  const out = t.filter((g) => g.kind === "department").flatMap((d) => [d, ...t.filter((g) => g.kind === "team" && g.parent === d.name)]);
  return [...out, ...t.filter((g) => !out.includes(g))];
}

/** One column of the org chart: a department with its teams, or a plain group. */
export type Column = { group: Group; people: User[]; teams: { group: Group; people: User[] }[] };

/** The org chart: each person once, in the most specific place they belong
 * (a team, else a department, else a plain group); who belongs nowhere apart. */
export function chart(people: User[], groups: Group[]): { columns: Column[]; nowhere: User[] } {
  const t = teamsOf(groups);
  const placed = new Map<string, User[]>();
  const nowhere: User[] = [];
  for (const u of people) {
    const mine = t.filter((g) => u.groups.includes(g.name));
    const at = mine.find((g) => g.kind === "team") ?? mine.find((g) => g.kind === "department") ?? mine[0];
    if (at) placed.set(at.name, [...(placed.get(at.name) ?? []), u]);
    else nowhere.push(u);
  }
  const of = (g: Group) => placed.get(g.name) ?? [];
  const departments = t.filter((g) => g.kind === "department");
  const columns: Column[] = departments.map((d) => ({ group: d, people: of(d), teams: t.filter((g) => g.kind === "team" && g.parent === d.name).map((g) => ({ group: g, people: of(g) })) }));
  // A team whose department is gone, and a plain group someone sits in, stand on their own.
  for (const g of t) if (g.kind !== "department" && !departments.some((d) => d.name === g.parent) && of(g).length) columns.push({ group: g, people: of(g), teams: [] });
  return { columns, nowhere };
}

/** Whether the agents make a person decide this kind of their changes first: none, some (by name) or all. */
export type Kind = "update" | "restart" | "call";
export function asking(agents: Agent[], kind: Kind): { alone: boolean; ask: string[] } {
  const ask = agents.filter((a) => a.askFirst?.includes(kind)).map((a) => a.name);
  return { alone: ask.length === 0, ask };
}

/** An agent's askFirst with this kind on or off. */
export const withKind = (askFirst: string[] | undefined, kind: Kind, on: boolean): Kind[] => {
  const rest = (askFirst ?? []).filter((k): k is Kind => (k === "update" || k === "restart" || k === "call") && k !== kind);
  return on ? [...rest, kind] : rest;
};

/** Someone new from one line: "Jana Mueller", "jana.mueller@example.com" or both. */
export function newPerson(text: string): { name: string; email: string; username: string } {
  const email = text.match(/[^\s<>,;]+@[^\s<>,;]+/)?.[0] ?? "";
  const rest = text.replace(email, "").replace(/[<>,;]/g, " ").replace(/\s+/g, " ").trim();
  const from = email.split("@")[0]!.split(/[._+-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase() + w.slice(1)).join(" ");
  const name = rest || from;
  const username = (name.split(" ")[0] ?? "").toLowerCase().normalize("NFKD").replace(/[^a-z0-9._-]/g, "");
  return { name, email, username };
}

/** A mail service anyone can have an address at: it says nothing about where somebody works. */
export const anyones = (domain: string) => /^(gmail|googlemail|outlook|hotmail|live|msn|yahoo|ymail|icloud|me|mac|aol|gmx|web|t-online|freenet|mail|mailbox|posteo|proton|protonmail|pm|tutanota|tuta|fastmail|zoho|orange|laposte|libero)\.[a-z]{2,3}(\.[a-z]{2})?$/.test(domain);

/** The other company an address is at, "" for one of ours, one at a mail service or one not typed to its end (E-1337). Ours are the domains
 * staff have their addresses at, and with ours: before one is known, nobody can tell. */
export function otherCompany(email: string, users: User[], cells = ""): string {
  const at = (x = "") => (x.split("@")[1] ?? "").toLowerCase(), d = at(email);
  const staff = staffOf(users).map((u) => at(u.email)).filter((x) => x && !anyones(x)), ours = [...staff, ...(cells ? [cells] : [])];
  if (!staff.length || anyones(d) || !/^([a-z0-9-]+\.)+[a-z]{2,}$/.test(d)) return "";
  return ours.some((o) => o.startsWith(d) || d.endsWith(`.${o}`) || o.endsWith(`.${d}`)) ? "" : d;
}

/** A list somebody pastes, one person per mail address: "Ben <ben@firma.de>, mira@firma.de". Empty for a single one. */
export function newPeople(text: string): ReturnType<typeof newPerson>[] {
  const parts = text.split(/[,;\n]+/).filter((x) => x.trim()), one = (x: string) => (x.match(/@/g) ?? []).length === 1;
  const each = parts.every(one) ? parts : [...text.matchAll(/[^@]*?[^\s<>,;@]+@[^\s<>,;@]+>?/g)].map((m) => m[0]);
  const all = each.map(newPerson).filter((p) => p.email);
  return new Set(all.map((p) => p.email.toLowerCase())).size > 1 ? all.filter((p, i) => all.findIndex((x) => x.email.toLowerCase() === p.email.toLowerCase()) === i) : [];
}

/** The sign-in name nobody has yet, nearest to the one wanted. */
export function freeLogin(username: string, name: string, taken: (login: string) => boolean): string {
  if (!taken(username)) return username;
  const last = name.split(/\s+/).at(-1)!.toLowerCase().normalize("NFKD").replace(/[^a-z0-9]/g, "");
  return [`${username}.${last}`, ...Array.from({ length: 9 }, (_, i) => `${username}${i + 2}`)].find((x) => !x.endsWith(".") && x !== `${username}.${username}` && !taken(x)) ?? "";
}

/** Who opens the very same apps as somebody new: "everyone" who works here, or their names; what people ask right after an invite ("the same as Lea?"). */
export function sameAs(username: string, gets: App[], users: User[], apps: App[], groups: Group[]): { all: boolean; names: string[] } {
  const set = (xs: App[]) => xs.map((a) => a.name).sort().join(), mine = set(gets);
  const staff = staffOf(users).filter((u) => u.username !== username), like = staff.filter((u) => set(appsOf(u, apps, groups)) === mine);
  return { all: like.length > 1 && like.length === staff.length, names: like.map(nameOf) };
}
