// What people call a group (E-911). Access, budgets and rules know it by its
// name, such as buero, which never changes; a person reads "Büro". Pure, so
// the words of a page stay testable: names.svelte.ts tells it the titles.
import { GUESTS, ROLES } from "./team.ts";

let look = (name: string) => name;
export const tellGroups = (f: typeof look) => (look = f);

/** A group's title; a role's group by its role, one nobody told us of by its name. */
export function groupName(name: string): string {
  const role = ROLES.find((r) => r.group === name);
  return role ? role.all : name === GUESTS ? "Everyone from outside" : look(name);
}
/** Each by its name; an app's own group (<app>-users, E-1137) is the people it opens to one by one. */
export const groupNames = (names: readonly string[]) => [...new Set(names)].flatMap((n) => (/-users(-\d+)?$/.test(n) ? groupName(n).split(", ") : groupName(n)));

/** The name for a title as people type it: "Büro Süd" is buero-sued. */
export const slugOf = (title: string) =>
  title
    .trim()
    .toLowerCase()
    .replace(/[äöüßæøå]/g, (c) => ({ ä: "ae", ö: "oe", ü: "ue", ß: "ss", æ: "ae", ø: "oe", å: "aa" })[c]!)
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/&/g, " ")
    .replace(/[^a-z0-9._]+/g, "-")
    .replace(/^[._-]+|[._-]+$/g, "")
    .slice(0, 50);

/** A free name for a new group: whatever people type, it works. */
export function nameFor(title: string, taken: string[]): string {
  const s = slugOf(title);
  const base = s.length < 2 || s.startsWith("cell-") ? `group-${s}`.replace(/-$/, "") : s;
  let out = base;
  for (let n = 2; taken.includes(out); n++) out = `${base}-${n}`;
  return out;
}
