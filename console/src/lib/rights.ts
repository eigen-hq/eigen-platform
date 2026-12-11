// The rights an agent asks for when the platform refuses it (E-462), in
// the words of the person who answers.
import type { components } from "./api/schema";
import { humanize } from "./thread.ts";

export type Right = components["schemas"]["TaskRight"];

// What a tool lets an agent do. What a person still approves after says
// "propose".
const READS: Record<string, string> = { getApp: "the state and settings", appLogs: "the logs", appEvents: "the events", appUsage: "the memory and CPU use", listPods: "the containers", listBackups: "the backups", listAppTools: "the tools" };
const TO_APP: Record<string, (app: string) => string> = {
  restartApp: (a) => `Restart ${a}`,
  updateApp: (a) => `Change ${a}: its settings, resources and version`,
  copyApp: (a) => `Copy ${a} to try a change on`,
  createBackup: (a) => `Back up ${a}`,
  restoreApp: (a) => `Propose bringing back a backup of ${a}`,
  removeApp: (a) => `Propose removing ${a}`,
  callAppTool: (a) => `Use the tools of ${a}`,
};
const TO_CELL: Record<string, string> = {
  installApp: "Install apps",
  createDeploy: "Propose deploying an app",
  setBackupTarget: "Propose a backup target",
  setMail: "Propose the mail server",
  setMailDomain: "Propose the mail domain",
  setModels: "Propose a model provider",
  setCellModel: "Propose a model the cell runs",
  grantSupport: "Propose letting support in",
  callMCPTool: "Use tools outside the cell",
  sendRemoteMessage: "Message agents outside the cell",
  webSearch: "Search the web",
  readWebPage: "Read web pages",
  createNote: "Keep notes",
};

/** Whether the right only reads. */
export const onlyReads = (r: { tool: string }) => r.tool in READS;

/** What the right lets the agent do, as the platform holds it: "Restart
 * Wiki". One about another app than its task's opens that app for reading. */
export function rightDoes(r: { tool: string; app: string; taskApp?: string }, title: (app: string) => string): string {
  const app = r.app && title(r.app);
  const past = !!app && r.taskApp !== undefined && r.taskApp !== r.app;
  if (app && READS[r.tool]) return past ? `Read ${app}: its state, logs and backups` : `Read ${READS[r.tool]} of ${app}`;
  const does = (app && TO_APP[r.tool]?.(app)) || (TO_CELL[r.tool] ?? `${humanize(r.tool)}${app ? ` for ${app}` : ""}`);
  return past ? `${does}, and read it` : does;
}

type Waits = { todos: { state: string }[]; rights: { state: string }[] };
/** Whether a task waits for something only a person can do or give. */
export const needsYou = (t: Waits) => t.todos.some((d) => d.state === "open") || t.rights.some((r) => r.state === "open");
