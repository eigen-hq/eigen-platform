// What a person finishes for an assistant or an agent (E-710), in the words
// of the page /finish: what it is about, the fields they fill in, and what
// came back for their eyes alone.
import type { components } from "./api/schema";
import { exact } from "./time.ts";

export type Handoff = components["schemas"]["Handoff"];
export type Fact = { name: string; label: string; value: string };

// Each job in plain words: what it does, and its button. Any other says what
// the platform's contract says.
const JOBS: Record<string, [title: string, button: string]> = {
  setGitAccess: ["Let the cell read a private repository", "Give it access"],
  setAppCredentials: ["Give an app the keys it needs", "Keep them"],
  setDeployCredentials: ["Give a new app the keys it needs", "Keep them"],
  setProtection: ["Connect a list of known attackers", "Connect it"],
  createUser: ["Create an account", "Create the account"],
  createUserToken: ["Create a new password for a script", "Create the password"],
  inviteUser: ["Invite someone to the cell", "Create the invite"],
  replacePassword: ["Make a password someone else may know useless", "Give them a new one"],
  createMailPassword: ["Create a password for a mail program", "Create the password"],
  createDeviceCode: ["Add your computer", "Show me the command"],
  createMyData: ["Take along what is kept about you", "Download it"],
  createUserData: ["Take along what is kept about someone who left", "Download it"],
  createEvidence: ["Put the audit evidence together", "Download it"],
  createBreachReport: ["Write the report for the authority", "Download it"],
  createBreachRegister: ["Create the list of all cases of lost data", "Download it"],
  createProcessingRecord: ["Create the record of processing", "Download it"],
  setMail: ["Connect the mail server the cell sends with", "Connect it"],
  setDNSZone: ["Let the cell set its own addresses", "Connect it"],
  setChannel: ["Send warnings to a chat", "Connect it"],
  setModels: ["Connect an AI provider", "Connect it"],
  addModelKey: ["Create a key for the cell's AI", "Create the key"],
  addDatabaseClient: ["Create a login to an app's database", "Create the login"],
  createSSOClient: ["Let people sign in to a service with their cell account", "Register it"],
  firstSignIn: ["Get into an app for the first time", "Show me how"],
  approveProposal: ["Finish the setting the agent prepared", "Approve it"],
  createJoin: ["Add a machine", "Show me the command"],
  setBackupTarget: ["Connect the place your backups go to", "Connect it"],
  setBackupPlace: ["Connect a second place for your backups", "Connect it"],
  moveOutName: ["Take the cell's address along to a new server", "Download names.env"],
  createEmergencySheet: ["Keep the page that restores a lost cell", "Download it"],
  downloadExport: ["Download everything the cell holds", "Download it"],
  getFindContent: ["Download a file that was held back", "Download it"],
  getTaskAttachment: ["Download a file from a conversation", "Download it"],
  sendMoveInvites: ["Invite everyone who moved in", "Invite them"],
  setMyAppKey: ["Let your agents work in an app as you", "Keep the key"],
  setRemoteAgent: ["Connect an agent of another system", "Connect it"],
  setMCPServer: ["Connect the tools of another system", "Connect them"],
};
export const jobOf = (h: Pick<Handoff, "operation" | "says" | "enter">): { title: string; button: string } => {
  const j = JOBS[h.operation];
  return j ? { title: j[0], button: j[1] } : { title: h.says, button: h.enter.length ? "Finish it" : "Go ahead" };
};

/** What the browser keeps as a file, though it comes as the text `file` of an answer: its name. */
export const FILES: Record<string, string> = { moveOutName: "names.env" };

// Fields whose name says it all, as labelOf reads it from the name: written
// out, so that every language has its own word for them.
const PLAIN = [
  ["address", "Address"], ["admin", "Admin"], ["agents", "Agents"], ["algorithm", "Algorithm"], ["app", "App"], ["apps", "Apps"], ["arch", "Arch"],
  ["baseUrl", "Base URL"], ["bucket", "Bucket"], ["by", "By"], ["clientSecret", "Client secret"], ["command", "Command"], ["context", "Context"],
  ["created", "Created"], ["database", "Database"], ["description", "Description"], ["domain", "Domain"], ["email", "Email"], ["engine", "Engine"],
  ["error", "Error"], ["everyone", "Everyone"], ["fast", "Fast"], ["folder", "Folder"], ["from", "From"], ["groups", "Groups"], ["guest", "Guest"],
  ["key", "Key"], ["keyName", "Key name"], ["kind", "Kind"], ["label", "Label"], ["link", "Link"], ["login", "Login"], ["machine", "Machine"],
  ["message", "Message"], ["model", "Model"], ["monthly", "Monthly"], ["own", "Own"], ["owner", "Owner"], ["password", "Password"], ["port", "Port"],
  ["prefix", "Prefix"], ["privateNetwork", "Private network"], ["problem", "Problem"], ["provider", "Provider"], ["public", "Public"],
  ["readOnly", "Read only"], ["reason", "Reason"], ["region", "Region"], ["scheme", "Scheme"], ["secret", "Secret"], ["server", "Server"],
  ["share", "Share"], ["since", "Since"], ["source", "Source"], ["state", "State"], ["step", "Step"], ["tenant", "Tenant"], ["title", "Title"],
  ["token", "Token"], ["type", "Type"], ["until", "Until"], ["user", "User"], ["username", "Username"], ["value", "Value"], ["vendor", "Vendor"],
  ["version", "Version"], ["way", "Way"], ["where", "Where"], ["write", "Write"], ["zone", "Zone"],
] as const;
const LABELS: Record<string, string> = {
  ...Object.fromEntries(PLAIN),
  accessKey: "Access key ID",
  apiKey: "API key",
  anthropicUrl: "Address for Anthropic clients",
  openaiUrl: "Address for OpenAI clients",
  clientId: "Client ID",
  dn: "Name",
  endpoint: "Goes to",
  expires: "Works until",
  expiresAt: "Works until",
  host: "Goes to",
  issuer: "Issuer",
  privateKey: "Private key",
  redirectUris: "Leads back to",
  reputationKey: "The list's key",
  secretKey: "Secret key",
  url: "Address",
};
/** A field's name for a person: "secretKey" is Secret key, "values.SMTP_PASSWORD" SMTP password. */
export function labelOf(name: string): string {
  const last = name.slice(name.lastIndexOf(".") + 1);
  if (Object.hasOwn(LABELS, last)) return LABELS[last]!;
  const words = last
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/[_-]+/g, " ")
    .trim();
  // A shouted name, as apps read their settings: its known short forms stay.
  const said = words
    .split(" ")
    .map((w) => (/^(api|url|id|smtp|s3|oidc|sso|dns|ip|tls|ssh|db)$/i.test(w) ? w.toUpperCase() : w.toLowerCase()))
    .join(" ");
  return said.charAt(0).toUpperCase() + said.slice(1);
}
/** Whether a field takes more than a line, such as a key file. */
export const long = (name: string) => /private_?key|certificate|kubeconfig/i.test(name);

const WHEN = /^\d{4}-\d\d-\d\dT[\d:.]+(Z|[+-]\d\d:\d\d)$/;
function said(v: unknown): string {
  if (typeof v === "string") return WHEN.test(v) ? exact(v) : v;
  if (typeof v === "boolean") return v ? "yes" : "no";
  return String(v);
}
/** An object as facts to read, one line each; what is empty stays out. */
export function factsOf(v: unknown, at = ""): Fact[] {
  if (v === null || v === undefined || v === "") return [];
  if (Array.isArray(v) && v.every((x) => typeof x !== "object")) return v.length ? [{ name: at, label: labelOf(at), value: v.map(said).join(", ") }] : [];
  if (typeof v === "object") return Object.entries(v).flatMap(([k, x]) => factsOf(x, Array.isArray(v) ? at : k));
  return [{ name: at, label: labelOf(at), value: said(v) }];
}

/** What of an answer only the person reads, by its field: it starts hidden. */
export const hidden = (name: string) => /password|secret|token|key$|command|link/i.test(name) && name !== "accessKey";
