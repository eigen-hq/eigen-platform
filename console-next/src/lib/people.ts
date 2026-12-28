// What is known of people and groups, for the pages that set them.
import type { components } from "./api/schema";
import type { App, User } from "./say";

type S = components["schemas"];
export type Group = S["Group"];

/** Who is from outside is kept in this group. */
export const GUESTS = "cell-guests";
/** What someone may do here, most first; each is given by a group of the platform's. */
export const ROLES = [
  { group: "cell-admins", label: "Admin", hint: "Runs everything here." },
  { group: "cell-managers", label: "Manager", hint: "Decides updates, restarts and restores of their departments' apps." },
  { group: "cell-auditors", label: "Auditor", hint: "Sees everything and its record, changes nothing." },
  { group: "cell-viewers", label: "Viewer", hint: "Sees how the apps are." },
] as const;
export const roleOf = (u: User) => ROLES.find((r) => u.groups.includes(r.group));
export const firstName = (u: { name: string; machine?: boolean }) => (u.machine ? u.name : u.name.split(/\s+/)[0]!);

/** Groups people know: none the platform keeps, for itself or for one app. */
export const known = (groups: Group[] = []) => groups.filter((g) => !g.app && !g.platform);
/** To pick from: departments with their teams after them, then the rest. */
export function groupTicks(groups: Group[] = []) {
  const all = known(groups).sort((a, b) => a.title.localeCompare(b.title));
  const teams = (of: string) => all.filter((g) => g.kind === "team" && g.parent === of);
  const sorted = all.filter((g) => g.kind === "department").flatMap((d) => [d, ...teams(d.name)]);
  return [sorted, all.filter((g) => !sorted.includes(g))].map((part) => part.map((g) => ({ value: g.name, label: g.title, hint: sorted.includes(g) && g.parent ? `Team in ${all.find((d) => d.name === g.parent)?.title}` : undefined })));
}
/** The apps someone from outside can be let in to: the company's own that ask who one is, once they are set up. */
export const letsIn = (apps: App[] = []) => apps.filter((a) => !a.owner && !!a.url && !a.open && !a.copyOf && !a.firstSignIn.pending);

/** Whose mail address it is, from what one pastes: "Jana Mueller <jana@example.com>". */
export function pasted(text: string): { name: string; email: string } {
  const email = /[^\s<>,;"]+@[^\s<>,;"]+/.exec(text)?.[0] ?? "";
  const rest = text.replace(email, "").replace(/[<>,;"]/g, " ").replace(/\s+/g, " ").trim();
  const from = email.split("@")[0]!.split(/[._+-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase() + w.slice(1)).join(" ");
  return { name: rest || from, email };
}

/** Who is best to read the mail of someone who leaves: the colleague who shares the most groups with them; nobody when several do alike. */
export function nextReader(u: User, could: User[], groups: Group[]): User | undefined {
  const sort = new Set(known(groups).map((g) => g.name)), near = (x: User) => x.groups.filter((g) => sort.has(g) && u.groups.includes(g)).length;
  const [a, b] = [...could].sort((x, y) => near(y) - near(x));
  return a && (!b || near(a) > near(b)) ? a : undefined;
}

/** The lasting name of a group behind the one people type: "Büro Süd" is buero-sued. */
export function nameFor(title: string, taken: string[]): string {
  const s = title
    .trim()
    .toLowerCase()
    .replace(/[äöüßæøå]/g, (c) => ({ ä: "ae", ö: "oe", ü: "ue", ß: "ss", æ: "ae", ø: "oe", å: "aa" })[c]!)
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9._]+/g, "-")
    .replace(/^[._-]+|[._-]+$/g, "")
    .slice(0, 50);
  const base = s.length < 2 || s.startsWith("cell-") ? `group-${s}`.replace(/-$/, "") : s;
  let out = base;
  for (let n = 2; taken.includes(out); n++) out = `${base}-${n}`;
  return out;
}

/** What kind a group is, in one value: a team is one of a department. */
export const kindOf = (g: Group) => (g.kind === "team" ? `team/${g.parent ?? ""}` : g.kind);
/** What it can be: one that has teams stays a department until they are gone. */
export function kinds(groups: Group[] = [], g?: Group): { value: string; label: string; hint?: string }[] {
  const department = { value: "department", label: "Department", hint: "Sales, accounting, the workshop." };
  if (g && groups.some((x) => x.parent === g.name)) return [department];
  const teams = known(groups).filter((d) => d.kind === "department" && d.name !== g?.name).sort((a, b) => a.title.localeCompare(b.title));
  return [department, ...teams.map((d) => ({ value: `team/${d.name}`, label: `Team in ${d.title}` })), { value: "group", label: "Group", hint: "People from anywhere, such as a project or a board." }];
}
export const setKind = (to: string): { kind: Group["kind"]; parent?: string } => (to.startsWith("team/") ? { kind: "team", parent: to.slice(5) } : { kind: to as Group["kind"] });
