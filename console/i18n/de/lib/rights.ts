// What an agent asks to be allowed, in German (src/lib/rights.ts). English
// tells a tool without words of its own from its name: "Ask agent for Wiki".
// German takes what the audit log (told.ts) and the agents' steps (steps.ts)
// say: "Die Datenbank von Wiki abfragen", "Nachsehen, wer Wiki öffnen darf".
import { phrase } from "../../../src/lib/deed.ts";
import { rightDoes as does } from "../../../src/lib/rights.ts";
import { humanize } from "../../../src/lib/thread.ts";
import { looks, SEES } from "./steps.ts";
import { TOLD } from "./told.ts";
export * from "../../../src/lib/rights.ts";

// Those that name something else than an app.
const NO_APP: Record<string, string> = {
  createBackups: "alle Apps sichern",
  holdMailSender: "die Mails eines Absenders anhalten",
  nodeUsage: "nachsehen, wie ausgelastet die Server sind",
  setLeave: "den letzten Tag einer Person festlegen",
  setPlace: "die Adressen eines Ortes ändern",
};

function words(tool: string, app: string): string {
  const own = NO_APP[tool], told = TOLD[tool], sees = SEES[tool];
  if (own) return own;
  if (told === undefined && sees !== undefined) {
    const at = typeof sees === "string" ? sees : sees(() => app);
    return looks(at).did.startsWith("Nachgesehen") ? `nachsehen, ${at}` : `${at} ansehen`;
  }
  // Without an app "[ zu {on}]" falls away, and "von {on}" is "von der App".
  const named = app || !/\[[^\]]*\{on/.test(told ?? "[{on}]");
  return phrase(tool, named ? ["app/it"] : [], () => app || "die App");
}

export function rightDoes(r: { tool: string; app: string; taskApp?: string }, title: (app: string) => string): string {
  const said = does(r, title);
  if (!said.startsWith(humanize(r.tool))) return said;
  const app = r.app && title(r.app);
  const what = words(r.tool, app);
  const whole = app && !what.includes(app) ? `für ${app} ${what}` : what;
  const past = !!app && r.taskApp !== undefined && r.taskApp !== r.app;
  return `${whole.charAt(0).toUpperCase()}${whole.slice(1)}${past ? ", mit Einblick in die App" : ""}`;
}
