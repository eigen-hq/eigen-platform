// What the agent does, step by step, in the words of someone who watches a
// colleague work (E-790): "Looking at the backups of Nextcloud", never the
// name of a tool. A read is named by what it looks at; what changes
// something says what it does and what it did. A tool this list does not
// know reads from its own name, so a new one is never silent.
import { humanize, type Step } from "./thread.ts";

type Args = Record<string, unknown>;
type Named = (a: (key?: string) => string) => string;

// What each read looks at. a() is the app or the thing the call names, "" for none.
const of = (what: string, all = what) => ((a) => (a() ? `${what} of ${a()}` : all)) satisfies Named;
const SEES: Record<string, string | Named> = {
  listCatalog: "the app catalog",
  getCatalogEntry: (a) => (a() ? `${a()} in the catalog` : "the app catalog"),
  listApps: "your apps",
  getApp: (a) => a() || "the app",
  getAdaptation: of("your changes", "your changes to the app"),
  listBackups: of("the backups", "the backups"),
  getReachRules: "who may reach what",
  checkReach: (a) => (a() ? `whether ${a()} can be reached` : "whether it can be reached"),
  getAccess: (a) => (a() ? `who may open ${a()}` : "who may open what"),
  readAppHelp: (a) => (a() ? `how ${a()} works` : "how the app works"),
  listAppFiles: of("the files"),
  readAppFile: of("the files"),
  runAppSql: of("the data"),
  getDeploy: "the app's source",
  listDeployFiles: "the app's source",
  getCapabilityMap: "what your apps can do",
  getSignIns: "the sign-ins",
  getWiring: "how your apps work together",
  getMalware: "the malware check",
  getQuarantine: "what the malware check held back",
  listDevices: "your computers",
  getVulnerabilities: "known security holes",
  checkPackages: "known security holes",
  getProtection: "how you are protected",
  listBans: "who is blocked",
  listPlaces: "where your data is kept",
  listMailSenders: "who sends mail",
  getAlert: "what was noticed",
  listUsers: "the people",
  getEvidence: "the evidence",
  getMail: "the mail",
  getMailDomain: "the mail domain",
  listCertificates: "the encryption",
  getDNS: "the addresses",
  checkOutsidePorts: "what is open to the internet",
  getModels: "the AI models",
  getModelRoom: "the room for a model",
  listCellModels: "the models of your own",
  getModelsSpend: "what the AI costs",
  getModelsTokens: "what the AI is used for",
  listDatabases: "the databases",
  listGroups: "the groups",
  getGroupRemoval: "what goes with the group",
  listPods: of("the parts"),
  appLogs: of("the log"),
  appEvents: (a) => (a() ? `what happened to ${a()}` : "what happened"),
  appUsage: (a) => (a() ? `how much ${a()} uses` : "how much it uses"),
  listInbox: "what waits for you",
  listTodos: "the open to-dos",
  listChanges: "the latest changes",
  getChange: "the change",
  cellHealth: "how everything is doing",
  listNodes: "the machines",
  capacity: "the room that is left",
  listExtras: "the extra services",
  hosting: "your hosting",
  listBookings: "the booked machines",
  getStorage: "the storage",
  removalPlan: "what the removal would take along",
  nodeUsage: (a) => (a("node") || a() ? `how busy ${a("node") || a()} is` : "how busy the machines are"),
  trends: "how things develop",
  listAllBackups: "all backups",
  listBackupGaps: "gaps in the backups",
  getBackupTarget: "where the backups go",
  moveOutPlan: "what a move would take",
  getSetup: "how far the setup is",
  listAppTools: (a) => (a() ? `what ${a()} can do` : "what the app can do"),
  findAppApi: (a) => (a() ? `what ${a()} can do` : "what the app can do"),
  listMyApps: "your apps",
  findOperation: "the best way to do it",
  searchContext: "what I know about it",
  describeAppData: (a) => (a() ? `what is in ${a()}` : "what is in the app"),
  queryAppData: (a) => (a() ? `what is in ${a()} right now` : "what is in the app right now"),
  getContextEntry: "what I know about it",
  getAgentTask: "what the other agent found",
  listRemoteAgents: "the agents outside",
  getRemoteTask: "what the agent outside found",
  webSearch: "the web",
  readWebPage: "a page on the web",
  listMCPServers: "the tools outside",
  listMCPTools: "the tools outside",
  // Names of tools in older conversations.
  getLogs: of("the log"),
  getNodeUsage: (a) => (a("node") ? `how busy ${a("node")} is` : "how busy the machines are"),
  getCatalogApp: (a) => (a() ? `${a()} in the catalog` : "the app catalog"),
};

// What changes something, or asks for it: while it happens, and once it did.
// Many of these wait for a yes, so they say "prepare", never that it is done.
const it = (a: string) => a || "it";
const DOES: Record<string, (a: (key?: string) => string) => [string, string]> = {
  installApp: (a) => [`Preparing ${it(a())}`, `Prepared ${it(a())}`],
  updateApp: (a) => [`Preparing a change to ${it(a())}`, `Prepared a change to ${it(a())}`],
  removeApp: (a) => [`Preparing to remove ${it(a())}`, `Prepared to remove ${it(a())}`],
  restartApp: (a) => [`Preparing a restart of ${it(a())}`, `Prepared a restart of ${it(a())}`],
  restoreApp: (a) => [`Preparing to bring ${it(a())} back`, `Prepared to bring ${it(a())} back`],
  copyApp: (a) => [`Making a copy of ${it(a())} to try it on`, `Made a copy of ${it(a())} to try it on`],
  createBackup: (a) => [`Backing up ${it(a())}`, `Asked for a backup of ${it(a())}`],
  createBackups: () => ["Backing up your apps", "Asked for a backup of your apps"],
  createDeploy: () => ["Preparing the app", "Prepared the app"],
  setDeployManifest: () => ["Writing down what the app needs", "Wrote down what the app needs"],
  runPlan: () => ["Working through the plan", "Worked through the plan"],
  runAppCommand: (a) => [`Working in ${it(a())}`, `Worked in ${it(a())}`],
  callAppTool: (a) => [`Working in ${it(a())}`, `Worked in ${it(a())}`],
  callAppApi: (a) => [`Working in ${it(a())}`, `Worked in ${it(a())}`],
  editAppFile: (a) => [`Working in ${it(a())}`, `Worked in ${it(a())}`],
  callMCPTool: (a) => [`Using ${a("server") || "a tool outside"}`, `Used ${a("server") || "a tool outside"}`],
  askAgent: () => ["Asking another agent", "Asked another agent"],
  sendRemoteMessage: () => ["Asking an agent outside", "Asked an agent outside"],
  createNote: () => ["Making a note of it", "Made a note of it"],
  updateNote: () => ["Correcting a note", "Corrected a note"],
  deleteNote: () => ["Throwing away an old note", "Threw away an old note"],
  createPromise: () => ["Noting when to come back to you", "Noted when to come back to you"],
  createTodo: () => ["Writing down what only you can do", "Wrote down what only you can do"],
  checkTodo: () => ["Checking what you did", "Checked what you did"],
  requestRight: () => ["Asking for a right I lack", "Asked for a right I lack"],
  handOver: () => ["Bringing in a person", "Brought in a person"],
};

export type Look = { /** While it happens. */ now: string; /** Once it did. */ did: string; /** A read: what it looks at, alone. */ saw?: string };

const camel = (s: string) => s.replace(/_+([a-z])/g, (_, c: string) => c.toUpperCase());
const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** One call of the agent in plain words; title turns an app's name into the one people know. */
export function look(tool: string, args: string, title: (app: string) => string = (x) => x): Look {
  let v: Args = {};
  try {
    const x: unknown = JSON.parse(args);
    if (x && typeof x === "object") v = x as Args;
  } catch {
    // A call still being written has no whole arguments: its name says enough.
  }
  const name = camel(tool);
  // One call that makes another (E-710): what counts is the one it makes.
  if (name === "callOperation" && typeof v.operation === "string") return look(v.operation, JSON.stringify(Object.assign({}, v.body, v.query, v.path)), title);
  const a = (key?: string) => {
    const x = key ? v[key] : (v.app ?? v.name);
    return typeof x === "string" && x ? title(x) : "";
  };
  // The agent fetches what it needs to know about a field first.
  if (name === "openTopic") {
    const on = Array.isArray(v.topics) ? v.topics.filter((x): x is string => typeof x === "string").map((x) => humanize(x).toLowerCase()) : [];
    const what = on.length ? on.join(" and ") : "it";
    return { now: `Reading up on ${what}`, did: `Read up on ${what}` };
  }
  const does = DOES[name]?.(a);
  if (does) return { now: does[0], did: does[1] };
  const known = SEES[name];
  const saw = typeof known === "function" ? known(a) : known;
  if (saw) return { now: `Looking at ${saw}`, did: `Looked at ${saw}`, saw };
  const rest = /^(?:get|list|read|search|check|find)([A-Z].*)$/.exec(name)?.[1];
  if (rest) {
    const what = humanize(rest).toLowerCase();
    return { now: `Looking at ${what}`, did: `Looked at ${what}`, saw: what };
  }
  const w = humanize(name);
  return { now: w, did: w };
}

export type Trail = { /** What is behind it, each thing once, in order. */ done: string[]; /** What it does right now. */ now: string };

/** A turn's steps as one watches them: what it did, and what it is at. */
export function trail(steps: Step[], title?: (app: string) => string): Trail {
  const calls = steps.filter((s): s is Extract<Step, { kind: "call" }> => s.kind === "call");
  const done: string[] = [];
  let now = "";
  for (const c of calls) {
    const l = look(c.name, c.args, title);
    // While it runs it shows as what it is at; the same thing twice is one thing.
    if (c.output === null) now = l.now;
    else if (!done.includes(l.did)) done.push(l.did);
  }
  return { done, now: now || (calls.length ? "Thinking it over" : "Reading what you wrote") };
}

/** What it looked at and did, for the line under an answer: "Your apps", "Prepared a restart of Wiki". */
export function looked(steps: Step[], title?: (app: string) => string): string[] {
  const all = steps.flatMap((s) => (s.kind === "call" && s.output !== null && !s.failed ? [look(s.name, s.args, title)] : []));
  return [...new Set(all.map((l) => upper(l.saw ?? l.did)))];
}
