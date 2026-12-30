// What a failure says to a person (E-519, E-730), worked out from what the
// API or the operator answered. Pure, so it is tested.
import type { components } from "./api/schema";

import type { StepName } from "./elsewhere";

export type Problem = components["schemas"]["Error"];
type Way = { text: string; href?: string; label?: string; /** A page outside the cell, such as their account at a provider. */ out?: boolean; /** What to do at another company, shown right here (E-1880). */ step?: StepName };
export type Said = {
  /** What happened, one line. */
  title: string;
  /** Why, in plain words. */
  why?: string;
  /** Whether something broke on our side, or it is a no that has its reason. */
  broke: boolean;
  /** Whether the same call can work the next time. */
  again: boolean;
  /** What to do, the recommended one first. */
  ways: Way[];
  /** The technical text, for whoever wants it. */
  raw?: string;
};

// The page where the operation of a next step is done, and what its button says.
const PAGES: Record<string, [href: string, label: string]> = {
  setBackupTarget: ["/backups", "Choose where backups go"],
  getBackupTarget: ["/backups", "See where backups go"],
  listBackups: ["/backups", "See the backups"],
  createBackup: ["/backups", "Open Backups"],
  createExport: ["/backups", "Make a new export"],
  listExports: ["/backups", "Open Backups"],
  listChanges: ["/changes", "See the changes"],
  approveChange: ["/changes", "Decide on it"],
  listNodes: ["/machines", "See the machines"],
  bookMachine: ["/machines", "Add a machine"],
  createJoin: ["/machines", "Add a machine"],
  listExtras: ["/machines", "See what is turned on"],
  setExtra: ["/machines", "Open Machines"],
  updateApp: ["/apps", "See your apps"],
  getStorage: ["/storage", "See what fills it"],
  listCatalog: ["/catalog", "Open the catalog"],
  listApps: ["/apps", "See your apps"],
  listUsers: ["/team", "Open Team"],
  createUser: ["/team", "Open Team"],
  setAccess: ["/access", "Choose who opens it"],
  setModelsBudget: ["/ai", "Change the budget"],
  setModels: ["/ai", "Connect an AI"],
  getModelPrices: ["/ai", "Enter the price"],
  getModels: ["/ai", "Open AI"],
  setMail: ["/mail", "Set up mail"],
  getMail: ["/mail", "Open Mail"],
  getMoveIn: ["/backups", "See how far it is"],
  listUpdates: ["/updates", "See the updates"],
};

// What a failure asks a person to do at another company.
const ELSEWHERE: Record<string, StepName> = { "mail-blocked": "mail-port", "ai-key": "ai-key", "ai-credit": "ai-key", "ai-rights": "ai-key" };

const BROKE = new Set(["internal", "upstream", "unavailable", "timeout", "unknown"]);
// Words only a program says. A message made of them is evidence, not an answer.
const TECH = /\b\w*(Error|Exception)\b|dial tcp|context (deadline|canceled)|connection re(fused|set)|unmarshal|\bHTTP \d{3}\b|\b(EOF|nil|null|undefined)\b|Failed to fetch|\bx509\b|unexpected (token|end)|(: [^:]+){3}/;

const upper = (t: string) => (t ? t[0]!.toUpperCase() + t.slice(1) : t);
const stop = (t: string) => (/[.!?…]$/.test(t) ? t : `${t}.`);

/** A failure in sentences, as the operator writes them (cell.Failure): the
 * first is the headline, the rest why and what to do, and what follows
 * "Details:" the upstream's own text. */
export function parse(text: string): Problem {
  const [said = "", raw] = text.split(/ Details: (.*)$/s);
  // Not after a number: "on 4. December" is German for a day.
  const cut = said.search(/(?<!\d)[.?!] (?=\p{Lu})/u);
  return cut < 0 ? { error: said, code: "", raw } : { error: said.slice(0, cut + 1), detail: said.slice(cut + 2), code: "", raw };
}

/** What a task left, for one line in a list: without the details, and no
 * line at all where only a program could read it. */
export function inWords(result?: string): string {
  const { error, detail } = parse(result ?? "");
  return TECH.test(error) || /\{"|\b(GET|POST|PUT|PATCH|DELETE) \//.test(error) ? "It stopped over a technical problem." : [error, detail].filter(Boolean).join(" ");
}

// What the API and the console say comes in the reader's language (E-1130), so both are read here.
const isRetry = (t: string) => /^(please )?(try|export|run it|start it) again\b|^(versuch|probier)e? es (gleich |bitte )?(noch einmal|wieder)\b/i.test(t);
const isAsk = (t: string) => /\bask (the )?(ops|an agent)\b|\bops agent\b|\bfrage? (agent )?ops\b|\bfrage? einen agenten\b/i.test(t);

/** The person's reading of a problem. doing names what was tried ("downloading the export"); can says which buttons stand beside it. */
export function said(p: Problem, doing = "", can: { retry?: boolean; ask?: boolean } = {}): Said {
  let title = p.error.trim().replace(/\.$/, "");
  let why = p.detail?.trim();
  let raw = p.raw?.trim();
  if (!title || TECH.test(title)) {
    // The text is for a program: say what was tried, keep it as evidence.
    raw = [title, raw].filter(Boolean).join("\n");
    title = doing ? `${upper(doing)} did not work` : "This did not work";
  }
  // What an agent got wrong names the field first; a person reads the rule.
  const rule = title.match(/^[a-z][\w.[\]]*: (.+)$/s)?.[1];
  if (rule) {
    raw = [title, raw].filter(Boolean).join("\n");
    why = [`${stop(upper(rule))}`, why].filter(Boolean).join(" ");
    title = doing ? `${upper(doing)} did not work` : "Something here does not fit yet";
  }
  if (why && TECH.test(why)) {
    raw = [why, raw].filter(Boolean).join("\n");
    why = undefined;
  }
  if (why && (can.retry || can.ask)) why = why.replace(/\s*(?:(?:Try|Export|Back up) again|Versuch es noch einmal|Ask Ops|Frag Ops)(?:,? (?:or ask|oder frag) Ops)?\.?$/i, "").trim() || undefined;
  const all = p.next ?? [];
  const ways = all
    // The buttons say these already.
    .filter((s) => !(can.retry && isRetry(s.text)) && !(can.ask && isAsk(s.text)))
    .map((s) => {
      const at = s.operation ? PAGES[s.operation] : undefined;
      const text = stop(upper(s.text.trim()));
      // What one does on a page elsewhere is what its button says.
      if (s.link && /^https:\/\//.test(s.link)) return { text, href: s.link, label: text.replace(/\.$/, ""), out: true };
      if (s.operation === "getStepElsewhere" && ELSEWHERE[p.code]) return { text, step: ELSEWHERE[p.code], label: "Show me how" };
      return { text, href: at?.[0], label: at?.[1] };
    });
  // Two ways to the same page are one button.
  ways.forEach((w, i) => ways.findIndex((x) => x.href === w.href) < i && ([w.href, w.label] = [undefined, undefined]));
  const broke = BROKE.has(p.code) || !p.code;
  // A no stays a no, unless it says that trying again helps.
  const again = broke || !all.length || all.some((s) => /\b(again|wait|noch einmal|warte)\b/i.test(s.text));
  return { title: upper(title), why: why && stop(upper(why)), broke, again, ways, raw: raw || undefined };
}
