// Who opens an app, as a person sees and sets it (E-1137): groups of the
// company, and single people. The platform keeps those in a group of the
// app's own, which nobody meets as a group. Pure, so it is tested.
import { andList } from "./deploy.ts";
import { firstName, isRoleGroup, ordered, staffOf, type App, type Group, type User } from "./team.ts";

/** Who an app opens to: everyone who works here, or these groups and people. */
export type Opens = { everyone: boolean; groups: string[]; people: string[] };
/** What says so to the API (setAccess): what is left out stays. */
export type AccessCall = { groups?: string[]; people?: { add: string[]; remove: string[] } };
type Doors = Pick<App, "name" | "groups">;

/** The group of the app's own among those that open it. */
export const ownOf = (a: Doors, groups: Group[]) => groups.find((g) => g.app === a.name && a.groups.includes(g.name));

export function opensTo(a: Doors, groups: Group[]): Opens {
  const own = ownOf(a, groups);
  return { everyone: !a.groups.length, groups: [...new Set(a.groups)].filter((g) => g !== own?.name), people: own?.members ?? [] };
}

/** The groups to pick from: the company's, and one of the platform's only where it is picked already. */
export const toPick = (groups: Group[], picked: string[]) => [...ordered(groups), ...groups.filter((g) => isRoleGroup(g.name) && picked.includes(g.name))];

/** Who goes in with this picked. */
export function whoOpens(to: Opens, groups: Group[], users: User[]): User[] {
  const staff = staffOf(users).filter((u) => u.active);
  if (to.everyone) return staff;
  const names = new Set([...to.people, ...groups.filter((g) => to.groups.includes(g.name) || (!!g.parent && to.groups.includes(g.parent))).flatMap((g) => g.members)]);
  return staff.filter((u) => names.has(u.username));
}

/** The call that turns what is into what was picked; null when that is the same, or lets nobody in. */
export function accessCall(a: Doors, groups: Group[], to: Opens): AccessCall | null {
  const now = opensTo(a, groups);
  if (to.everyone) return now.everyone ? null : { groups: [] };
  if (!to.groups.length && !to.people.length) return null;
  const own = ownOf(a, groups);
  const add = to.people.filter((u) => !now.people.includes(u));
  const remove = now.people.filter((u) => !to.people.includes(u));
  const people = add.length || remove.length ? { people: { add, remove } } : {};
  const same = !now.everyone && [...to.groups].sort().join() === [...now.groups].sort().join();
  // Who opens it alone stays with the groups only when their own is among them.
  const list = same ? {} : { groups: [...to.groups, ...(own && !add.length && !remove.length ? [own.name] : [])] };
  return Object.keys({ ...people, ...list }).length ? { ...list, ...people } : null;
}

/** What takes a call back, from the groups that opened the app before it. */
export const takeBack = (c: AccessCall, before: string[]): AccessCall => ({
  ...(c.groups || !c.people ? { groups: before } : {}),
  ...(c.people ? { people: { add: c.people.remove, remove: c.people.add } } : {}),
});

/** What became of it when only single people came or went: they are in, or out, at once. */
export function cameWords(title: string, change: { add: string[]; remove: string[] }, users: User[]): string {
  const called = (names: string[]) => andList(names.map((n) => { const u = users.find((x) => x.username === n); return u ? firstName(u) : n; }));
  const { add, remove } = change;
  if (!remove.length) return `${called(add)} ${add.length > 1 ? "open" : "opens"} ${title} now.`;
  if (!add.length) return `${called(remove)} no longer ${remove.length > 1 ? "open" : "opens"} ${title}.`;
  return `${called(add)} ${add.length > 1 ? "open" : "opens"} ${title} now, and ${called(remove)} no longer ${remove.length > 1 ? "open" : "opens"} it.`;
}
