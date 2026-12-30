// What waits for the person (E-532), as the API lists it: changes, staff
// requests, the agents' questions, proposals, rights and to-dos, alerts and
// held senders, each with the calls that answer it. Putting off and
// answering a right or a to-do are played in memory.
import type { components } from "../src/lib/api/schema";
import { headline } from "../src/lib/change.ts";
import { agentName, type Task } from "../src/lib/task.ts";
import { planSteps, stepSays, stepText, type Proposal } from "../src/ds/talk/proposal.ts";
import type { Cell } from "./data.ts";
import { breaches } from "./breaches.ts";
import { requests } from "./requests.ts";

type S = components["schemas"];
type Item = S["InboxItem"];
type Action = S["InboxAction"];

const later = new Map<string, string>();
const act = (answer: Action["answer"], label: string, operation: string, params: Record<string, string>, body?: Record<string, unknown>, input?: string[]): Action => ({ answer, label, operation, params, ...(body && { body }), ...(input && { input }) });

const PROPOSES: Record<string, string> = {
  setBackupTarget: "Set the backup target", setMail: "Set the mail server", setMailDomain: "Move the mail domain", setDNSZone: "Let the cell set its DNS records", setDNSRecords: "Change DNS records",
  setModels: "Set the model provider", setCellModel: "Run a model in the cell", callMCPTool: "Call a tool outside the cell", createDeploy: "Prepare an app to install", grantSupport: "Let support in for a while",
  runPlan: "Carry out a plan", setProtection: "Change how the cell protects itself", setSenderLimit: "Give a mail sender a limit of its own",
};

// As the API (E-1035): a plan of one step is that step, one of several says each.
function proposes(p: Proposal): Pick<Item, "title" | "means" | "does" | "text" | "app" | "inApp"> {
  const steps = planSteps(p).map((s) => ({ says: stepSays({ says: s.says }).replaceAll("`", ""), ...(s.means && { means: s.means }), ...(stepText(s) && { text: stepText(s) }) }));
  const [first, ...more] = steps;
  const apps = [...new Set(planSteps(p).map((s) => s.call?.app ?? s.tool?.app ?? (s.command as { app?: string } | undefined)?.app))];
  const inside = apps.length === 1 && apps[0] ? { app: apps[0], inApp: true } : {};
  if (!first) return { title: PROPOSES[p.operation] ?? p.operation };
  return more.length ? { title: `${first.says}, and ${more.length} more ${more.length === 1 ? "step" : "steps"}`, does: steps, ...inside } : { title: first.says, means: first.means, text: first.text, ...inside };
}

function waiting(c: Cell, role: string, held: S["HeldSender"][], alerts: S["Alert"][]): Item[] {
  const title = (app: string) => c.apps.find((a) => a.name === app)?.title || app;
  const out: Item[] = [];
  for (const x of c.changes) {
    if (x.phase !== "WaitingForApproval" || !x.mayDecide) continue;
    const name = { name: x.name };
    out.push({
      id: `change:${x.name}`, kind: "change", title: headline(x, title(x.app)), means: x.removal?.says, why: x.reason, app: x.app, at: x.createdAt, open: { operation: "getChange", params: name },
      by: x.requester.kind === "Human" ? { kind: "person", name: x.requester.name } : x.requester.kind === "Agent" ? { kind: "agent", name: x.requester.name } : { kind: "operator", name: "Operator" },
      actions: [act("yes", "Approve", "approveChange", name, { revision: x.revision ?? "" }), act("no", "Decline", "rejectChange", name)],
    });
  }
  if (!c.sample && !c.quiet) out.push(...inApps());
  if (role !== "admin") return out;
  if (!c.requests.length && !c.sample) c.requests = requests(c, Date.now());
  for (const r of c.requests.filter((x) => x.waits)) {
    const id = { id: r.id };
    out.push({
      id: `request:${r.id}`, kind: "request", title: r.title, why: r.people.length > 1 ? `${r.people.length} people ask for it` : r.people[0]?.what, at: r.people[0]?.at ?? r.changedAt, by: { kind: "person", name: r.people[0]?.username ?? "" }, open: { operation: "getRequest", params: id },
      actions: [act("yes", "Yes", "decideRequest", id, { outcome: "yes" }, ["revision"]), act("no", "No", "decideRequest", id, { outcome: "no" })],
    });
  }
  for (const t of c.tasks) {
    const name = { name: t.name }, open = { operation: "getTask", params: name }, by = { kind: "agent" as const, name: agentName(t) ?? "An agent" }, app = t.app || undefined;
    const line = (t.answer?.summary || t.result || "").split("\n")[0]!, says = line.length > 200 ? `${line.slice(0, 200).trim()}\u2026` : line;
    const ended = t.phase === "Succeeded" || t.phase === "Failed" || t.phase === "WaitingForInput";
    if (t.proposal && !t.proposal.sent && !t.proposal.ended && ended) {
      const p = t.proposal;
      out.push({
        id: `proposal:${t.name}:${p.step}`, kind: "proposal", app, ...proposes(p), why: says, by, at: p.at, open,
        actions: [act("yes", "Approve", "approveProposal", name, { step: p.step }, p.credentials.length ? ["credentials"] : undefined), act("no", "Decline", "replyTask", name, { text: "Rejected.", proposal: p.step })],
      });
    } else if ((!t.proposal || t.proposal.ended) && t.phase === "WaitingForInput" && !t.parent) {
      const at = t.finishedAt ?? t.createdAt;
      out.push({ id: `question:${t.name}:${Math.floor(Date.parse(at) / 1000)}`, kind: "question", title: says || "The agent asks you something", app, by, at, open, actions: [act("reply", "Reply", "replyTask", name, undefined, ["text"])] });
    }
    for (const r of t.rights.filter((x) => x.state === "open")) {
      const p = { ...name, id: String(r.id) };
      out.push({
        id: `right:${t.name}:${r.id}`, kind: "right", title: r.what, why: r.why, app: r.app || app, by, at: r.askedAt, open,
        actions: [act("task", "Yes, for this task", "answerRight", p, { answer: "task" }), act("always", "Yes, always", "answerRight", p, { answer: "always" }), act("no", "No", "answerRight", p, { answer: "no" })],
      });
    }
    for (const d of t.todos.filter((x) => x.state === "open")) {
      const p = { ...name, id: String(d.id) };
      out.push({ id: `todo:${t.name}:${d.id}`, kind: "todo", title: d.title, why: d.why, app, by, at: d.createdAt, open, actions: [act("done", "Done", "answerTodo", p, { outcome: "done" }), act("declined", "Will not do it", "answerTodo", p, { outcome: "declined" })] });
    }
  }
  for (const a of alerts.filter((x) => ["unsure", "cut", "left"].includes(x.state) && !c.sensor.allowed.some((y) => y.app === x.app && y.rules.includes(x.rule)))) {
    const p = { name: a.name };
    out.push({
      id: `alert:${a.name}`, kind: "alert", title: `${a.title}: ${a.text.short}`, why: `${a.state === "left" ? "The app was removed, and its data is still in the cell. " : ""}${a.text.why}`, app: a.app, by: { kind: "operator", name: "Sensor" }, at: a.lastAt ?? new Date().toISOString(), open: { operation: "getAlert", params: p },
      actions: [...(a.state === "cut" ? [] : [a.state === "left" ? act("delete", "Delete its data", "removeLeftover", { name: a.app }) : act("malicious", "Disconnect it", "decideAlert", p, { verdict: "malicious" })]), act("harmless", "It is harmless", "decideAlert", p, { verdict: "harmless" })],
    });
  }
  for (const h of held) {
    const p = { address: h.address ?? "" };
    out.push({
      id: `hold:${h.address}`, kind: "hold", title: `Mail from ${h.address} is held`, why: h.why, by: { kind: "operator", name: "Mail guard" }, at: h.at ?? new Date().toISOString(), open: { operation: "listMailSenders" },
      actions: [act("release", "Release, it was wanted", "releaseMailSender", p), act("lock", "Lock the mailbox", "lockMailSender", p)],
    });
  }
  if (!c.sample && !c.quiet) for (const b of breaches().breaches.filter((x) => x.advice.do !== "nothing")) {
    out.push({
      id: `breach:${b.id}`, kind: "breach", title: b.advice.title, why: b.what, by: b.by ? { kind: "person", name: b.by } : { kind: "operator", name: "Operator" }, at: b.knownAt, ...(b.state === "open" && { due: b.dueAt }), open: { operation: "listBreaches" },
      actions: b.advice.do === "close" ? [act("close", "Close it", "updateBreach", { id: b.id }, { state: "notNeeded" })] : [],
    });
  }
  const broke = c.tasks.filter((t) => t.waits?.reason === "budget"), money = c.modelsBudget;
  if (broke.length || money.spent.reached) {
    const more = `${money.spent.enough} ${money.currency}`;
    out.push({
      id: `budget:2026-12:all/:${money.monthly}`, kind: "budget", title: "The AI budget for this month is used up",
      means: broke.length
        ? `Lea Vogt waits for an answer, and ${broke.length} jobs of the agents wait. With more money this goes on at once, otherwise at the start of next month. Your apps, backups and updates keep running.`
        : "The agents answer nobody and repair nothing, and your apps get no answers from AI. With more money this goes on at once, otherwise at the start of next month. Your apps, backups and updates keep running.",
      by: { kind: "operator", name: "Operator" }, at: broke[0]?.waits?.since ?? new Date(Date.now() - 3 * 3600_000).toISOString(), open: { operation: "getModelsBudget" }, actions: [act("yes", `Raise it to ${more} a month`, "setModelsBudget", {}, { monthly: money.spent.enough })],
    });
  }
  if (!c.quiet && !c.models.providers.length && c.users.some((u) => u.username === "lea"))
    out.push({
      id: "ai:ask-lea", kind: "ai", title: "Your agents need an AI to answer", means: "Lea Vogt waits for an answer. Once an AI is connected, the agents answer by themselves.",
      by: { kind: "operator", name: "Operator" }, at: new Date(Date.now() - 20 * 60_000).toISOString(), open: { operation: "getModels" },
      actions: [{ answer: "yes", label: "Connect an AI", operation: "setModels", input: ["provider", "apiKey"] }],
    });
  const own = c.mail.ownServer;
  if (own?.pausedSince) {
    out.push({
      id: "mail-pause", kind: "pause", title: "Mail from outside waits at its senders",
      why: `Since the final export this cell answers other mail servers "try again later", so no mail stays behind here. They deliver to the new server once ${own.domain} points there. If you stay, take mail again: what waits then comes here. Senders give up after a few days.`,
      by: { kind: "operator", name: "Move" }, at: own.pausedSince, open: { operation: "getMail" }, actions: [act("release", "Take mail again", "takeMailAgain", {})],
    });
  }
  return out.sort((x, y) => when(x) - when(y) || y.at.localeCompare(x.at));
}

const when = (i: Item) => (i.kind === "alert" || i.kind === "attack" || i.kind === "breach" || i.priority === 1 ? 0 : (i.priority ?? 5) > 5 ? 2 : 1);

// What two of the apps say waits in them (E-1210); an answer given is gone.
const settled = new Set<string>();
function inApps(): Item[] {
  const at = (h: number) => new Date(Date.now() - h * 3600_000).toISOString();
  const does = (label: string, name: string, tool: string, id: number): Action => ({ answer: "do", label, operation: "callAppTool", params: { name, tool }, body: { arguments: { id } } });
  const it = (app: string, appTitle: string, uid: string, title: string, why: string, h: number, more: Partial<Item> = {}): Item => ({ id: `app:${app}:${uid.replace("/", "")}`, kind: "app", app, appTitle, uid, title, why, priority: 5, by: { kind: "app", name: appTitle }, at: at(h), url: `https://${app}.example-apps.com/to/${uid}`, actions: [], ...more });
  return [
    it("erp", "Eigen ERP", "proposal/12", "Send invoice 2026-0031 of 1,240 euros to Berger Carpentry", "The job was finished yesterday. Without a yes it does not go out.", 3, { due: new Date(Date.now() + 26 * 3600_000).toISOString(), actions: [does("Send it", "erp", "acceptProposal", 12), does("Do not send", "erp", "declineProposal", 12)] }),
    it("service", "Eigen Service", "request/1001", "Answer Mr Sommer about the scratched counter", "No answer is written yet.", 20, { priority: 7 }),
  ].filter((i) => !settled.has(i.id));
}

/** The answer to a call about the inbox, or undefined when it is none of these. */
export function inbox(c: Cell, role: string, held: () => S["HeldSender"][], refuse: (status: number, text: string) => Error, method: string, parts: (string | undefined)[], body: Record<string, unknown>, alerts: S["Alert"][]): { answer: unknown } | undefined {
  const [a, b, d, e, f] = parts;
  const all = (): S["Inbox"] => {
    const items = waiting(c, role, held(), alerts), off = (i: Item) => (later.get(i.id) ?? "") > new Date().toISOString();
    const now = items.filter((i) => !off(i));
    return { count: now.length, items: now, later: items.filter(off).map((i) => ({ ...i, later: later.get(i.id)! })), unreached: c.sample || c.quiet ? [] : [{ app: "crm", title: "Eigen CRM" }] };
  };
  if (a === "inbox" && method === "GET" && !b) return { answer: all() };
  if (a === "apps" && d === "tools" && method === "POST" && b === "erp") {
    settled.add("app:erp:proposal12");
    return { answer: { content: [{ type: "text", text: "Sent." }] } };
  }
  if (a === "inbox" && method === "POST" && b === "snooze") {
    const v = all(), id = String(body.item ?? "");
    if (![...v.items, ...v.later].some((i) => i.id === id)) throw refuse(404, `nothing waits for you as "${id}": listInbox names what does`);
    if (typeof body.until === "string") later.set(id, body.until);
    else later.delete(id);
    return { answer: all() };
  }
  if (a === "tasks" && method === "POST" && (d === "rights" || (d === "todos" && f === "answer"))) {
    const t = c.tasks.find((x) => x.name === b);
    if (!t) throw refuse(404, `There is no task ${b}.`);
    if (d === "rights") {
      const r = t.rights.find((x) => String(x.id) === e);
      if (!r) throw refuse(404, `task ${b} asks for no right ${e}`);
      r.state = body.answer === "no" ? "refused" : body.answer === "always" ? "always" : "task";
    } else {
      const x = t.todos.find((y) => String(y.id) === e);
      if (!x) throw refuse(404, `task ${b} has no to-do ${e}`);
      x.state = body.outcome === "done" ? "done" : "declined";
    }
    if (t.phase === "WaitingForInput" || t.phase === "Succeeded") Object.assign(t, { phase: "Running", finishedAt: null });
    return { answer: t };
  }
  return undefined;
}
