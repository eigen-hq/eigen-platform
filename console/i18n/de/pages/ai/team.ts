// What an agent says it does, and what its tools are called, in German
// (src/pages/ai/team.ts).
import { rightDoes } from "../../../../src/lib/rights.ts";
import { job as does, type Agent } from "../../../../src/pages/ai/team.ts";
export * from "../../../../src/pages/ai/team.ts";

/** "I" is all the sentence has of its own in English, and a single letter is no text for the words file. */
export const job = (a: Agent): string => does(a).replace(/^I /, "Ich ");

// Tools that would read like another one here, or as if one knew which app,
// agent or group it is about.
const OWN: Record<string, string> = {
  appEvents: "Die Ereignisse einer App ansehen",
  appLogs: "Das Log einer App ansehen",
  appUsage: "Nachsehen, wie viel eine App braucht",
  callAppApi: "Die Schnittstelle einer App nutzen",
  callAppTool: "Die Werkzeuge einer App nutzen",
  callOperation: "Weitere Funktionen der Plattform nutzen",
  findAppApi: "Die Schnittstelle einer App durchsuchen",
  findOperation: "Weitere Funktionen der Plattform suchen",
  getAgentTask: "Nachsehen, was ein anderer Agent herausgefunden hat",
  getCatalogEntry: "Eine App aus dem Katalog ansehen",
  getChange: "Eine Änderung ansehen",
  getContextEntry: "Einen Eintrag aus dem Wissen lesen",
  getDeploy: "Eine Installation ansehen",
  getGroupRemoval: "Nachsehen, was mit einer Gruppe wegfällt",
  getMail: "Nachsehen, wie Mails verschickt werden",
  getRemoteTask: "Nachsehen, was ein Agent von außen herausgefunden hat",
  listAppTools: "Die Werkzeuge einer App ansehen",
  listMCPServers: "Nachsehen, welche Systeme Werkzeuge leihen",
  listMyApps: "Nachsehen, welche Apps jemandem offenstehen",
  listPods: "Die Teile einer App ansehen",
  searchContext: "Im Wissen suchen",
  searchEverything: "In allen Apps und im Wissen suchen",
};
/** A tool by what it does, for any app: "Eine Datei einer App lesen". */
export const toolWords = (id: string): string =>
  OWN[id] ??
  rightDoes({ tool: id, app: "" }, (a) => a)
    .replace(/(von )?der App\b/, "einer App")
    .replace(/\b([Dd])ie App\b/, (_, d: string) => (d === "D" ? "Eine App" : "eine App"));
