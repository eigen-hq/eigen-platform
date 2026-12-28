// What an agent may do and what it takes, in people's words.
import type { components } from "./api/schema";
import { send } from "./api/write";
import { upper } from "./words";

export type Agent = components["schemas"]["Agent"];
export type Kind = components["schemas"]["Task"]["kind"];
type First = "update" | "restart" | "call";
/** alone: it does it; asks: it waits for a yes; no: the platform refuses it. */
export type Mode = "alone" | "asks" | "no";

export const KINDS: Partial<Record<string, string>> = { diagnose: "Find what is wrong", ask: "Answer questions", package: "Get apps ready to run", request: "Look into requests", alert: "Sort out alerts", round: "Look after everything" };
/** An agent's name as people read it: supplier-desk is Supplier desk. */
export const named = (name: string) => upper(name.replaceAll("-", " "));
export const everyOr = (names: string[]) => (names.includes("*") ? "Every agent" : names.map(named).join(", ") || "None");
/** An operation read from its name: listApps is List apps. */
export const toolName = (id: string) => upper(id.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2").toLowerCase());
/** The model without the provider it comes from. */
export const modelName = (id = "") => id.slice(id.indexOf("/") + 1);

/** A thing it may do: the operations behind it, and whether it always waits for a person who did not ask for it. */
export type Power = { title: string; note: string; tools: string[]; first?: First; always?: true };
export const POWERS: Power[] = [
  { title: "Look into an app", note: "Its state, its log and what it uses. Never a password or a key.", tools: ["appLogs", "appEvents", "appUsage", "listPods"] },
  { title: "Restart an app", note: "The platform looks whether it comes back.", tools: ["restartApp"], first: "restart" },
  { title: "Change or update an app", note: "Backed up first, and it goes back if it fails.", tools: ["updateApp"], first: "update" },
  { title: "Install an app", note: "From the catalog. Other software waits for you.", tools: ["installApp"] },
  { title: "Work inside an app", note: "Only what you let run by itself, backed up first.", tools: ["callAppApi", "callAppTool"], first: "call" },
  { title: "Restore a backup", note: "When you ask for it. Its own idea waits for you.", tools: ["restoreApp"], always: true },
  { title: "Remove an app", note: "When you ask for it, and the data stays. Its own idea waits for you.", tools: ["removeApp"], always: true },
  { title: "Change settings", note: "At once when you ask for one without a password or a key. The rest waits for you.", tools: ["setModels", "setMail", "setBackupTarget", "setMailDomain", "setDNSZone", "setDNSRecords", "setProtection"], always: true },
  { title: "Act outside", note: "In systems you lent it, what you ask for.", tools: ["callMCPTool"], always: true },
];
const has = (a: Agent, p: Power) => p.tools.filter((t) => (a.allTools ?? a.tools).includes(t));
/** Where it stands for this agent; nothing when it is not its job at all. */
export function mode(a: Agent, p: Power): Mode | undefined {
  const t = has(a, p);
  if (!t.length) return undefined;
  if (t.every((x) => a.withoutTools?.includes(x))) return "no";
  return p.always || (p.first && a.askFirst?.includes(p.first)) ? "asks" : "alone";
}
export const modes = (p: Power): Mode[] => (p.always ? ["asks", "no"] : p.first ? ["alone", "asks", "no"] : ["alone", "no"]);

type Change = { model?: string; paused?: boolean; instructions?: string; maxTasks?: number; askFirst?: First[]; withoutKinds?: Kind[]; withoutTools?: string[] };
export const modeChange = (p: Power, to: Mode) => (now: Agent): Change => {
  const t = has(now, p);
  const without = (now.withoutTools ?? []).filter((x) => !t.includes(x));
  const first = ((now.askFirst ?? []) as First[]).filter((k) => k !== p.first);
  return { withoutTools: to === "no" ? [...without, ...t] : without, ...(p.first && to !== "no" && { askFirst: to === "asks" ? [...first, p.first] : first }) };
};
/** Changes an agent over how it stands now, so what somebody else set since stays. */
export async function change(name: string, what: (now: Agent) => Change) {
  const now = (await send("get", "/v0/agents")).find((x) => x.name === name)!;
  return send("patch", "/v0/agents/{name}", { at: { name }, body: { ...what(now), version: now.version } });
}
/** What was taken away of a list, after somebody ticked what it keeps: what they did not see stays taken away. */
export const without = <T extends string>(now: T[] | undefined, seen: T[], keep: string[]): T[] => [...new Set([...(now ?? []).filter((x) => !seen.includes(x)), ...seen.filter((x) => !keep.includes(x))])];

const READS: Record<string, string> = { getApp: "state and settings", appLogs: "logs", appEvents: "events", appUsage: "use", listPods: "parts", listBackups: "backups", listAppTools: "tools" };
const DOES: Record<string, (app: string) => string> = {
  restartApp: (app) => `Restart ${app}`,
  updateApp: (app) => `Change ${app}`,
  copyApp: (app) => `Copy ${app}`,
  createBackup: (app) => `Back up ${app}`,
  restoreApp: (app) => `Propose going back for ${app}`,
  removeApp: (app) => `Propose removing ${app}`,
  callAppTool: (app) => `Use the tools of ${app}`,
};
/** What a right it was given lets it do: Restart Wiki. */
export const rightDoes = (r: { tool: string }, app?: string) => (app && READS[r.tool] ? `Read the ${READS[r.tool]} of ${app}` : app && DOES[r.tool] ? DOES[r.tool]!(app) : `${toolName(r.tool)}${app ? ` for ${app}` : ""}`);
