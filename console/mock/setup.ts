// The first setup of a new cell (E-652), with the API's rules: whether a step
// is done is read from the cell. MOCK_NEW=1 shows a cell right after its
// install; MOCK_NEW=host one whose host took care of the name, the mail and
// the backups; MOCK_NEW=admin one opened with the built-in account;
// MOCK_NEW=asked one whose first colleague is in already and asks for an app.
import { onDuty } from "./duty.ts";
import type { components } from "../src/lib/api/schema";
import { none } from "./adapted.ts";
import { jobsOf } from "./capabilities.ts";
import type { Cell } from "./data.ts";
import { requests } from "./requests.ts";

type S = components["schemas"];
const STEPS = ["company", "models", "backups", "mail", "apps", "people"] as const;
const DAY = 86_400_000;

/** Empties the cell to what an install leaves: the first person and nothing else. */
export function newCell(c: Cell, kind: string, me: string): void {
  c.sample = c.apps[0];
  none();
  Object.assign(c, {
    apps: [], changes: [], backups: [], tasks: [], deploys: [], notes: [], pods: {}, events: {}, items: {}, malware: {}, vulns: {}, purposes: {}, signIns: {},
    requests: [], actions: [], context: [], cellModels: [], modelKeys: [], databaseClients: [], channels: [], ping: {}, ssoClients: [], support: [], backupGaps: [], remoteAgents: [], mcpServers: [],
    users: c.users.filter((u) => u.username === me).map((u) => ({ ...u, groups: ["cell-admins"], email: me === "admin" ? undefined : "anna@mueller-bau.de" })),
    company: { name: "" }, setup: {},
    backupTarget: { configured: false, prefix: c.backupTarget.prefix },
    mail: { configured: false, tls: false, own: false, ownServer: { ...c.mail.ownServer!, health: undefined, proven: false, asleep: true } },
    mailboxes: { ...c.mailboxes, mailboxes: [], shared: [], adminMail: { postmaster: [], abuse: [] } },
    models: { ...c.models, configured: false, pending: undefined, providers: [], model: undefined, provider: undefined },
    modelsBudget: { ...c.modelsBudget, monthly: undefined, agents: {}, keys: {}, apps: {}, departments: {}, spent: { ...c.modelsBudget.spent, all: 0, knowledge: 0, agents: {}, keys: {}, apps: {}, people: {} } },
    modelsUsage: { ...c.modelsUsage, accounts: [] },
    health: { ...c.health, state: "ok", since: undefined, findings: [] },
  });
  c.catalog.push({ ...c.catalog[0]!, name: "office", title: "Eigen Office", usedFor: "Office", category: "Files and documents", description: "Files, chat, tasks, notes, calendar, calls and mail for the whole team, with agents that help in all of it.", version: "0.1.17", subdomain: "office", source: "image", auth: "oidc", database: "postgres", downloads: [], follows: undefined, knowledge: undefined, capabilities: jobsOf("office") });
  if (me === "admin") c.users.push({ username: "admin", name: "admin", groups: ["cell-admins"], active: true, lastLogin: new Date().toISOString() });
  for (const g of c.groups) g.members = g.members.filter((m) => m === me);
  c.groups = c.groups.filter((g) => g.name.startsWith("cell-"));
  c.quarantine = { ...c.quarantine, finds: [] };
  c.sensor = { ...c.sensor, alerts: [] };
  for (const n of c.nodes) Object.assign(n, { apps: [], planned: undefined });
  if (kind === "asked") {
    c.users.push({ username: "lea", name: "Lea Hoffmann", email: "lea@mueller-bau.de", groups: [], active: true, lastLogin: new Date().toISOString() });
    c.requests = requests(c, Date.now()).slice(0, 1).map((r) => ({ ...r, people: r.people.slice(0, 1), same: [], choices: [] }));
  }
  if (kind === "host") {
    c.company = { name: "Mueller Bau GmbH" };
    c.backupTarget = { configured: true, kind: "s3", where: "https://fsn1.your-objectstorage.com/mueller-bau", prefix: c.backupTarget.prefix };
    c.mail = { ...c.mail, configured: true, own: false, host: "smtp.example.net", port: 587, from: "cell@mueller-bau.de" };
  }
}

export function setupView(c: Cell, now = Date.now()): S["Setup"] {
  const kept = (c.setup ??= { finishedAt: new Date(now - 90 * DAY).toISOString() });
  const company = c.apps.some((a) => !a.owner);
  const done = {
    company: !!c.company.name,
    models: !!c.models.providers.length || !!onDuty("anna").onDuty,
    backups: c.backupTarget.configured,
    mail: c.mail.configured,
    apps: company,
    people: c.users.filter((u) => u.active && !u.machine && u.username !== "admin").length > 1,
  };
  const steps = STEPS.map((id): S["Setup"]["steps"][number] => {
    if (done[id]) return { id, state: "done" };
    if (kept[id] === "skipped") return { id, state: "skipped" };
    if (kept[id] && Date.parse(kept[id]) > now) return { id, state: "later", until: kept[id] };
    const known = c.users.some((u) => u.email?.endsWith("@mueller-bau.de"));
    if (known && id === "company") return { id, state: "open", suggestion: "Mueller Bau" };
    // Where their mail is, as their domain's MX records say (internal/api/mailat.go).
    if (known && id === "mail") return { id, state: "open", found: process.env.MOCK_FOUND ? { at: process.env.MOCK_FOUND === "google" ? "Google" : "Microsoft 365", server: "smtp.office365.com", port: 587 } : { at: "IONOS", server: "smtp.ionos.de", port: 465 } };
    return { id, state: "open" };
  });
  return { fresh: !kept.finishedAt && (!!kept.startedAt || (!company && steps.some((s) => s.state === "open"))), startedAt: kept.startedAt, finishedAt: kept.finishedAt, steps };
}

export function changeSetup(c: Cell, r: { started?: boolean; finished?: boolean; step?: string; state?: string }): S["Setup"] {
  const now = Date.now(), kept = (setupView(c), c.setup!);
  if (r.started) kept.startedAt ??= new Date(now).toISOString();
  if (r.finished) kept.finishedAt = new Date(now).toISOString();
  if (r.step) {
    if (r.state === "later") kept[r.step] = new Date(now + (r.step === "backups" ? 1 : 7) * DAY).toISOString();
    else if (r.state === "skipped") kept[r.step] = "skipped";
    else delete kept[r.step];
  }
  return setupView(c, now);
}
