// What the API answers, in the words of the person who reads it.
import type { components } from "./api/schema";
import type { Standing } from "../parts/Stand.svelte";
import { beside, upper } from "./words";

type S = components["schemas"];
export type App = S["App"];
export type User = S["User"];
export type Task = S["Task"];
export type Change = S["ChangeRequest"];
export type Deploy = S["Deploy"];

/** Not here yet, or did not get here; an update of an app that is here is no arrival. */
export const arriving = (d: Deploy) => d.stage !== "Ready" && d.stage !== "Cancelled" && !d.start?.appUID;
/** How many there are behind each tab of My apps. */
export const appCounts = (apps: App[] = [], deploys: Deploy[] = [], storage?: S["Storage"]): Record<string, number> => ({
  "/apps": apps.filter((a) => !a.owner).length,
  "/apps/personal": apps.filter((a) => a.owner).length,
  "/apps/on-the-way": deploys.filter(arriving).length,
  "/apps/removed": storage?.leftovers?.length ?? 0,
});

/** The name people know an app by; one that is not here is called as it was asked for. */
export function appTitle(apps: { name: string; title?: string }[] | undefined, name: string): string {
  const title = apps?.find((a) => a.name === name)?.title;
  if (!title) return name;
  // Two of one kind: their own names tell them apart.
  return apps!.some((a) => a.title === title && a.name !== name) ? `${title} (${name})` : title;
}

/** Who an app opens to: everyone who works here, or groups and single people. For these the platform keeps a group of the app's own, which nobody meets as a group. */
export type Opens = { groups: string[]; people: string[] };
export function opensTo(a: App, groups: S["Group"][] = []): Opens {
  const own = groups.find((g) => g.app === a.name && a.groups.includes(g.name));
  return { groups: a.groups.filter((g) => g !== own?.name), people: own?.members ?? [] };
}
/** The call that makes it so; the platform takes the whole list of groups, and who comes and goes one by one. */
export function opening(a: App, groups: S["Group"][], to: Opens): S["AccessChange"] {
  const was = opensTo(a, groups);
  const add = to.people.filter((p) => !was.people.includes(p)), remove = was.people.filter((p) => !to.people.includes(p));
  const same = (x: string[], y: string[]) => [...x].sort().join() === [...y].sort().join();
  const own = groups.find((g) => g.app === a.name && a.groups.includes(g.name));
  // Its own group stays among them as long as it holds someone.
  const all = [...to.groups, ...(own && !add.length && !remove.length ? [own.name] : [])];
  return { ...((!same(to.groups, was.groups) || !a.groups.length) && { groups: all }), ...((add.length || remove.length) && { people: { add, remove } }) };
}

/** Where an app stands open among the apps, if it is here. */
export function appAt(apps: App[] | undefined, name: string | undefined): string | undefined {
  const app = apps?.find((a) => a.name === name);
  return app && `${app.owner ? "/apps/personal" : "/apps"}?open=${encodeURIComponent(app.name)}`;
}

/** The name of a person, by their account. */
export const personName = (users: User[] | undefined, username: string) => users?.find((u) => u.username === username)?.name ?? username;

const asker = { Human: "", Agent: "Agent", Operator: "The platform" };
export function byWhom(users: User[] | undefined, by: { kind: string; name: string }): string {
  if (by.kind === "Human" || by.kind === "person") return personName(users, by.name);
  if (by.kind === "Agent" || by.kind === "agent") return `${asker.Agent} ${by.name.replace(/^cell-agent-/, "")}`;
  return asker.Operator;
}

export function appStands(a: App): Standing {
  if (a.cutOff) return { say: "Disconnected", tone: "bad" };
  if (a.trouble) return { say: "Down", tone: "bad" };
  switch (a.phase) {
    case "Ready":
      return { say: "Runs", well: true };
    case "NeedsAttention":
      return { say: "Needs a look", tone: "look" };
    case "RollingBack":
      return { say: "Going back" };
    case "":
      return { say: "Starting" };
    case "Installing":
      return { say: "Being installed" };
    case "Updating":
      return { say: "Being updated" };
    case "Restoring":
      return { say: "Being restored" };
    case "Removing":
      return { say: "Being removed" };
    case "Paused":
      return { say: "Paused" };
    default:
      return { say: a.phase };
  }
}

/** What a backup of an app holds. */
export const holdsWord: Record<NonNullable<S["Backup"]["holds"]>[number], string> = { files: "files", database: "database", bucket: "stored files", keys: "passwords and keys" };
/** What there is to say of a backup beside its time: why it was made, where not by the night, and that it stays. */
export const ofBackup = (b: S["Backup"]) => beside(b.reason && b.reason !== "scheduled" && upper(b.reason), b.keep && "Kept for good");

/** The names an app's logo may be filed under. */
export const logoNames = (a: App) => [a.name, (a.spec as { source?: { helm?: { chart?: string } } }).source?.helm?.chart];

export const reaches: Record<App["reach"], string> = {
  "": "Nobody opens it in a browser",
  anyone: "Anyone who reaches the cell",
  signedIn: "Only people who are signed in",
  network: "Only from the company network",
};

/** From where an app opens, to pick from, each with what it means. */
export const reachPicks: { value: Exclude<App["reach"], "">; label: string; hint: string }[] = [
  { value: "signedIn", label: reaches.signedIn, hint: "The cell's sign-in stands in front of it." },
  { value: "network", label: reaches.network, hint: "In the office, and on devices in the company's network." },
  { value: "anyone", label: reaches.anyone, hint: "On the internet too. Its own sign-in still asks, if it has one." },
];

/** Text of an agent without its marks for bold and code. */
export const plain = (s: string) => s.replace(/\*\*|`/g, "");

export function taskTitle(t: Task, title: string, users: User[] | undefined): string {
  if (t.withheld && !t.letter) return `A private conversation with ${personName(users, t.requester.name)}`;
  switch (t.kind) {
    case "diagnose":
      return t.reportedBy ? `${t.reportedBy} needs help${t.app ? ` with ${title}` : ""}` : `Find out what is wrong with ${t.app ? title : "the cell"}`;
    case "package":
      return `Get ${title} ready to run here`;
    case "request":
      return "Find out what someone's request would be";
    case "alert":
      return `Sort out what ${title} did while it ran`;
    case "round":
      return "Look after everything";
    case "ask":
      // An error handed to an agent carries its technical text along: only what failed is for a person.
      return plain(/<<<\n([^\n]*)/.exec(t.input)?.[1] ?? t.input.split("\n")[0]!) || "A question about the cell";
  }
}

export function taskStands(t: Task): Standing {
  switch (t.phase) {
    case "Pending":
      return { say: "Waits for an agent" };
    case "Running":
      return { say: "Working on it" };
    case "WaitingForInput":
      return { say: "Waits for a reply", tone: "look" };
    case "Succeeded":
      return { say: "Done" };
    case "Failed":
      return t.stopped ? { say: "Stopped" } : { say: "Could not finish", tone: "bad" };
  }
}

export function changeTitle(c: Change, title: string): string {
  const p = (c.patch ?? {}) as { version?: unknown; paused?: unknown; access?: unknown; needs?: unknown; source?: unknown; rules?: unknown };
  const only = Object.keys(p).filter((k) => k !== "digests" && k !== "architectures");
  const name = c.called ?? title;
  switch (c.action) {
    case "install":
      return `Install ${name}`;
    case "remove":
      return c.deleteData ? `Remove ${name} and delete its data` : `Remove ${name}, keep its data`;
    case "restore":
      return `Restore ${name} from a backup`;
    case "restart":
      return `Restart ${name}`;
    case "password":
      return `Create a new admin password for ${name}`;
    case "isolate":
      return `Disconnect ${name} from the network`;
    case "reconnect":
      return `Put ${name} back on the network`;
    case "command":
      return c.command?.says ? `${name}: ${c.command.says}` : `Do something in ${name}`;
    case "call":
      return `Change something in ${name} by a rule`;
    case "direct":
      return c.direct?.kind === "query" || c.direct?.kind === "sql" ? `Work in the database of ${name}` : `Work in the files of ${name}`;
    case "update":
      if (c.catalog === "rights") return `Let ${name} do more since its update`;
      if (typeof p.version === "string") return `Update ${name} to ${p.version}`;
      if (only.length === 1 && "paused" in p) return p.paused ? `Pause ${name}` : `Start ${name}`;
      if (only.length === 1 && only[0] === "access") return `Change who can open ${name}`;
      return `Change the settings of ${name}`;
  }
}

export function changeStands(c: Change): Standing {
  switch (c.phase) {
    case "WaitingForApproval":
      return { say: "Waits for a yes", tone: "look" };
    case "Failed":
      return { say: "Did not work", tone: "bad" };
    case "RolledBack":
      return { say: "Taken back" };
    case "Rejected":
      return { say: "Declined" };
    case "Succeeded":
      return { say: "Done" };
    default:
      return { say: "Under way" };
  }
}
