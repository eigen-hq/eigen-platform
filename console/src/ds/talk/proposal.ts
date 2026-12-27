// A setting, a call or a plan an agent proposed in its task (E-202, E-203,
// E-531), in the platform's words.
import type { components } from "../../lib/api/schema";
import type { Task } from "../../lib/task";
import { argvText, runsAs } from "../../lib/change.ts";
import { word } from "../../lib/soul.ts";
import { localTimes } from "../../lib/time.ts";

export type Proposal = NonNullable<Task["proposal"]>;

/** Whether a proposal of the task is still a person's to decide: the platform withdraws one about an app that was removed. */
export const proposed = (t: Task) => !!t.proposal && !t.proposal.ended;

export const proposalTitle: Record<Proposal["operation"], string> = {
  setBackupTarget: "Set where backups go",
  setMail: "Set the mail server",
  setMailDomain: "Move the mail domain",
  setDNSZone: "Let the cell set its DNS records",
  setDNSRecords: "Change DNS records",
  setModels: "Set the model provider",
  setCellModel: "Run a model in the cell",
  callMCPTool: "Call a tool outside the cell",
  createDeploy: "Prepare an app to install",
  grantSupport: "Give support access for a while",
  runPlan: "Carry out a plan",
  setMyAppKey: "Give your key for an app",
  setProtection: "Change how the cell protects itself",
  setSenderLimit: "Give a sender a limit of its own",
  setPlace: "Change a place apps' rules name",
  setLeave: "Set someone's last day",
  setPlatformUpdate: "Update the platform",
};

// A plan's steps, each with what kind of step it is, so a whole job reads as one list.
type StepCall = { app: string; method: string; path: string; headers?: Record<string, string>; body?: unknown };
type StepCommand = { app: string; argv: string[]; user?: string; effect?: string };
type StepTool = { app: string; tool: string; arguments?: Record<string, unknown>; /** What the app itself asks first, in its words (E-1205). */ asks?: string };
export type PlanStep = {
  says?: string;
  /** What follows from it that nothing takes back (E-1035). */
  means?: string;
  /** What a call of the platform brings that says does not name (E-1283). */
  with?: components["schemas"]["CallValue"][];
  why?: string;
  group?: unknown;
  members?: unknown;
  person?: unknown;
  access?: unknown;
  command?: StepCommand;
  call?: StepCall;
  tool?: StepTool;
  /** Anything else of the platform (E-710). */
  operation?: unknown;
  /** What an admin's yes may let run by itself from now on (E-608, E-614): why never, the step whose offer covers this one, or the places that may differ, those a plan's alike steps differ in opened to begin with. */
  offer?: { never?: string; by?: number; covers?: number[]; open?: string[]; openable?: string[]; template?: string };
};
export const planSteps = (p: Proposal): PlanStep[] => (p.operation === "runPlan" && Array.isArray(p.values.steps) ? (p.values.steps as PlanStep[]) : []);
/** The step of a plan that is only one: then the card is about it, not about a plan. */
export const onlyStep = (p: Proposal) => {
  const steps = planSteps(p);
  return steps.length === 1 && steps[0]!.says ? steps[0]! : undefined;
};
// An app that asks first says what it does in a line, and below an empty one all it shows before the yes (E-1205, E-1161).
const line = (says = "") => says.split("\n\n", 1)[0]!;
/** What a step does, in a line, its moments in the person's own time; one that something can take back may hold a command, which stays to the letter. */
export const stepSays = (st: { says?: string; means?: string }) => (st.means ? localTimes(line(st.says)) : line(st.says));
/** All an app shows before a yes to its step, word for word, such as the mail that goes out. */
export const stepText = (st: { says?: string }) => (st.says ?? "").slice(line(st.says).length).trim();
/** What a step runs in an app to the letter, for who wants to see it (E-1289). */
export const stepExactly = (st: PlanStep) =>
  st.command
    ? argvText(st.command.argv) + runsAs(st.command.user)
    : st.call
      ? [`${st.call.method} ${st.call.path}`, ...Object.entries(st.call.headers ?? {}).map(([k, v]) => `${k}: ${v}`), ...(st.call.body === undefined ? [] : [typeof st.call.body === "string" ? st.call.body : JSON.stringify(st.call.body, null, 2)])].join("\n")
      : "";
/** What its card is called: several steps are things to do, not "a plan" (E-1216). */
export const proposalName = (p: Proposal) => {
  const n = planSteps(p).length;
  return n > 1 ? `Do these ${word(n)} things` : proposalTitle[p.operation];
};
/** What a proposal does, in a line. */
export const proposalSays = (p: Proposal) => line(onlyStep(p)?.says) || proposalName(p);
export const stepKind = (st: PlanStep) => (st.group ? "Group" : st.members ? "Members" : st.person ? "Person" : st.access ? "Access" : st.command || st.call || st.tool ? "In the app" : st.operation ? "In the cell" : "");

/** What of a task waits for a person, each by its title: a plan by its steps. */
export const waiting = (t: Task): string[] => [
  ...(t.proposal && proposed(t) && !t.proposal.sent ? [planSteps(t.proposal).flatMap((x) => line(x.says) || []).join(", ") || proposalTitle[t.proposal.operation]] : []),
  ...t.rights.filter((r) => r.state === "open").map((r) => r.what),
  ...t.todos.filter((d) => d.state === "open").map((d) => d.title),
];

// A call or tool step part by part, each with its place as a rule names it
// (path/2, query/page, body/title, arguments/id) and what stands before it.
export type CallPart = { place: string; value: string; pre: string };
const escapeKey = (k: string) => k.replaceAll("~", "~0").replaceAll("/", "~1");
function leaves(v: unknown, at: string, label: string, out: CallPart[]) {
  if (v && typeof v === "object") {
    for (const [k, e] of Array.isArray(v) ? v.map((e, i) => [String(i), e] as const) : Object.entries(v)) leaves(e, `${at}/${escapeKey(k)}`, label ? `${label}.${k}` : k, out);
    return;
  }
  out.push({ place: at, value: typeof v === "string" ? v : JSON.stringify(v), pre: `${label}:` });
}
export function callParts(st: PlanStep): CallPart[] {
  const out: CallPart[] = [];
  if (st.tool) {
    out.push({ place: "tool", value: st.tool.tool, pre: "" });
    if (st.tool.arguments && Object.keys(st.tool.arguments).length) leaves(st.tool.arguments, "arguments", "", out);
    return out;
  }
  if (!st.call) return out;
  out.push({ place: "method", value: st.call.method, pre: "" });
  const [path = "", query] = st.call.path.split(/\?(.*)/s, 2);
  path
    .replace(/^\//, "")
    .split("/")
    .forEach((seg, i) => out.push({ place: `path/${i}`, value: seg, pre: "/" }));
  if (query) {
    // A key that repeats names each value by its index, as the API does: query/tag/0.
    const pairs = query.split("&").map((kv) => kv.split(/=(.*)/s, 2));
    const key = (k: string) => escapeKey(decodeURIComponent(k));
    const seen: Record<string, number> = {};
    pairs.forEach(([k = "", v = ""], i) => {
      const n = pairs.filter(([o = ""]) => key(o) === key(k)).length;
      const at = (seen[key(k)] = (seen[key(k)] ?? -1) + 1);
      out.push({ place: `query/${key(k)}${n > 1 ? `/${at}` : ""}`, value: decodeURIComponent(v), pre: `${i ? "&" : "?"}${k}=` });
    });
  }
  const body = st.call.body;
  if (typeof body === "string") out.push({ place: "body", value: body, pre: "body:" });
  else if (body !== undefined && body !== null) leaves(body, "body", "", out);
  return out;
}

export const credentialLabel: Record<string, string> = {
  accessKey: "Access key ID",
  secretKey: "Secret key",
  password: "Password",
  privateKey: "Private key",
  apiKey: "API key",
  secret: "The key's secret",
  reputationKey: "The list's key",
};

// A call's endpoint only pins the server's save for the API.
export const shownValue = (p: Proposal, k: string, v: unknown) =>
  !(p.operation === "callMCPTool" && k === "endpoint") && (v !== "" || p.operation === "setMailDomain") && v !== null && v !== undefined;

// A value as the setting means it: tokensPerHour 0 sets no limit.
export const valueText = (k: string, v: unknown) =>
  k === "tokensPerHour" && v === 0 ? "no limit" : k === "domain" && v === "" ? "back to the cell's domain" : typeof v === "object" ? JSON.stringify(v) : String(v);
