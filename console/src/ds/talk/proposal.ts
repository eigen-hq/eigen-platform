// A setting, a call or a plan an agent proposed in its task (E-202, E-203,
// E-531), in the platform's words.
import type { Task } from "../../lib/task";

export type Proposal = NonNullable<Task["proposal"]>;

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
  grantSupport: "Let support in for a while",
  runPlan: "Carry out a plan",
  setMyAppKey: "Give your key for an app",
  setProtection: "Change how the cell protects itself",
  setSenderLimit: "Give a sender a limit of its own",
  setPlace: "Change a place apps' rules name",
};

// A plan's steps, each with what kind of step it is, so a whole job reads as one list.
type PlanStep = { says?: string; why?: string; group?: unknown; members?: unknown; person?: unknown; access?: unknown; command?: unknown };
export const planSteps = (p: Proposal): PlanStep[] => (p.operation === "runPlan" && Array.isArray(p.values.steps) ? (p.values.steps as PlanStep[]) : []);
export const stepKind = (st: PlanStep) => (st.group ? "Group" : st.members ? "Members" : st.person ? "Person" : st.access ? "Access" : st.command ? "In the app" : "");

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
