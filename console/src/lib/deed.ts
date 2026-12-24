// What an action was, as a person would tell it: "restarted Nextcloud",
// "gave Jonas Keller admin rights". The record keeps the operation's name;
// this is only how it is read. An operation nobody wrote a sentence for is
// told from its name, so a new one reads right from its first day.
import type { components } from "./api/schema";

type Action = components["schemas"]["Action"];
/** What someone does and what they did: "restart", "restarted"; {on} stands for what it was on. */
type Told = [does: string, did: string, rest: string];

// Whose name does not tell it, or tells it in our words.
const TOLD: Record<string, Told> = {
  accept: ["bring", "brought", "{on} in"],
  acceptDeployMalware: ["let", "let", "{on} in despite a finding"],
  approveChange: ["say", "said", "yes to a change in {on}"],
  approveProposal: ["say", "said", "yes to what an agent proposed"],
  backup: ["back up", "backed up", "{on}"],
  callOperation: ["use", "used", "the platform for {on}"],
  callAppApi: ["work", "worked", "in {on}"],
  callAppTool: ["work", "worked", "in {on}"],
  changeGroupMembers: ["change", "changed", "who is in {group}{who}"],
  command: ["run", "ran", "a command in {on}"],
  createBackup: ["back up", "backed up", "{on}"],
  createBackups: ["back up", "backed up", "every app"],
  createChange: ["propose", "proposed", "a change in {on}"],
  createDeploy: ["start", "started", "to set up {on}"],
  createEvidence: ["make", "made", "the proof for an audit"],
  createEmergencySheet: ["take", "took", "the emergency sheet"],
  createTask: ["give", "gave", "the agents a task about {on}"],
  createUser: ["add", "added", "{on}"],
  endSupport: ["end", "ended", "the support access of {on}"],
  grantIdentityRights: ["give", "gave", "{on} rights over the sign-in"],
  grantSupport: ["let", "let", "{on} in for support"],
  holdMailSender: ["stop", "stopped", "the mail of {on}"],
  isolate: ["cut", "cut", "{on} off the network"],
  leave: ["leave", "left", "the cell"],
  join: ["join", "joined", "the cell"],
  liftBan: ["let", "let", "{on} back in"],
  lookForBackups: ["look", "looked", "for backups"],
  password: ["set", "set", "a new password for {on}"],
  reconnect: ["connect", "connected", "{on} to the network again"],
  redeploy: ["set up", "set up", "{on} anew"],
  rejectChange: ["say", "said", "no to a change in {on}"],
  replacePassword: ["make", "made", "the old password of {on} useless"],
  resetSecondFactor: ["reset", "reset", "the second factor of {on}"],
  restore: ["bring", "brought", "{on} back from a backup"],
  restoreApp: ["bring", "brought", "{on} back from a backup"],
  restoreTest: ["test", "tested", "the backup of {on}"],
  setAccess: ["change", "changed", "who opens {on}"],
  setModelsBudget: ["set", "set", "the budget for the AI"],
  setModels: ["set up", "set up", "the AI models"],
  setUnderAttack: ["switch", "switched", "the protection against attacks"],
  startExportDownload: ["download", "downloaded", "an export of everything"],
  stopTask: ["stop", "stopped", "a task"],
  undoChange: ["take back", "took back", "a change in {on}"],
  warnAdmins: ["warn", "warned", "the admins{about}"],
};

const DID: Record<string, string> = { begin: "began", bring: "brought", cancel: "cancelled", cut: "cut", forget: "forgot", give: "gave", hold: "held", keep: "kept", make: "made", plan: "planned", put: "put", read: "read", reset: "reset", run: "ran", send: "sent", set: "set", speak: "spoke", stop: "stopped", take: "took", undo: "undid", withdraw: "withdrew" };
const past = (verb: string) => DID[verb] ?? (/[^aeiou]y$/.test(verb) ? `${verb.slice(0, -1)}ied` : `${verb}${verb.endsWith("e") ? "d" : "ed"}`);
// Words of our own in an operation's name, and what a person calls them.
const SAID: Record<string, string> = { node: "machine", "sso client": "sign-in", "mcp server": "tool", "models budget": "budget for the AI", "model routing": "choice of the AI model", "app sql": "query", deploy: "install" };
// What a target's own name already says: "restarted Nextcloud", not "restarted the app of Nextcloud".
const SELF: Record<string, string[]> = { app: ["app"], user: ["user"], group: ["group"], agent: ["agent"], node: ["machine"], machine: ["machine"], deploy: ["deploy"] };

/** Names in a row: "Nextcloud, Outline and 2 more". */
export const list = (names: string[]) => (names.length > 3 ? `${names.slice(0, 2).join(", ")} and ${names.length - 2} more` : names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names.at(-1)}` : (names[0] ?? ""));

type Deed = Pick<Action, "action" | "targets" | "outcome">;
/** What someone did, small at its start and without who: "restarted Nextcloud". The same thing done several times is one, on all it was on. `word` names a target. */
export function deed(a: Deed | Deed[], word: (target: string) => string): string {
  const same = Array.isArray(a) ? a : [a], { action, outcome } = same[0]!;
  // A call without a name of its own (POST /v0/...) stays what it is.
  if (!/^[a-z][A-Za-z]*$/.test(action)) return `${outcome === "failed" ? "tried" : "called"} ${action}`;
  const targets = [...new Set(same.flatMap((x) => x.targets))].filter((t) => !t.startsWith("change/") && t !== "cell");
  const named = (keep: (t: string) => boolean) => list(targets.filter(keep).map(word));
  const on = named(() => true), group = (t: string) => t.startsWith("group/"), others = named((t) => !group(t));
  let told = TOLD[action];
  if (!told) {
    const [verb = "", ...more] = action.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2").split(" ");
    const noun = more.map((w) => (w.length > 1 && w === w.toUpperCase() ? w : w.toLowerCase())).join(" ");
    const self = targets.some((t) => SELF[t.split("/")[0]!]?.includes(noun));
    told = [verb, past(verb), !noun || self ? "{on}" : `the ${SAID[noun.toLowerCase()] ?? noun} of {on}`];
  }
  const rest = (on ? told[2] : told[2].replace(/ (of|about|for|in) \{on\}/, ""))
    .replace("{on}", on || "the cell")
    .replace("{group}", named(group) || "a group")
    .replace("{who}", others && ` (${others})`)
    .replace("{about}", others && ` about ${others}`);
  const times = same.length > 1 && targets.length < 2 ? (same.length === 2 ? " twice" : ` ${same.length} times`) : "";
  if (outcome === "failed") return `tried to ${told[0]} ${rest}${times}`;
  return `${told[1]} ${rest}${times}${outcome === "rolledBack" ? " and took it back" : ""}`;
}

/** The same as a line of its own: "Restarted Nextcloud". */
export const deedLine = (a: Deed | Deed[], word: (target: string) => string) => deed(a, word).replace(/^./, (x) => x.toUpperCase());
