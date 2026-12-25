// The operations of the audit log in German (src/lib/audit.ts). English tells
// one from its name: restartApp is "Restart app". German takes what told.ts
// says was done, without what it was done to: "App neu gestartet".
import type { components } from "../../../src/lib/api/schema";
import { marksOf as marks, said as named, who } from "../../../src/lib/audit.ts";
import { doneAlone, TOLD } from "./told.ts";
export * from "../../../src/lib/audit.ts";

type Action = components["schemas"]["Action"];

// What stands for the name a phrase begins with; without one the verb is enough.
const WHAT: [RegExp, string][] = [
  [/App$|Adaptation$|Deploy|^createBackup$/, "App"],
  [/User$|^endSessions$/, "Person"],
  [/Machine$|^declareGone$/, "Server"],
];
// Work inside an app says nothing without it.
const IN_APP = /^(call|callAppTool|callAppApi)$/;
// "Zugriff geändert" needs no article. One before an adjective stays, and so does the one that says whom something was given.
const ARTICLE = /^(?!den \p{Lu}\S* (?:das|ein|eine|einen) )(?:die|das|den|ein|eine|einen) (?=\p{Lu})/u;

/** What was done, for a line that names who did it but not to what. */
export function said(action: string): string {
  if (IN_APP.test(action)) return "In der App gearbeitet";
  const phrase = TOLD[action];
  if (!phrase) return named(action);
  const what = WHAT.find(([r]) => r.test(action))?.[1];
  const bare = phrase
    .replace(/\[[^\]]*\]/g, "")
    .replace(/^\{on[^}]*\} /, (on) => (what ? `${what} ` : on))
    .replace(/(?:von )?\{\w+\|([^}]*)\}/g, "$1")
    .replace(/(^| )(?:(?:an|auf|aus|für|in|mit|von|zu) )?\{\w+\}/g, "")
    .trim();
  return doneAlone(bare.replace(ARTICLE, "")).replace(/^./, (x) => x.toUpperCase());
}

/** The markers of actions on a chart: "App neu gestartet von Agent Ops". */
export const marksOf = (actions: Action[] | undefined) => marks(actions).map((m, i) => ({ ...m, label: `${said(actions![i]!.action)} von ${who(actions![i]!)}` }));
