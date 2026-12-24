// What a phase of the platform means to a person: a word and a light.
import type { components } from "./api/schema";
import { groupNames } from "./groupname.ts";

export type Tone = "ok" | "wait" | "bad" | "none";
type App = components["schemas"]["App"];

const app: Record<App["phase"], [string, Tone]> = {
  "": ["Starting", "wait"],
  Installing: ["Installing", "wait"],
  Ready: ["Running", "ok"],
  Updating: ["Updating", "wait"],
  RollingBack: ["Rolling back", "wait"],
  Restoring: ["Restoring", "wait"],
  NeedsAttention: ["Needs attention", "bad"],
  Removing: ["Removing", "wait"],
  // An admin paused it on purpose (E-569): nothing is wrong.
  Paused: ["Paused", "none"],
};

/** Who may open the app, as chips: its owner, its groups, or everyone. */
export const audience = (a: App) =>
  a.owner ? [`${a.owner} only`] : a.open ? ["anyone, no sign-in"] : a.groups.length ? groupNames(a.groups) : ["everyone with an account"];

/** From where an app opens (E-528), as an admin chooses it. */
export const reaches = [
  { reach: "anyone", label: "Anyone", hint: "Everyone who reaches the cell's address, on the internet too. Its own sign-in, if it has one, still asks." },
  { reach: "signedIn", label: "Only people signed in to the cell", hint: "The cell's sign-in stands in front, and the groups under Who can open it decide." },
  { reach: "network", label: "Only from your company's network", hint: "Devices in your office network and devices in the cell's network; anyone else is turned away. Its sign-in stays." },
] as const;

export type Reach = (typeof reaches)[number]["reach"];

/** The words for an app's reach. */
export const reachLabel = (r: string) => reaches.find((x) => x.reach === r)?.label ?? "";

/** An app's reach as a sentence on its page. */
export const reachLine = (r: string) =>
  r === "network" ? "It opens only from your company's network" : r === "signedIn" ? "It opens only for people signed in to the cell" : "It opens for anyone who reaches the cell";

/** A light as a Tag or Tile tone: bad needs a look, everything not ok is neutral. */
export const tagTone = (t: Tone) => (t === "ok" ? "ok" : t === "bad" ? "warn" : "neutral");

export const appStatus = (phase: App["phase"]) => {
  const [label, tone] = app[phase];
  return { label, tone };
};
