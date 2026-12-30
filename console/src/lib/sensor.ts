// The sensor that watches the apps while they run (E-515 to E-518): what it
// saw, what the platform and Ops did about it, and what waits for an admin.
import type { IconName } from "@cell/ui/icons";
import type { components } from "./api/schema";

export type Sensor = components["schemas"]["Sensor"];
export type Alert = components["schemas"]["Alert"];
export type Rule = components["schemas"]["SensorRule"];

/** The rules in the console's icons. */
export const RULE: Record<Rule, IconName> = { miner: "server", "reverse-shell": "out", secrets: "key", shell: "tools", "new-program": "apps", "fan-out": "globe" };

/** An alert an admin decides: the app is cut off for it, Ops could not judge it, or the app is gone and its data is not. */
export const needsYou = (a: Alert) => a.state === "cut" || a.state === "unsure" || a.state === "left";
/** An alert still open: one that needs an admin, or one Ops looks at now. */
export const current = (a: Alert) => needsYou(a) || a.state === "sorting";

/** What an app may do for good, after "may". */
export const MAY: Record<Rule, string> = {
  miner: "mine a cryptocurrency",
  "reverse-shell": "hand a command line to a connection",
  secrets: "read the system's password file",
  shell: "start a command line",
  "new-program": "run programs it did not bring",
  "fan-out": "reach very many servers at once",
};

export const STATE: Record<Alert["state"], { label: string; tone: "neutral" | "agent" | "warn" | "ok" }> = {
  sorting: { label: "Ops is looking", tone: "agent" },
  cut: { label: "Disconnected", tone: "warn" },
  unsure: { label: "Ops is unsure", tone: "warn" },
  harmless: { label: "Sorted out", tone: "neutral" },
  back: { label: "Put back", tone: "neutral" },
  allowed: { label: "Allowed for good", tone: "neutral" },
  left: { label: "Its data is still here", tone: "warn" },
  removed: { label: "App removed", tone: "neutral" },
};

/** The state's dot: red needs a person, amber is the agent at work. */
export const dotOf = (a: Alert) => ({ neutral: "off", agent: "warn", warn: "bad", ok: "" })[STATE[a.state].tone];

/** The alert in one line: what the app did. */
export const headline = (a: Alert) => `${a.title} ${a.text.short}`;

const FEAR: Record<Rule, (t: string) => string> = {
  miner: (t) => `Someone may be mining cryptocurrency with ${t}.`,
  "reverse-shell": (t) => `Someone may be controlling ${t} from outside.`,
  secrets: (t) => `Someone may be after the passwords in ${t}.`,
  shell: (t) => `${t} started a command line. An intruder would do that too.`,
  "new-program": (t) => `${t} ran a program that does not belong to it.`,
  "fan-out": (t) => `${t} contacted a great many servers at once.`,
};
/** The alert as somebody in a hurry reads it: what it may mean, and how it stands. */
export function atAGlance(a: Alert): string {
  if (a.state === "harmless" || a.state === "back") return `${a.title} drew attention. It was harmless.`;
  if (a.state === "allowed") return `${a.title} may do this for good.`;
  const stands = {
    cut: "I disconnected it.",
    sorting: "I am checking it now.",
    unsure: "I could not tell for sure, so it still runs.",
    left: "The app is gone, its data is still here.",
    removed: "The app is gone.",
  }[a.state];
  return `${FEAR[a.rule](a.title)} ${stands}`;
}

/** What Ops, or the admin, said about it, in one line. */
export function verdictLine(a: Alert): string {
  if (a.state === "allowed") return `${a.title} may ${MAY[a.rule]} for good`;
  if (a.state === "left") return "The app was removed, its data is still in the cell";
  if (a.state === "removed") return "The app was removed";
  return found(a);
}

/** What the look at it gave, whatever became of the app since. */
export function found(a: Alert): string {
  if (!a.verdict) return a.state === "cut" ? "Ops looks at it now" : "Ops looks at it now; nothing is disconnected yet";
  const who = a.decidedBy ? a.decidedBy : "Ops";
  return { harmless: `${who} found it harmless`, malicious: `${who} found it malicious`, unsure: "Ops could not judge it" }[a.verdict];
}

/** The rules an app may break for good, with one more or one less. */
export const withRule = (rules: Rule[] | undefined, rule: Rule, on: boolean) => [...new Set([...(rules ?? []).filter((r) => r !== rule), ...(on ? [rule] : [])])];

/** The sensor's alerts for each app that is cut off for one, newest first. */
export const cutFor = (alerts: Alert[] | undefined) => {
  const m = new Map<string, Alert>();
  for (const a of alerts ?? []) if (a.state === "cut" && !m.has(a.app)) m.set(a.app, a);
  return m;
};
