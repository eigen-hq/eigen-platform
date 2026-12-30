// `npm run mock`: the console without a cell. A Vite plugin answers the
// platform API (/v0/*) from the made-up cell in data.ts and signs the page in
// with a token that is no token, so design work needs no cluster. Reads are
// complete; of the writes only an install from the catalog, a decision on a change, starting or stopping
// a task, the steps of a deploy, signing out assistants, sharing knowledge,
// the mailboxes, outside agents and tools, a new backup target and its
// retention, an export and a move into the cell, and the files sent with a
// task or a reply are played, in memory.
// Every other write says so.
import { german } from "./german.ts";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import type { IncomingMessage, ServerResponse } from "node:http";
import { isIPv6 } from "node:net";
import type { Plugin } from "vite";
import { bytes, storedBody, trimSpace } from "../src/lib/text.ts";
import { roomOf } from "../src/lib/room.ts";
import { cell, disk, knowledgeStates, mockDigest, reach, searchModel, usage, type Cell } from "./data.ts";
import { officeFile, officeTree } from "./office.ts";
import { asked, jobs, map, say, unsaid } from "./capabilities.ts";
import { computers, leaveComputers, returnComputers } from "./devices.ts";
import { shelf } from "./people.ts";
import { boundary } from "./boundary.ts";
import { elsewhere } from "./elsewhere.ts";
import { wiring } from "./wiring.ts";
import { guide } from "./guide.ts";
import { adapt, adaptation, adaptedOf, again, forgetAccess, gitAccess, keep, original, ran } from "./adapted.ts";
import { knowledge, ties, type Known } from "./knowledge.ts";
import { requests, withInstead } from "./requests.ts";
import { endPlan, moves, movePlan, outPlan, savedPage, startMove, stopMove, tellMove } from "./moveout.ts";
import { switchover } from "./switchover.ts";
import { identity, soul } from "./soul.ts";
import { ai, awayAI, brokeAI, paidAgain } from "./ai.ts";
import { doors, underAttack } from "./app.ts";
import { askBudget, book, bookings, endBudget, joins, machines } from "./care.ts";
import { vulnDatabase, vulnLimits } from "./vulns.ts";
import { inbox } from "./inbox.ts";
import { evidence, evidenceZip } from "./evidence.ts";
import { breaches, changeBreach, tellBreach } from "./breaches.ts";
import { processing, said as saidProcessing } from "./processing.ts";
import { handoff } from "./finish.ts";
import { leads, ownNames, protection, reach as edge, took, zonesOf } from "./reach.ts";
import { planOf } from "./plan.ts";
import { dutyView, endDuty, onDuty, ready, withoutModel } from "./duty.ts";
import { memoryOf, stepWaits, ways, weigh, wishOf } from "./room.ts";
import { changeSetup, newCell, setupView } from "./setup.ts";
import { after, mockState, shaped } from "./state.ts";
import { play } from "./talk.ts";
import knownTools from "../../internal/api/mytools.json" with { type: "json" };
import { headline } from "../src/lib/change.ts";
import type { components } from "../src/lib/api/schema";

type S = components["schemas"];

// MOCK_HOSTED=1 shows a cell somebody hosts for its company (E-473).
// MOCK_NEW=1, host or admin shows a cell right after its install (E-652, setup.ts).
// MOCK_DUTY=none, on or late shows a cell without a model of its own (E-893, duty.ts).
// MOCK_MODELS=away, limit, refused, credit or unknown shows an AI provider that does not answer, or refuses (E-1055, ai.ts).
// MOCK_FOUND=microsoft or google shows a company whose mail is there today (E-960, switchover.ts).
// MOCK_ENDED=account-closed, account-locked or guest-closed ends the account 15 seconds after the page opened (internal/api/signedout.go).
// MOCK_ROLE=viewer, manager, auditor, none (a person without a console role) or guest (someone from outside, E-939) signs in as such.
const people = { admin: { username: "anna", groups: ["cell-admins", "engineering"] }, viewer: { username: "paul", groups: ["cell-viewers"] }, manager: { username: "jonas", groups: ["cell-managers", "engineering"] }, auditor: { username: "ida", groups: ["cell-auditors"] }, none: { username: "lea", groups: ["finance"] }, guest: { username: "carla.neumann", groups: ["cell-guests"] } };
const role = (["viewer", "manager", "auditor", "none"] as const).find((r) => r === process.env.MOCK_ROLE) ?? (process.env.MOCK_ROLE === "guest" ? "none" : "admin");
const guest = process.env.MOCK_ROLE === "guest";
const me = { ...people[guest ? "guest" : role], role, ...(process.env.MOCK_NEW === "admin" ? { username: "admin" } : {}) };

// Who decides a change (the API's mayDecide): an admin each, a manager those of apps open only to
// their departments, nobody else. Who does not decide one reads no patch of
// it, an auditor aside.
const decides = (c: Cell, x: Change): Change => {
  const groups = c.apps.find((a) => a.name === x.app)?.groups ?? [];
  return role === "admin" || (role === "manager" && groups.length > 0 && groups.every((g) => me.groups.includes(g))) ? x : { ...x, mayDecide: false, ...(role === "auditor" ? {} : { patch: null }) };
};

// The token the console's login would have stored, with the person's name. It
// expires never, so the client does not log in.
const idToken = `mock.${Buffer.from(JSON.stringify({ name: cell(Date.now(), "").users.find((u) => u.username === me.username)?.name })).toString("base64url")}.mock`;
const signedIn = `sessionStorage.setItem("cell.tokens", JSON.stringify({ access: "mock", idToken: "${idToken}", expires: 8.64e15 }));`;

// What the API refuses of a device in the company's network (E-419), in
// its words, for the addresses people try most.
// A size as the API reads it (cell.ParseSize): "8 GB" or "8Gi" is 8Gi; null when it is none.
// How often the agent looks after everything (E-891): the next morning at six, a Monday or the first.
function roundsView(c: Cell): S["Rounds"] {
  const rounds = c.tasks.filter((t) => t.kind === "round").sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  // What an answer to it set off is no round (E-1039).
  const under = rounds.find((t) => !t.letter && (t.phase === "Running" || t.phase === "Pending")), last = rounds.find((t) => t.letter ?? t.answer);
  const letter = last && (last.letter ?? { at: last.finishedAt!, answer: last.answer!, taken: [] });
  const next = new Date();
  next.setHours(6, 0, 0, 0);
  do next.setDate(next.getDate() + 1);
  while ((c.roundsEvery === "week" && next.getDay() !== 1) || (c.roundsEvery === "month" && next.getDate() !== 1));
  return {
    every: c.roundsEvery,
    ...(c.roundsEvery === "off" ? { why: "The rounds are off." } : c.models.providers.length ? { next: next.toISOString() } : { why: "No AI is connected yet, so nobody can make a round." }),
    ...(under && { running: under.name }),
    ...(last && letter && { letter: { task: last.name, at: letter.at, summary: letter.answer.summary.replace(/\*\*/g, ""), recommends: (letter.answer.options?.length ?? 0) - letter.taken.length } }),
  };
}

function sized(q: string): string | null {
  const t = q.trim();
  const w = /^(\d+(?:\.\d+)?)\s*([kmgt])i?b$/i.exec(t);
  const v = w ? `${w[1]}${w[2]!.toUpperCase()}i` : t;
  return /^(\d+(?:\.\d+)?)([KMGT]i?)?$/.test(v) && Number.parseFloat(v) > 0 ? v : null;
}

function officeClosed(patch: unknown, machines: string[]): string {
  const needs = (patch as { needs?: { outbound?: { address?: string }[] } } | null)?.needs;
  for (const { address: a } of needs?.outbound ?? []) {
    if (!a) continue;
    // The mock cell's machines have IPv6 (E-432, E-435).
    if (a.includes(":")) {
      const [ip = "", bits] = a.split("/");
      if (/^::ffff:/.test(ip)) return `${a} is an IPv4 address written as IPv6: write it as ${ip.slice(7)}`;
      if (/^fe[89ab]/.test(ip) || /^fd(00:ec2|20:ce):/.test(ip)) return `${a} is link-local, or where a cloud machine hands out its keys (169.254.169.254, fd00:ec2::254, fd20:ce::254): it stays closed`;
      if (ip === "::1") return `${a} is the app's own container (loopback), never another device`;
      if (!/^(f[cd]|[23])/.test(ip) || /^(2001:0?:|2002:)/.test(ip)) return `${a} is no device's address (multicast, a tunnel or a reserved range): give the address the device has in your network`;
      if (bits !== undefined && Number(bits) < 48) return `${a} is more than one company's site: name a range of /48 or narrower, such as the office network's /64`;
      if (/^fd4[234]:/.test(ip)) return `${a} is the cell's own network, where its apps and services run: an app reaches them only through what its manifest needs`;
      if (machines.includes(ip)) return `${a} is one of the cell's own machines: an app never reaches them`;
      // The mock's machines sit in 2001:db8:1::/64.
      if (bits !== undefined && Number(bits) >= 64 && ip.startsWith("2001:db8:1::")) return `${a} is the network of the cell's own machines: name its devices one by one instead`;
      continue;
    }
    // A device's name (E-424): the mock's DNS knows names under office.lan.
    if (/[a-z]/.test(a.split(".").at(-1) ?? "")) {
      if (a.endsWith(".local")) return `${a} does not resolve in the cell: names ending in .local come from the devices themselves, and the cell does not hear them; give the device's address, or the name your router gives it`;
      if (!a.endsWith(".office.lan")) return `${a} does not resolve in the cell's DNS: give the device's address, or check its name with whoever runs your network`;
      continue;
    }
    if (a.startsWith("169.254.")) return `${a} is link-local, where a cloud machine hands out its keys (169.254.169.254): it stays closed`;
    if (a.startsWith("127.")) return `${a} is the app's own container (loopback), never another device`;
    if (/^10\.4[23]\./.test(a)) return `${a} is the cell's own network, where its apps and services run: an app reaches them only through what its manifest needs`;
    if (machines.includes(a)) return `${a} is one of the cell's own machines: an app never reaches them`;
    if (!/^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(a)) return `${a} is not in a company's own network (10.x, 172.16 to 172.31, 192.168.x): for a server on the internet, leave the address out and name only the port`;
  }
  return "";
}

export class Refused extends Error {
  readonly status: number;
  // The rest of the failure (E-519): code, detail, next, evidence, raw.
  readonly parts: Partial<S["Error"]>;
  constructor(status: number, message: string, parts: Refused["parts"] = {}) {
    // In one line, as the API's errorf takes it: what | why | what to do | raw: ...
    const [what = "", ...rest] = message.split(" | ");
    super(what);
    this.status = status;
    const raw = rest.find((p) => p.startsWith("raw: "))?.slice(5);
    const [detail, ...next] = rest.filter((p) => !p.startsWith("raw: "));
    const steps = next.map((p) => {
      const m = p.match(/^(.*) \((?:([a-z][A-Za-z]+)|(https:\/\/[^ ()]+))\)$/);
      return m ? { text: `${m[1]}.`, ...(m[2] ? { operation: m[2] } : { link: m[3] }) } : { text: p };
    });
    this.parts = { ...(detail && { detail }), ...(steps.length && { next: steps }), ...(raw && { raw }), ...parts };
  }
}

// aiSaysNo is how an AI provider refuses (internal/api/aiprovider.go): the key says how it goes ("wrong", "empty" for no
// credit, "narrow" for too few rights, "closed" for a model, "down", "busy"). Its list comes for the ones without credit too.
function aiSaysNo(baseUrl = "https://api.anthropic.com", key: string, model = "") {
  const host = new URL(baseUrl).host;
  const known = ({ "api.anthropic.com": "Anthropic", "api.openai.com": "OpenAI" } as Record<string, string>)[host];
  const name = known ?? "The AI provider", there = `${known ?? "the provider"} (getStepElsewhere)`;
  const no = (status: number, code: string, says: string) => new Refused(status, says, { code: `ai-${code}` });
  if (key === "wrong") throw no(400, "key", `${name} does not take this key | Often a part is missing at the start or the end, or the key was deleted there. Nothing was saved. | Make a new key at ${there} | Or copy the one you have once more, all of it. | raw: ${host} refused the key (401)`);
  if (key === "narrow") throw no(400, "rights", `This key has too few rights | ${name} knows it, but it may not list the models or ask them. Nothing was saved. | Make a key with all rights at ${there} | raw: ${host} answered 403 (missing_scope)`);
  if (key === "down") throw no(502, "down", `${name} does not answer right now | The trouble is on their side or on the way there. Your key is not the reason, and nothing was saved. | Try again in a few minutes. | raw: ${host} answered 503`);
  if (key === "busy" && !model) throw no(502, "busy", `${name} has too much to do right now | Your key is not the reason. Nothing was saved. | Try again in a minute. | raw: ${host} answered 429 (rate_limit_exceeded)`);
  if (key === "empty" && model) throw no(400, "credit", `Your account at ${known ?? "the provider"} has no credit | The key is right, but nobody answers there without credit. A spending limit you set there does the same once it is reached. Nothing was saved. | Add credit at ${there} | It can take a few minutes until the credit counts. Then try again. | raw: ${host} answered 429 (insufficient_quota)`);
  if (key === "closed" && /opus|sol/.test(model)) throw no(400, "model", `${name} does not answer with ${model} | The key is right. Your account there cannot use this model, or it ended. Nothing was saved. | Choose another model (askOfferedModels) | raw: ${host} answered 404 (model_not_found)`);
}

// nameFree refuses a name an app has, or another install is setting up (internal/api/deploys_start.go, nameTaken and nameInUse).
function nameFree(c: Cell, name: string, self: string) {
  if (c.apps.some((a) => a.name === name))
    throw new Refused(409, `App "${name}" is already installed`, { code: "name-taken", detail: "The name is the app's address, so each app needs its own.", next: [{ text: `Give this one another name, such as ${name}-2.` }], evidence: `/v0/apps/${name}` });
  const other = c.deploys.find((x) => x.name !== self && x.start?.name === name && !["Ready", "Failed", "Cancelled"].includes(x.stage));
  if (other)
    throw new Refused(409, `Another install is setting up ${name} right now`, { code: "name-taken", detail: "The name is the app's address, so two apps cannot share it.", next: [{ text: "Look at the other install and wait until it ends, or stop it." }, { text: "Or give this one another name." }], evidence: `/v0/deploys/${other.name}` });
}

// The code of a failure without one of its own, as the API gives it.
const ENDS: Record<string, string> = {
  "account-closed": "Your account here is closed | The apps of Example GmbH no longer open for you. | If that is a mistake, ask Bea Brandt or Jonas Klein, who can open it again until 14 January 2027.",
  "account-locked": "Your account is locked for now | Nothing opens until it is unlocked. Nothing of yours is deleted. | Ask Bea Brandt or Jonas Klein to unlock it.",
  "guest-closed": "Your time as a guest here is over | The apps of Example GmbH you were let in to no longer open for you. | If you still need them, ask Anna Weber, who invited you and can let you in again.",
};
let opened = 0;
const codes: Record<number, string> = { 400: "invalid", 401: "signed-out", 403: "forbidden", 404: "not-found", 409: "conflict", 413: "too-large", 415: "unsupported-media-type", 429: "rate-limited", 500: "internal", 502: "upstream", 503: "unavailable" };

// scanner brings the malware scanner into a phase, as the operator tells it.
function scanner(s: S["MalwareScanner"], phase: string) {
  Object.assign(s, { free: undefined, machine: undefined, why: undefined, error: undefined, old: false, checking: ["on", "old", "down"].includes(phase), phase: phase === "old" ? "on" : phase });
  if (phase === "idle") Object.assign(s, { apps: [], mail: false });
  if (phase === "noRoom") Object.assign(s, { free: 620 * 1024 ** 2, machine: "m1", why: "no machine has that much left" });
  if (phase === "starting") s.why = "it downloads its signatures, which takes a few minutes the first time";
  if (phase === "down") s.why = "it ran out of memory and starts again";
  if (phase === "old") Object.assign(s, { old: true, signaturesAt: new Date(Date.now() - 6 * 86400_000).toISOString(), error: "Can't download daily.cvd from https://database.clamav.net/daily.cvd" });
}

// The extras (E-700). MOCK_EXTRAS=tight is a small server: voice input
// would squeeze in, and reading aloud finds no room at all.
const GB = 1024 ** 3;
const extras: S["Extra"][] = (["voice-input", "read-aloud"] as const).map((name) => ({
  ...(process.env.MOCK_NEW ? { name, mode: "off" as const, phase: "off" as const } : { name, mode: "auto" as const, phase: "on" as const, chosen: true }),
  apps: [], need: name === "voice-input" ? GB : GB / 4,
  ...(process.env.MOCK_EXTRAS === "tight" ? { phase: "noRoom" as const, machine: "m1", free: name === "voice-input" ? 1.1 * GB : 0.1 * GB, why: "" } : {}),
}));
/** The cell's own mail server starts with its first use (E-797), here in twelve seconds. */
let mailUp = 0;
function startMail(c: Cell): void {
  const own = c.mail.ownServer;
  if (!own?.asleep) return;
  const room = weigh(c, { services: ["mail"] }), fit = room.wishes[0]!;
  if (fit.fits === "no") throw new Refused(409, "There is no room for the mail server yet", { code: "no-room", detail: `${fit.why} Nothing was changed.`, ways: room.ways, next: room.ways.map((w) => ({ text: `${w.text}.`, operation: w.operation })) });
  mailUp ||= Date.now() + 12_000;
  if (Date.now() < mailUp) throw new Refused(503, "The mail server is starting", { code: "mail-starts", detail: "It runs only once somebody needs it. The first start takes up to five minutes, later ones less than one.", next: [{ text: "Try again in a minute." }] });
  c.mail = { ...c.mail, ownServer: { ...own, asleep: undefined } };
}
const listExtras = (c: Cell): S["Extra"][] => {
  const q = c.quarantine.scanner;
  return [{ name: "malware-scan", mode: q.mode, phase: q.phase, apps: q.apps, need: q.need, free: q.free, machine: q.machine, why: q.why }, ...extras];
};

let state: Cell | undefined;
// When an admin first asked what changed since a backup (E-570).
// Whose sign-ins were ended here.
const signedOut = new Set<string>();
const mineOver = new Set<string>();
function mySessions(): S["MySession"][] {
  const at = (h: number) => new Date(Date.now() - h * 36e5).toISOString();
  const all: S["MySession"][] = [
    { id: "here", here: true, browser: "Firefox", system: "Linux", address: "203.0.113.24", started: at(3), lastSeen: at(0), stays: false, console: true, start: false, terminal: false, apps: ["nextcloud"] },
    { id: "phone", here: false, browser: "Safari", system: "iPhone", address: "198.51.100.7", started: at(200), lastSeen: at(2), stays: true, console: false, start: true, terminal: false, apps: [] },
    { id: "terminal", here: false, address: "203.0.113.24", started: at(50), lastSeen: at(1), stays: false, console: false, start: false, terminal: true, apps: [] },
    { id: "other", here: false, address: "192.0.2.80", started: at(30), lastSeen: at(28), stays: false, console: false, start: false, terminal: false, apps: ["nextcloud"] },
  ];
  return all.filter((s) => !mineOver.has(s.id));
}
const lookedAt = new Map<string, number>();
/** Made-up files that changed in an app since a night: a few documents in a shared folder, one deleted. */
function changedFiles(app: string): S["BackupChanges"]["files"] {
  const f = (rel: string, change: "changed" | "deleted") => ({ path: `data/${rel}`, shown: `/var/lib/${app}/${rel}`, change });
  return [
    f("Offers/Offer-Miller [final].docx", "changed"),
    f("Offers/Price list 2027.xlsx", "changed"),
    f("Scans/Invoice-112.pdf", "deleted"),
    f("Scans/Invoice-113.pdf", "deleted"),
    f("Team/Handbook.md", "changed"),
    f("logo.svg", "changed"),
  ];
}
// Assistants signed in with the person's account (E-430): none at first;
// two show a little after the console first asks, as when the person
// follows the steps on the Assistant page.
type Signed = { id: string; name: string; since: string; lastUsed?: string };
let assistants: Signed[] = [];
let connecting: ReturnType<typeof setTimeout> | undefined;
// An assistant signs in while someone follows its steps, on a page that
// reads again within seconds: Overview alone still shows none.
let lastRead = 0;
// The person's own assistant in the cell (E-502): off at first; switching
// it on goes through a made-up sign-in back to its page, then it starts
// and runs a few seconds later. Everyone's list holds three more.
type Own = S["MyAssistant"];
const ownSettings: S["AssistantSettings"] = { off: false, limit: 30, quietFrom: "20:00", quietTo: "07:00" };
const ownOff = (): Own => ({ state: "off", paused: false, limit: ownSettings.limit, maxLimit: ownSettings.limit, spent: 0, reached: false, currency: "USD", quietFrom: ownSettings.quietFrom, quietTo: ownSettings.quietTo, timeZone: "Europe/Berlin", software: "Hermes Agent 1.0.2", memory: "608 MB", changing: false, page: "http://localhost:5210/assistant" });
let own: Own = ownOff();
let ownLimit: number | undefined;
let ownName = "Mika";
const others = [
  { person: "jonas", name: "Jonas Keller", app: "assistant-jonas", state: "running" as const, since: new Date(Date.now() - 9 * 86_400_000).toISOString(), spent: 3.12 },
  { person: "mira", name: "Mira Schulz", app: "assistant-mira", state: "paused" as const, since: new Date(Date.now() - 20 * 86_400_000).toISOString(), spent: 0.48 },
  { person: "lea", name: "Lea Hoffmann", app: "assistant-lea", state: "running" as const, since: new Date(Date.now() - 2 * 86_400_000).toISOString(), spent: 5 },
];
const ownOn = () => own.state !== "off";
/** Whether mail reaches them: at an address or in a mailbox (E-953). */
const readsMail = () => !state || !!state.users.find((u) => u.username === me.username)?.email || state.mailboxes.mailboxes.some((m) => m.name === me.username);
function ownView(): Own {
  const reads = readsMail();
  if (own.state === "off") {
    if (ownSettings.off || reads) return { ...ownOff(), unavailable: ownSettings.off ? "An admin switched assistants off for this cell." : undefined };
    return { ...ownOff(), unavailable: "It talks to you by mail, and I do not know yet where you read yours. Tell me, then switch it on.", needsAddress: true };
  }
  const limit = Math.min(ownLimit ?? ownSettings.limit, ownSettings.limit);
  const state = own.state === "removing" ? own.state : ownSettings.off ? "stopped" : own.paused ? "paused" : !reads ? "noAddress" : own.state === "stopped" || own.state === "paused" ? "running" : own.state;
  const why = { stopped: "An admin switched assistants off for this cell. Its memory stays; it starts again when they switch them on.", paused: "It does nothing and answers no mail until you start it again. Its memory stays.", noAddress: "It talks to you by mail, and I do not know where you read yours. Tell me, and it is back within a minute or two. Its memory stays.", starting: "It starts, which takes a few minutes the first time. It writes you as soon as it runs.", removing: "It is being removed with its memory.", waiting: "It needs 896 MB of memory, and no machine has more than 200 MB free. It starts by itself once there is room. An admin can make room under Machines." } as Record<string, string>;
  return { ...own, state, why: why[state], needsAddress: state === "noAddress" || undefined, limit, maxLimit: ownSettings.limit, reached: own.spent >= limit };
}
// What their assistant does by itself, remembers and has as files (E-1615).
let routines: S["Routine"][] = [
  { id: "r1", name: "Morning brief", task: "Write your person their morning brief.", schedule: "0 7 * * 1-5", paused: false, last: new Date(Date.now() - 6 * 3_600_000).toISOString() },
  { id: "r3", name: "Through the day", task: "Look at what came for your person.", schedule: "0 11,14 * * 1-5", paused: false },
  { id: "r2", name: "Weekly review", task: "Write your person their weekly review.", schedule: "0 15 * * 5", paused: false, failed: true, why: "It got stuck twice. Start it again." },
  { id: "r4", name: "Unpaid invoices", task: "List the invoices nobody paid and draft a reminder for each.", schedule: "0 9 1 * *", paused: true },
];
let ownNotes: S["AssistantNote"][] = [
  { id: "n1", about: "person", text: "Writes to customers formally, to colleagues by first name." },
  { id: "n2", about: "person", text: "Keeps Friday afternoons free of meetings." },
  { id: "n3", about: "work", text: "Weber pays within 30 days, never sooner. Nora Lind decides there." },
  { id: "n4", about: "work", text: "Offers go out as a PDF with the delivery date on the first page." },
];
let ownFiles: S["AssistantFile"][] = [
  { name: "Offer Weber.pdf", size: 184_320, at: new Date(Date.now() - 2 * 3_600_000).toISOString() },
  { name: "Suppliers compared.xlsx", size: 38_400, at: new Date(Date.now() - 26 * 3_600_000).toISOString() },
];
let noteId = 9;
let ownSkills = [
  { name: "weekly-numbers-weber", about: "Every Friday, the numbers of the week for Weber as a table", at: new Date(Date.now() - 3 * 864e5).toISOString(), text: "# Weekly numbers\n\n1. Take the paid invoices of the week from the accounting app.\n2. Put them into a table: customer, amount, paid on.\n3. Leave the mail to Weber in the drafts.\n\n**Never** send it without a yes." },
  { name: "offers", about: "Offers as a PDF, with our prices and 14 days to answer", at: new Date(Date.now() - 9 * 864e5).toISOString(), text: "Take the last offer to the same customer as the model." },
];
function deskAnswer(method: string, d: string, e: string | undefined, f: string | undefined, body: Record<string, unknown>, name: string | null): unknown {
  const gone = () => new Refused(404, "It does not do this any more | It was taken out in the meantime. | Look at what it does by itself now (listRoutines)");
  if (d === "notes") {
    const text = String(body?.text ?? "");
    if (method === "POST") ownNotes = [...ownNotes, { id: `n${++noteId}`, about: (body.about as "person") ?? "person", text }];
    if (method === "PATCH") ownNotes = ownNotes.map((n) => (n.id === e ? { ...n, id: `n${++noteId}`, text } : n));
    if (method === "DELETE") ownNotes = ownNotes.filter((n) => n.id !== e);
    return ownNotes;
  }
  if (d === "skills") return method === "DELETE" ? void (ownSkills = ownSkills.filter((k) => k.name !== e)) : ownSkills;
  if (d === "routines") {
    if (method === "GET") return routines;
    if (!routines.some((r) => r.id === e)) throw gone();
    if (method === "PATCH") return Object.assign(routines.find((r) => r.id === e)!, { paused: !!body.paused });
    if (method === "DELETE") routines = routines.filter((r) => r.id !== e);
    return undefined;
  }
  if (method === "POST") {
    const made = { name: name || "file", size: 20_480, at: new Date().toISOString() };
    ownFiles = [made, ...ownFiles];
    return made;
  }
  if (method === "DELETE") return void (ownFiles = ownFiles.filter((x) => x.name !== decodeURIComponent(e ?? "")));
  return e ? { file: e } : ownFiles;
}
function ownAnswer(method: string, d: string | undefined, body: Record<string, unknown>): unknown {
  if (method === "GET" && !d) return ownView();
  if (method === "POST" && !d) {
    if (ownSettings.off) throw new Refused(409, "An admin switched assistants off for this cell.");
    ownName = (body as { name?: string } | undefined)?.name?.trim() || "Mika";
    return { authorizeUrl: "/assistant?code=mock&state=mock" };
  }
  if (method === "POST" && d === "signin") {
    if (own.state === "off") own = { ...own, state: "starting", name: ownName, app: `assistant-${me.username}`, address: `assistant-${me.username}@${domain}`, since: new Date().toISOString(), spent: 0 };
    else own = { ...own, state: "starting" };
    // One called Waits finds no room.
    if (ownName === "Waits") own = { ...own, state: "waiting", address: undefined, since: undefined };
    setTimeout(() => own.state === "starting" && (own = { ...own, state: "running", spent: 0.37, update: "ready", backedUp: new Date(Date.now() - 9 * 36e5).toISOString() }), 8000);
    return ownView();
  }
  if (own.state === "off") throw new Refused(404, "you have no assistant");
  if (method === "PATCH" && !d) {
    const { name, paused, limit, quietFrom, quietTo } = body as { name?: string; paused?: boolean; limit?: number; quietFrom?: string; quietTo?: string };
    if (limit !== undefined && limit > ownSettings.limit) throw new Refused(400, `limit: at most ${ownSettings.limit}, as an admin allows`);
    if (limit !== undefined) ownLimit = limit;
    own = { ...own, name: name?.trim() || own.name, paused: paused ?? own.paused, quietFrom: quietFrom ?? own.quietFrom, quietTo: quietTo ?? own.quietTo };
    return ownView();
  }
  if (method === "POST" && d === "update") {
    own = { ...own, update: "running", changing: true };
    setTimeout(() => (own = { ...own, update: undefined, changing: false }), 8000);
    return ownView();
  }
  if (method === "DELETE" && !d) {
    own = { ...own, state: "removing" };
    setTimeout(() => ((own = ownOff()), (ownLimit = undefined)), 6000);
    return undefined;
  }
  throw new Refused(404, `No route ${method} /v0/me/assistant/${d}.`);
}
// Their tools outside the cell (E-1602): one press connects at once, by way of
// a made-up sign-in; Google and Slack wait for the company's registration.
const TOOLS = knownTools.tools as { name: string; title: string; for: S["ToolOffer"]["for"]; url: string; login?: string }[];
const makers: S["ToolLogin"][] = [
  { name: "google", title: "Google", page: "https://console.cloud.google.com/auth/overview/personal", done: false },
  { name: "slack", title: "Slack", page: "https://api.slack.com/apps?new_app=1", filled: true, done: false },
];
let myTools: S["MyTool"][] = [
  { name: "notion", title: "Notion", site: "mcp.notion.com", since: new Date(Date.now() - 6 * 864e5).toISOString(), state: "connected" },
  { name: "todoist", title: "Todoist", site: "ai.todoist.net", since: new Date(Date.now() - 31 * 864e5).toISOString(), state: "signedOut" },
];
const toolsView = (role: string): S["MyTools"] => ({
  tools: myTools,
  offers: TOOLS.filter((k) => !myTools.some((t) => t.name === k.name)).map(({ name, title, login, ...k }) => ({ name, title, for: k.for, ...(login && !makers.find((m) => m.name === login)!.done ? { login } : {}) })),
  ...(role === "admin" ? { logins: makers, back: `https://console.${domain}/assistant` } : {}),
});
function toolsAnswer(role: string, method: string, d: string | undefined, body: Record<string, unknown>): unknown {
  if (method === "GET" && !d) return toolsView(role);
  if (method === "POST" && !d) {
    if (body.address) {
      if (!String(body.address).includes("mcp")) throw new Refused(502, "This address is no tool for assistants | It answers, but not the way assistants need it (MCP). | Look for its MCP address in the tool's help.");
      // GitHub lets no program sign up by itself, so it takes a key; "wrong" is none.
      if (/github/.test(String(body.address))) {
        const site = new URL(String(body.address)).hostname;
        if (!body.key) throw new Refused(409, `${site} wants a key | It has no sign-in for assistants. A key from your account there does the same. | Make one in your account there, mostly under API keys or access tokens, and enter it under Your assistant. (connectMyTool)`, { code: "tool-wants-key" });
        if (body.key === "wrong") throw new Refused(409, `${site} does not take this key | It is not complete, has run out, or was withdrawn. | Copy it again from your account there, or make a new one.`);
        myTools = [...myTools, { name: site.replaceAll(".", "-"), title: site, site, since: new Date().toISOString(), state: "connected", key: true }];
        return toolsView(role);
      }
      return { authorizeUrl: `/assistant?code=mock&state=tool.${encodeURIComponent(String(body.address))}` };
    }
    return { authorizeUrl: `/assistant?code=mock&state=tool.${body.name}` };
  }
  if (method === "POST" && d === "signin") {
    const what = String(body.state).slice(5), known = TOOLS.find((k) => k.name === what);
    const site = known ? new URL(known.url).hostname : new URL(what).hostname;
    const t: S["MyTool"] = { name: known ? what : site.replaceAll(".", "-"), title: known ? known.title : site, site, since: new Date().toISOString(), state: "connected" };
    myTools = [...myTools.filter((x) => x.name !== t.name), t];
    return toolsView(role);
  }
  if (method === "DELETE" && d) {
    myTools = myTools.filter((t) => t.name !== d);
    return undefined;
  }
  throw new Refused(404, `No route ${method} /v0/me/tools/${d ?? ""}.`);
}
// A person's own apps and their assistant, as the removal step lists them.
function ownedBy(c: Cell, person: string): S["OwnedApp"][] {
  const apps: S["OwnedApp"][] = c.apps
    .filter((a) => a.owner === person)
    .map((a) => ({ name: a.name, title: a.title || a.name, image: (a.spec.source as { image?: { repository?: string } } | undefined)?.image?.repository }));
  const helper = others.find((o) => o.person === person);
  if (helper) apps.push({ name: helper.app, title: `${helper.name.split(" ")[0]}'s assistant`, image: "registry.cell-system/apps/hermes", assistant: true });
  return apps;
}

function everyone(quiet?: boolean): S["AssistantsOverview"] {
  const mine = own.state === "off" ? [] : [{ person: me.username, name: "Anna Weber", app: own.app!, state: ownView().state as S["AssistantsOverview"]["people"][number]["state"], since: own.since, spent: own.spent }];
  const people = [...mine, ...others].map((p) => {
    const limit = p.person === me.username ? Math.min(ownLimit ?? ownSettings.limit, ownSettings.limit) : ownSettings.limit;
    // In the design's quiet states nobody's assistant sits at its limit.
    const spent = quiet ? Math.min(p.spent, limit / 2) : p.spent;
    return { ...p, spent, state: ownSettings.off && p.state !== "removing" ? ("stopped" as const) : p.state, limit, reached: spent >= limit };
  });
  return { settings: { ...ownSettings }, currency: "USD", timeZone: "Europe/Berlin", people };
}

// The cell's domain, for the guide's addresses.
let domain = "localhost";
const streams = new Set<ServerResponse>();
const tell = (e: object) => streams.forEach((s) => s.write(`data: ${JSON.stringify(e)}\n\n`));

type Change = S["ChangeRequest"];
/** A change this person asks for, as it waits for a yes. */
const asks = (app: string, action: Change["action"], name: string, more: Partial<Change> = {}): Change => ({
  name, app, action, requester: { kind: "Human", name: me.username }, reason: "", risk: "low", patch: null, approval: { required: true, at: null }, phase: "WaitingForApproval", revision: "",
  createdAt: new Date().toISOString(), startedAt: null, finishedAt: null, checks: [], mayDecide: true, checkedFrom: null, platformApi: [],
  rollback: action === "update" ? { kind: "restore", loses: ["database", "volume:data"] } : { kind: "none" }, ...more,
});
/** Adds a change to the history, and tells the pages that look at it. */
const add = (c: Cell, ch: Change): Change => {
  c.changes.unshift(ch);
  tell({ type: "ADDED", kind: "ChangeRequest", name: ch.name, app: ch.app, phase: ch.phase });
  return ch;
};

// A task as the API shows it: its steps only when read alone (E-245).
// What ended long ago is in the lists only for those who go back to it (E-1057).
function listed<T extends { createdAt: string }>(all: T[], query: URLSearchParams): T[] {
  const before = query.get("before");
  const left = new Date(Date.now() - 30 * 864e5).toISOString();
  return before ? all.filter((x) => x.createdAt < before).sort((a, b) => b.createdAt.localeCompare(a.createdAt)).slice(0, 100) : all.filter((x) => x.createdAt >= left);
}

function taskView({ steps, ...t }: Cell["tasks"][number], alone = false) {
  // Their own conversation goes on without them (E-1211).
  const alive = alone && t.kind === "ask" && t.requester.name === me.username && (t.phase === "Running" || t.phase === "Pending");
  return { ...t, stepCount: steps.length, lastStep: steps.at(-1) ?? null, ...(alone ? { steps } : {}), ...(alive ? { goesOnUntil: new Date(Date.now() + 7 * 864e5).toISOString() } : {}) };
}

// What somebody's agent read for them alone, nobody else reads (E-892).
function between(t: ReturnType<typeof taskView>): ReturnType<typeof taskView> {
  if (!t.private || t.requester.name === me.username) return t;
  return { ...t, withheld: true, replyClosed: true, input: "", result: "", answer: null, reply: null, proposal: null, queued: [], todos: [], rights: [], stepCount: t.stepCount, lastStep: null, steps: t.steps && [] };
}

// What removing a group changes, as the API works it out (E-602): the apps
// that name it and who loses each, through the groups people stay in.
function removalOf(c: Cell, g: S["Group"]): S["GroupRemoval"] {
  const reachOf = (u: string, without: string) => c.groups.filter((x) => x.name !== without && x.members.includes(u)).flatMap((x) => [x.name, x.parent ?? ""]);
  const opens = (u: string, without: string, access: string[]) => reachOf(u, without).some((r) => access.includes(r));
  const apps = c.apps
    .filter((a) => !a.owner && a.groups.includes(g.name))
    .map((a) => {
      const left = a.groups.filter((x) => x !== g.name);
      return { app: a.name, title: a.title || a.name, effect: left.length ? ("narrows" as const) : ("admins" as const), lose: g.members.filter((m) => opens(m, "", a.groups) && !opens(m, g.name, left.length ? left : ["cell-admins"])) };
    });
  const tools = c.apps.flatMap((a) => (a.appTools ?? []).filter((t) => t.groups.includes(g.name)).map((t) => ({ app: a.name, title: a.title || a.name, uses: t.app, usesTitle: t.title, ends: t.groups.length === 1 })));
  return { name: g.name, kind: g.kind, ...(g.parent ? { parent: g.parent } : {}), members: [...g.members].sort(), teams: c.groups.filter((x) => x.parent === g.name).map((x) => x.name).sort(), apps, tools, rules: [] };
}

function find<T extends { name: string }>(list: T[], name: string, what: string): T {
  const hit = list.find((x) => x.name === name);
  if (!hit) throw new Refused(404, `There is no ${what} ${name}.`);
  return hit;
}

// What a person reads of the shared knowledge (E-147); the mock knows no
// team's department.
const readable = (e: Cell["context"][number]) => e.owner === me.username || e.readers.some((r) => r === "*" || r === `user:id-${me.username}` || (r.startsWith("group:") && me.groups.includes(r.slice(6))));
// A person reader is user:<account id>, here id-<username>, named in names;
// one whose account is gone is left out (E-161).
function asRead(e: Cell["context"][number], c: Cell) {
  const names: Record<string, string> = {};
  for (const u of c.users) names[`user:id-${u.username}`] = u.username;
  const readers = e.readers.filter((r) => !r.startsWith("user:") || names[r]);
  const named = Object.fromEntries(readers.filter((r) => names[r]).map((r) => [r, names[r]]));
  const owner = c.users.find((u) => u.username === e.owner);
  const called = Object.fromEntries(readers.flatMap((r) => {
    const name = r.startsWith("group:") ? c.groups.find((g) => g.name === r.slice(6))?.title : c.users.find((u) => u.username === names[r])?.name;
    return name ? [[r, name]] : [];
  }));
  const { refs: _, ...said } = e; // the API keeps them to itself (E-466)
  return { ...said, readers, ...(Object.keys(named).length ? { names: named } : {}), ...(owner ? { ownerName: owner.name } : {}), readerNames: called, mine: e.owner === me.username && !e.externalId };
}
// What people connected or took apart (E-467), by the pair's ids.
const said = new Map<string, string>();
const pair = (a: string, b: string) => [a, b].sort().join(" ");
// The links of what the person reads, each pair once for the graph; the
// reasons in the API's words for the entry they are read at.
function linksOf(c: Cell) {
  const seen = c.context.filter(readable);
  const all = ties(seen, domain).filter((t) => said.get(pair(t.from, t.to)) !== "");
  const ids = new Set(seen.map((e) => e.id));
  for (const [k, by] of said) {
    const [from = "", to = ""] = k.split(" ");
    if (by && ids.has(from) && ids.has(to)) all.push({ from, to, kind: "connected", key: by });
  }
  return { seen, all };
}
// What the mock takes for the same in other words: the words of one line.
const ABOUT = [
  "sick ill krank krankheit unwell absence doctor accident",
  "complaint complaints angry unhappy beschwerde reklamation returns",
  "vacation holiday holidays urlaub leave elternzeit",
  "freezing frost winter kalt cold",
  "lease rent miete mietvertrag landlord",
  "onboarding einarbeitung newcomer tour colleague",
  "approve genehmigen decides spend budget",
].map((l) => l.split(" "));
const about = (...texts: (string | undefined)[]) => {
  const words = texts.join(" ").toLowerCase().split(/[^\p{L}]+/u);
  return ABOUT.flatMap((line, i) => (line.some((w) => words.includes(w)) ? [i] : []));
};
// After a choice the model is fetched for 3 s and reads for 6 more.
const learned = (c: Cell) => c.knowledgeSearch.with !== "off" && Date.now() - c.knowledgeSearch.since > 3000;
function searchView(c: Cell): S["KnowledgeSearch"] {
  const { by, with: w, since } = c.knowledgeSearch;
  const read = Math.min(100, Math.max(0, Math.round((Date.now() - since - 3000) / 60)));
  const own = c.cellModels.find((m) => m.search);
  if (own && learned(c)) own.ready = 1;
  const free = (m: Cell["machineRoom"][number]) => (m.open ? m.memory - m.requested : 0);
  const best = c.machineRoom.reduce((a, b) => (free(b) > free(a) ? b : a));
  return {
    by,
    with: w,
    state: w === "off" ? "off" : !learned(c) ? "starting" : read < 100 ? "reading" : "on",
    read: w === "off" ? 0 : read,
    model: "bekko-embedding-v1-a25m",
    memory: 288 * 2 ** 20,
    free: free(best),
    machine: best.name,
    room: w !== "cell" && free(best) < 288 * 2 ** 20 ? `it needs 288 MB; the most a machine has free is ${Math.round(free(best) / 2 ** 20)} MB (${best.name})` : undefined,
    decide: w === "off" && !by,
    providers: c.models.providers.filter((p) => p.provider !== "cell").map((p) => {
      const has = p.provider === "anthropic" ? [] : c.embedders[p.name];
      const price = has?.[0]?.[1];
      return { name: p.name, host: new URL(p.baseUrl || "https://api.anthropic.com").host, has: !has ? "unknown" : has.length ? "yes" : "no", models: (has ?? []).map(([m]) => m), price, cost: price === undefined ? undefined : (c.context.reduce((n, e) => n + e.title.length + (e.body ?? "").length, 0) / 3e6) * price };
    }),
  };
}
const says = (kind: string) => (kind === "connected" ? "person" : kind === "refs" ? "app" : "rule");
const order = ["person", "app", "rule"];
function relations(c: Cell, id: string): S["ContextLink"][] {
  const { seen, all } = linksOf(c);
  const out = new Map<string, S["ContextLink"]>();
  for (const t of all) {
    if (t.from !== id && t.to !== id) continue;
    const ours = t.from === id;
    const e = seen.find((x) => x.id === (ours ? t.to : t.from))!;
    const l = out.get(e.id) ?? { id: e.id, title: e.title, app: e.app, kind: e.kind, updatedAt: e.updatedAt, why: [], by: says(t.kind) as S["ContextLink"]["by"] };
    const verb = { refs: ["refers to it", "refers to this entry"], address: ["links to it", "links to this entry"], number: [`names ${t.key}`, `names ${t.key}`], person: [`names ${t.key}`, `names ${t.key}`], connected: ["", ""] }[t.kind];
    const why = t.kind === "connected" ? `Connected by ${t.key}` : ours ? `This entry ${verb[0]}` : `It ${verb[1]}`;
    if (!l.why.includes(why)) l.why.push(why);
    if (order.indexOf(says(t.kind)) < order.indexOf(l.by)) l.by = says(t.kind) as S["ContextLink"]["by"];
    out.set(e.id, l);
  }
  return [...out.values()].sort((a, b) => order.indexOf(a.by) - order.indexOf(b.by) || b.updatedAt.localeCompare(a.updatedAt));
}
// Ids only grow, as the database's: past the highest ever given.
let lastEntry = 0;
// The guide's entries have ids of their own, outside the count.
const seen = (c: Cell) => (lastEntry = Math.max(lastEntry, ...c.context.map((x) => +x.id || 0)));
const fields = ["title", "body", "ref", "app", "readers", "reviewBy"];
const APP = /^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$/;
// Go's url.Parse (1.27), as far as the API's check of a ref needs it:
// whether an http or https URL parses with a host.
const hostByte = /[\w\-.~!$&'()*+,;=:[\]<>"]/;
function unescape(s: string, mode: "host" | "zone" | "other") {
  let out = "";
  for (let i = 0; i < s.length; ) {
    if (s[i] === "%") {
      const hex = s.slice(i + 1, i + 3);
      if (!/^[0-9a-f]{2}$/i.test(hex)) return null;
      const v = parseInt(hex, 16);
      if (mode === "host" && v < 0x80 && hex !== "25") return null;
      if (mode === "zone" && hex !== "25" && v !== 0x20 && !hostByte.test(String.fromCharCode(v))) return null;
      out += String.fromCharCode(v);
      i += 3;
    } else {
      if (mode !== "other" && s.charCodeAt(i) < 0x80 && !hostByte.test(s[i])) return null;
      out += s[i++];
    }
  }
  return out;
}
function goHost(host: string) {
  const open = host.lastIndexOf("[");
  if (open > 0) return false;
  if (open === 0) {
    const close = host.lastIndexOf("]");
    if (close < 0 || !/^(:\d*)?$/.test(host.slice(close + 1))) return false;
    const name = host.slice(1, close);
    const zone = name.indexOf("%25");
    const parts = zone < 0 ? [unescape(name, "host")] : [unescape(name.slice(0, zone), "host"), unescape(name.slice(zone), "zone")];
    if (parts.includes(null)) return false;
    // netip.ParseAddr: an IPv6 address and, after the first %, a zone that is not empty.
    const [addr, ...zoneName] = parts.join("").split("%");
    return isIPv6(addr) && (!zoneName.length || zoneName.join("%") !== "");
  }
  const colon = host.indexOf(":");
  return (colon < 0 || /^:\d*$/.test(host.slice(colon))) && unescape(host, "host") !== null;
}
function goRef(ref: string) {
  const [raw, ...fragment] = ref.split("#");
  const scheme = /^([a-z][a-z0-9+\-.]*):/i.exec(raw);
  if (/[\x00-\x1f\x7f]/.test(raw) || unescape(fragment.join("#"), "other") === null || !scheme || !/^https?$/i.test(scheme[1])) return false;
  const rest = raw.slice(scheme[0].length).split("?")[0];
  if (!rest.startsWith("//")) return false;
  const [authority, path] = [rest.slice(2).split("/")[0], rest.slice(2).replace(/^[^/]*/, "")];
  const at = authority.lastIndexOf("@");
  const [user, host] = [authority.slice(0, Math.max(at, 0)), authority.slice(at + 1)];
  return host !== "" && goHost(host) && /^[\w\-.~!$&'()*+,;=%@:]*$/.test(user) && unescape(user, "other") !== null && unescape(path, "other") !== null;
}

// The fields a person writes, checked as the API checks them; the rest is
// the platform's. JSON null is no value, as in Go.
function written(x: Record<string, unknown>, c: Cell, kept: string[] = []) {
  const s = (k: string) => (typeof x[k] === "string" ? x[k] : "");
  const [title, body, ref, app, reviewBy] = [trimSpace(s("title")), storedBody(s("body")), trimSpace(s("ref")), s("app"), s("reviewBy")];
  const readers: unknown[] = [...new Set(Array.isArray(x.readers) ? x.readers : [])];
  const refused = (
    [
      [Object.keys(x).some((k) => !fields.includes(k)), `only ${fields.join(", ")} are written`],
      [fields.some((k) => x[k] != null && (k === "readers" ? !Array.isArray(x[k]) : typeof x[k] !== "string")), "readers is a list, the other fields text"],
      [!title || [...title].length > 200 || /[\x00-\x1f]/.test(title), "title: 1 to 200 characters on one line"],
      [bytes(body) > 20000, "body: at most 20000 bytes; link a longer document by ref"],
      [!!ref && (bytes(ref) > 2048 || !goRef(ref)), "ref: an http or https URL of at most 2048 bytes"],
      [!body && !ref, "an entry needs a body, a ref or both"],
      [!!app && !APP.test(app), `app ${app} is no app name`],
      [!!reviewBy && !/^\d{4}-\d{2}-\d{2}$/.test(reviewBy), "reviewBy: a day as 2006-01-02"],
      [readers.length > 50 || readers.some((r) => typeof r !== "string" || !/^(\*|(group|user):[^\x00-\x1f\x7f]{1,150})$/u.test(r)), "readers: *, group:<name> or user:<username>, at most 50"],
    ] as const
  ).find(([bad]) => bad);
  if (refused) throw new Refused(400, refused[1]);
  // A person kept as read stays that account; one added is named by username.
  const accounts = (readers as string[]).map((r) => {
    if (!r.startsWith("user:") || kept.includes(r)) return r;
    if (!c.users.some((u) => u.username === r.slice(5))) throw new Refused(400, `reader ${r}: there is no person ${r.slice(5)}`);
    return `user:id-${r.slice(5)}`;
  });
  return { title, readers: [...new Set(accounts)].sort(), ...(body ? { body } : {}), ...(ref ? { ref } : {}), ...(app ? { app } : {}), ...(reviewBy ? { reviewBy } : {}) };
}

// What the API opens to an account without a console role.
/** Who opens an app (E-1137): the groups its change sets, or who opens it once only single people came or went. */
function letIn(c: Cell, a: S["App"], q: S["AccessChange"]): string[] | S["Access"] {
  if (!q.people) return q.groups ?? [];
  const { add = [], remove = [] } = q.people;
  for (const n of add) if (!c.users.some((u) => u.username === n)) throw new Refused(404, `Nobody here has this name | "${n}" left, or was renamed. | See who is there (listUsers)`);
  if (!q.groups && !a.groups.length && add.length)
    throw new Refused(409, `Everyone who works here opens ${a.title} already`, { code: "open-to-everyone", detail: "So nothing has to change.", next: [{ text: "Is it meant only for them? Close it for everyone else.", operation: "setAccess" }] });
  let own = c.groups.find((g) => g.app === a.name && a.groups.includes(g.name));
  if (!own && add.length) c.groups.push((own = { name: `${a.name}-users`, title: "", members: [], kind: "group", app: a.name }));
  if (!own) return q.groups ?? a.groups;
  const g = own;
  g.members = [...new Set([...g.members.filter((m) => !remove.includes(m)), ...add])].sort();
  for (const u of c.users) u.groups = g.members.includes(u.username) ? [...new Set([...u.groups, g.name])] : u.groups.filter((x) => x !== g.name);
  g.title = g.members.map((m) => c.users.find((u) => u.username === m)?.name || m).join(", ") || `${a.title} users`;
  const rest = (q.groups ?? a.groups).filter((x) => x !== g.name);
  const open = g.members.length || (!q.groups && !rest.length) ? [...rest, g.name] : rest;
  return [...open].sort().join() === [...a.groups].sort().join() ? { groups: open, people: g.members } : open;
}

const noRole = "You cannot open this yet | Only who runs the IT here, or keeps an eye on it, sees this. | If you need it, ask Anna Weber or Jonas Keller for access.";
const withSetup = (a: S["App"]): S["App"] => ({
  setup: { database: { use: true, engine: "postgres" }, cache: { use: !!a.owner }, bucket: { use: false }, turn: { use: false }, models: { use: false }, login: "proxy", storage: [{ path: "/data", size: "10Gi" }], settings: [{ name: "TZ", value: "Europe/Berlin" }, { name: "HOSTING_ACCESS", value: "web42:sunflower" }], secrets: a.credentials.map((k) => ({ name: k.name, description: k.description, optional: k.optional })) },
  ...a,
});
const openToAll = ["GET guide", "GET whoami", "GET me/:name", "DELETE me/:name", "GET context", "POST context", "GET context/:name", "GET context/:name/similar", "PUT context/:name", "DELETE context/:name", "PUT context/:name/links/:id", "DELETE context/:name/links/:id", "GET tasks", "POST tasks", "GET tasks/:name", "DELETE tasks/:name", "GET tasks/:name/items", "POST tasks/:name/reply", "POST tasks/:name/stop", "PUT tasks/:name/ratings/:id", "POST tasks/:name/handover", "GET changes"];

/** An RFC 3339 instant as Go reads a time.Time: its milliseconds since 1970 and a key that is equal for the same instant at any precision; undefined if it is none. */
function instant(t: unknown) {
  const m = typeof t === "string" ? /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)(?:\.(\d+))?(?:Z|([+-])(\d\d):(\d\d))$/.exec(t) : null;
  if (!m) return undefined;
  const [y, mo, d, h, mi, s, , , zh, zm] = m.slice(1).map(Number);
  const at = new Date(0);
  at.setUTCFullYear(y, mo - 1, d);
  at.setUTCHours(h, mi, s);
  // A field out of range (February 30, 24:00, second 60) rolls over in a Date; Go refuses it.
  if (at.getUTCFullYear() !== y || at.getUTCMonth() !== mo - 1 || at.getUTCDate() !== d || at.getUTCHours() !== h || at.getUTCMinutes() !== mi || at.getUTCSeconds() !== s || zh > 23 || zm > 59) return undefined;
  const offset = m[8] ? (m[8] === "-" ? -1 : 1) * (zh * 60 + zm) * 60000 : 0;
  const [whole, fraction] = [at.getTime() - offset, (m[7] ?? "").replace(/0+$/, "")];
  return { ms: whole + Number(fraction.slice(0, 3).padEnd(3, "0")), key: `${whole}.${fraction}` };
}

function limit(v: string) {
  if (!/^[+-]?\d+$/.test(v) || +v < 1 || +v > 20) throw new Refused(400, "limit: 1 to 20");
  return +v;
}

// The i-th line of a made-up log: requests, now and then a slow one;
// Vaultwarden fails at its config, the run before a crash ends in it.
const pages = ["/", "/login", "/api/v1/status", "/assets/app.js", "/index.php/apps/files"];
function logLine(app: string, t: number, i: number, previous: boolean): string {
  const ts = new Date(t).toISOString();
  if (app === "vaultwarden")
    return i % 4 === 3
      ? `${ts} ERROR [vaultwarden::config] Error loading config: ADMIN_TOKEN is plain text. Since 1.36 it must be an Argon2 PHC string; hash it with 'vaultwarden hash' and set the result. at src/config.rs:1182 in vaultwarden::config::Config::load <- vaultwarden::main <- core::ops::function::FnOnce::call_once`
      : `${ts} INFO  [rocket::server] GET /alive answered 500 in ${2 + (i % 5)} ms`;
  if (previous) return i === 39 ? `${ts} FATAL php-fpm child 2211 exited on signal 9 (SIGKILL) after 61.2 s` : `${ts} WARN  preview generator holds ${380 + i * 3} MB`;
  return i % 9 === 8 ? `${ts} WARN  slow request ${600 + ((i * 37) % 400)} ms GET ${pages[i % pages.length]}` : `${ts} INFO  request served 200 GET ${pages[i % pages.length]} in ${8 + ((i * 13) % 40)} ms`;
}

// A usage span ends at end, or now.
const end = (q: URLSearchParams) => (q.get("end") ? Date.parse(q.get("end")!) : Date.now());

// As the API (E-311): an admin's chart carries the actions on its target
// that started in the span, oldest first.
function marked(c: Cell, u: S["Usage"], target: string, q: URLSearchParams): S["Usage"] {
  if (role !== "admin") return u;
  const to = end(q);
  const from = to - ({ "1h": 36e5, "7d": 6048e5 }[q.get("range") ?? ""] ?? 864e5);
  const actions = c.actions
    .filter((a) => a.targets.includes(target) && Date.parse(a.startedAt) >= from && Date.parse(a.startedAt) < to)
    .sort((a, b) => Date.parse(a.startedAt) - Date.parse(b.startedAt));
  return { ...u, actions };
}

// A made-up impact: an app ran lighter and faster after the action, a
// machine a little busier.
function impact(c: Cell, id: string): S["ActionImpact"] {
  const a = c.actions.find((x) => x.id === id);
  if (!a) throw new Refused(404, `There is no such entry | The record knows nothing under number ${id}. | Look for it in the audit log.`);
  const ended = a.endedAt ? Date.parse(a.endedAt) : undefined;
  const windows = [["1h", 36e5], ["1d", 864e5], ["1w", 6048e5]] as const;
  const targets = a.targets
    .filter((t) => /^(app|node)\//.test(t))
    .map((t) => {
      const app = t.startsWith("app/");
      return {
        target: t,
        windows: windows.map(([span, ms], i) => {
          const measured = ended === undefined ? 0 : Math.round(Math.min(ms, Date.now() - ended) / 1000);
          const before = app ? { cpu: 0.42 - i * 0.03, memory: (480 - i * 12) * 1024 ** 2, available: 0.996 + i * 0.001, responseTime: 0.31 - i * 0.02, errors: 0.004 } : { cpu: 1.1, memory: 5.2 * 1024 ** 3 };
          const after = measured < 60 ? {} : app ? { cpu: 0.31, memory: 395 * 1024 ** 2, available: 1, responseTime: 0.22, errors: 0.0005 } : { cpu: 1.4, memory: 5.9 * 1024 ** 3 };
          const others = c.actions
            .filter((o) => o.id !== a.id && o.targets.includes(t) && Math.abs(Date.parse(o.startedAt) - Date.parse(a.startedAt)) < ms)
            .sort((x, y) => Date.parse(x.startedAt) - Date.parse(y.startedAt));
          return { span, before, after, measured, others };
        }),
      };
    });
  return { action: a, targets };
}

// As the API (E-209): the files a message names, each kept and no other
// task's; they then belong to task.
function sent(c: Cell, ids: unknown, task: string): S["TaskAttachment"][] {
  if (ids === undefined || ids === null) return [];
  if (!Array.isArray(ids) || ids.length > 4) throw new Refused(400, "a message has at most 4 files");
  if (new Set(ids).size !== ids.length) throw new Refused(400, "a file is named twice");
  const files = ids.map((id) => {
    const f = typeof id === "string" ? c.files[id] : undefined;
    if (!f || (f.task && f.task !== task)) throw new Refused(400, `This file is gone | Files nobody sends are cleared away after a day. | Attach it again. | raw: ${String(id)}`);
    return f;
  });
  return files.map((f) => ((f.task = task), { id: f.id, name: f.name, mediaType: f.mediaType, size: f.size }));
}

// As the API's sniffing: an image, a PDF or UTF-8 text without NUL; "" for any other.
function fileType(d: Uint8Array): S["TaskAttachment"]["mediaType"] | "" {
  const head = String.fromCharCode(...d.subarray(0, 12));
  if (head.startsWith("PK\x03\x04")) return "application/zip";
  if (head.startsWith("\x1f\x8b")) return "application/gzip";
  if (head.startsWith("\x89PNG\r\n\x1a\n")) return "image/png";
  if (head.startsWith("\xff\xd8\xff")) return "image/jpeg";
  if (head.startsWith("GIF87a") || head.startsWith("GIF89a")) return "image/gif";
  if (head.startsWith("RIFF") && head.slice(8) === "WEBP") return "image/webp";
  if (head.startsWith("%PDF-")) return "application/pdf";
  try {
    new TextDecoder("utf-8", { fatal: true }).decode(d);
  } catch {
    return "";
  }
  return d.includes(0) ? "" : "text/plain";
}

// offered is what a provider has (E-485): the suggestion is the newest
// small model of the usual one's maker, as the API picks it.
function offered(c: Cell, p: { name: string; provider: string; baseUrl?: string; model: string }): S["OfferedModels"] {
  const models = c.offers[p.provider === "anthropic" ? "anthropic" : p.baseUrl?.includes("openrouter") ? "openrouter" : "openai"]!;
  const usual = p.model || models.usual;
  const maker = (n: string) => n.slice(0, n.lastIndexOf("/") + 1);
  const of = models.models.find((m) => m.name === usual);
  const fast = models.models.find((m) => of && m.kind === "chat" && maker(m.name) === maker(of.name) && m.output! < 5 && m.output! <= of.output! / 4);
  return { name: p.name, models: models.models, usual: usual || undefined, fast: fast?.name, image: models.models.find((m) => m.kind === "image")?.name, video: models.models.find((m) => m.kind === "video")?.name };
}

/** Who does what (E-1730), as internal/api/jobs.go has it. */
function modelJobs(c: Cell): S["ModelJob"][] {
  const name = (p: S["ModelProviderView"], m: string) => ({ model: p.provider === "cell" ? m : `${p.name}/${m}`, ...(p.provider !== "cell" && { provider: p.name }) });
  return (["think", "quick", "image", "video", "listen", "speak"] as const).map((job) => {
    const way = c.models.ways?.[job];
    if (way?.models?.length) return { job, automatic: false, share: !!way.share, models: way.models.map((m) => ({ ...m, ...(m.model.includes("/") && { provider: m.model.split("/")[0]! }) })) };
    if (job === "listen" || job === "speak") return { job, automatic: true, share: false, models: [{ model: job === "listen" ? "speech-to-text" : "text-to-speech" }] };
    const models = c.models.providers.flatMap((p) => {
      if (job === "think" || job === "quick") return [name(p, (job === "quick" && p.fast) || p.model)];
      const m = p.provider === "openai" && offered(c, p)[job];
      return m ? [name(p, m)] : [];
    });
    const what = job === "video" ? ["None of your AI providers makes videos.", "Connect OpenRouter. One key is enough."] : ["None of your AI providers makes pictures.", "Connect OpenRouter or OpenAI. One key is enough."];
    return { job, automatic: true, share: false, models, ...(!models.length && { missing: what[0], next: what[1] }) };
  });
}

// The open models the platform knows (internal/cell/openmodels.go).
const OPEN_MODELS: Omit<S["OpenModel"], "running" | "recommended">[] = [
  { name: "gemma-4-26b-a4b", title: "Gemma 4 26B", maker: "Google", says: "The most capable one. It writes well in many languages, and answers about as fast as you read.", license: "Apache-2.0", page: "https://huggingface.co/google/gemma-4-26B-A4B-it", file: "https://huggingface.co/google/gemma-4-26B-A4B-it-GGUF/resolve/0a1b2c/gemma-4-26b-a4b.gguf", size: 14439363584, memory: "16Gi", storage: "15Gi" },
  { name: "gemma-4-e4b", title: "Gemma 4 E4B", maker: "Google", says: "A good balance. It answers questions and helps with short texts, faster than you read.", license: "Apache-2.0", page: "https://huggingface.co/google/gemma-4-E4B-it", file: "https://huggingface.co/google/gemma-4-E4B-it-GGUF/resolve/0a1b2c/gemma-4-e4b.gguf", size: 5154941280, memory: "6Gi", storage: "6Gi" },
  { name: "qwen-3-5-4b", title: "Qwen 3.5 4B", maker: "Alibaba", says: "Good at using tools and at short tasks. It writes slower than Gemma.", license: "Apache-2.0", page: "https://huggingface.co/Qwen/Qwen3.5-4B", file: "https://huggingface.co/Qwen/Qwen3.5-4B-GGUF/resolve/0a1b2c/qwen-3-5-4b.gguf", size: 2740937888, memory: "5Gi", storage: "3Gi" },
  { name: "gemma-4-e2b", title: "Gemma 4 E2B", maker: "Google", says: "Small and quick. For simple questions, short summaries and sorting.", license: "Apache-2.0", page: "https://huggingface.co/google/gemma-4-E2B-it", file: "https://huggingface.co/google/gemma-4-E2B-it-GGUF/resolve/0a1b2c/gemma-4-e2b.gguf", size: 3349516256, memory: "4Gi", storage: "4Gi" },
  { name: "qwen-3-5-2b", title: "Qwen 3.5 2B", maker: "Alibaba", says: "The smallest one, for a server with little memory to spare. Read what it writes before you use it.", license: "Apache-2.0", page: "https://huggingface.co/Qwen/Qwen3.5-2B", file: "https://huggingface.co/Qwen/Qwen3.5-2B-GGUF/resolve/0a1b2c/qwen-3-5-2b.gguf", size: 1280835840, memory: "3Gi", storage: "2Gi" },
];

function runCellModel(c: Cell, name: string, spec: Pick<S["CellModel"], "file" | "memory" | "storage" | "replicas">): S["CellModel"] {
  const was = c.cellModels.find((m) => m.name === name);
  const m: S["CellModel"] = { name, model: `cell-${name}`, ...spec, storage: was?.storage ?? spec.storage, ready: was ? Math.min(was.ready, spec.replicas) : 0, apps: was?.apps ?? [], agents: was?.agents ?? [] };
  c.cellModels = [...c.cellModels.filter((x) => x.name !== name), m].sort((x, y) => x.name.localeCompare(y.name));
  if (!was)
    setTimeout(() => {
      if (!c.cellModels.includes(m)) return;
      // A link with "broken" in it shows a model that stops.
      if (/broken/i.test(m.file)) Object.assign(m, { problem: "This model is newer than what your cell can run. Pick another one; an update of the platform may bring it.", raw: "error loading model architecture: unknown model architecture: 'broken'" });
      else m.ready = m.replicas;
    }, 3000);
  return m;
}

// begin has the agent take a question, as soon as there is an AI (E-1870).
function begin(c: Cell, task: Cell["tasks"][number], text: string): void {
  if (c.models.configured) return play(task, c.items, tell, text);
  Object.assign(task, { phase: "Pending", assignee: "", startedAt: null });
  const t = setInterval(() => {
    if (!task.stopped && !c.models.configured) return;
    clearInterval(t);
    if (!task.stopped) play(task, c.items, tell, text);
  }, 1000);
}

// settle shows saved providers pending until the gateway runs them, a few
// seconds (E-211, E-280).
function settle(c: Cell, v: S["Models"]): S["Models"] {
  const first = v.providers[0];
  const m: S["Models"] = { ...v, model: first && (first.provider === "cell" ? first.model : `${first.name}/${first.model}`), configured: false, pending: v.providers.length > 0 || undefined };
  c.models = m;
  setTimeout(() => c.models === m && (c.models = { ...m, configured: m.providers.length > 0, pending: undefined }), 3000);
  return m;
}

// sensed is an alert as the API shows it: allowed once its app may do it
// for good (E-518).
function sensed(c: Cell, x: S["Alert"]): S["Alert"] {
  return c.sensor.allowed.some((y) => y.app === x.app && y.rules.includes(x.rule)) ? { ...x, state: "allowed" } : x.state === "left" && !leftovers.some((l) => l.app === x.app) ? { ...x, state: "removed" } : x;
}

// The outside names an admin marked expected, by app (E-512).
const expectedHosts: Record<string, string[]> = { nextcloud: ["apps.nextcloud.com"] };

// The edge's bans (E-541): two addresses the detection caught; an admin lifts one in memory.
const hour = 3600_000;
let edgeBans: NonNullable<S["Bans"]["bans"]> = [
  { address: "198.51.100.23", reason: "Tried 40 passwords on files.example.com in a minute", scenario: "crowdsecurity/http-bf", evidence: ["POST /login 401", "POST /login 401"], requests: 40, since: new Date(Date.now() - hour).toISOString(), until: new Date(Date.now() + 3 * hour).toISOString() },
  { address: "203.0.113.200", reason: "Scanned for admin pages that do not exist", scenario: "crowdsecurity/http-probing", evidence: ["GET /wp-admin 404", "GET /.env 404"], requests: 85, since: new Date(Date.now() - 2 * hour).toISOString(), until: new Date(Date.now() + 2 * hour).toISOString() },
];
// People's sign-ins per day over 30 days (E-533), today last.
function signIns(): S["SignIns"] {
  const day0 = new Date();
  day0.setUTCHours(0, 0, 0, 0);
  const days = Array.from({ length: 30 }, (_, i) => {
    const d = new Date(day0.getTime() - (29 - i) * 24 * hour);
    const weekend = d.getUTCDay() === 0 || d.getUTCDay() === 6;
    return { day: d.toISOString(), signIns: weekend ? 2 + (i % 3) : 18 + ((i * 7) % 9), people: weekend ? 1 : 4 + (i % 2), failed: (i * 5) % 4 };
  });
  return { since: days[0]!.day, days, today: [{ app: "nextcloud", people: 4 }, { app: "bookstack", people: 2 }, { app: "paperless", people: 1 }] };
}

// The mail guard (E-541): its limits, one sender held as a spammer, and who
// sent today against their usual day, by the local part of each address.
// Release and lock are played.
const msAgo = (ms: number) => new Date(Date.now() - ms).toISOString();
const mailGuard: S["MailSenders"] = {
  hour: 100,
  day: 500,
  hold: true,
  held: [{ address: "mira", at: msAgo(40 * 60_000), by: "cell", why: "Sent 412 mails in 20 minutes, 30 times the usual day, most to addresses that do not exist", evidence: ["412 recipients since 09:12 UTC", "171 bounced: user unknown"], says: "Held: 412 mails wait in the queue." }],
  own: [{ address: "newsletter", hour: 2000, day: 5000 }],
  today: [
    { address: "anna", sent: 23, bounced: 0, usual: 18 },
    { address: "nextcloud", sent: 14, bounced: 1, usual: 12 },
    { address: "jonas", sent: 6, bounced: 0, usual: 9 },
    { address: "cell", sent: 3, bounced: 0, usual: 2 },
  ],
};
const sendersOf = (c: Cell): S["MailSenders"] => {
  const at = (x: { address?: unknown }) => ({ ...x, address: `${String(x.address)}@${c.mailboxes.domain}` });
  return { ...mailGuard, held: c.quiet || c.sample ? [] : mailGuard.held?.map(at), own: mailGuard.own?.map(at), today: mailGuard.today?.map(at), days: mailDays() };
};

// The cell's mail per day (E-566): quiet weekends, incoming counted only
// for the last ten days, as on a cell that began counting then.
function mailDays(): NonNullable<S["MailSenders"]["days"]> {
  const now = new Date();
  const IN = [96, 110, 14, 9, 121, 134, 118, 125, 131, 17, 11, 117, 122, 116], SPAM = [9, 14, 3, 2, 11, 15, 12, 9, 13, 4, 2, 10, 14, 12];
  const OUT = [38, 44, 2, 0, 35, 47, 40, 39, 52, 1, 0, 36, 43, 41], BACK = [0, 1, 0, 0, 0, 2, 0, 0, 1, 0, 0, 0, 1, 0];
  return IN.map((n, i) => ({
    day: new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() - 13 + i)).toISOString(),
    sent: OUT[i]!,
    bounced: BACK[i]!,
    ...(i >= 4 ? { received: n - SPAM[i]!, spam: SPAM[i]! } : {}),
  }));
}

// The cell's certificates (E-566): 90 days each, renewed with 30 left; an
// own name still issuing has none yet. The wildcard serves every address of
// the cell, its services' too (E-604).
function certificatesOf(c: Cell): S["Certificates"] {
  const domain = c.mail.ownServer?.domain ?? "example.com";
  const cert = (name: string, names: string[], age: number): S["Certificates"]["certificates"][number] => {
    const from = Date.now() - age * 86_400_000;
    return { name, names, ready: true, late: false, notBefore: new Date(from).toISOString(), notAfter: new Date(from + 90 * 86_400_000).toISOString(), renews: new Date(from + 60 * 86_400_000).toISOString() };
  };
  const own = c.apps.flatMap((a) => [...(a.domain ? [a.domain] : []), ...(a.aliases ?? [])].map((d) => ({ app: a.name, d })));
  const list = [
    cert("cell-wildcard", [`*.${domain}`], 52),
    ...own.map(({ app, d }, i) => (d.state === "Live" ? cert(`${app}-${i}`, [d.name], 12 + i) : { name: `${app}-${i}`, names: [d.name], ready: false, late: false })),
  ];
  return { certificates: list.sort((x, y) => (x.notAfter ?? "9").localeCompare(y.notAfter ?? "9")) };
}

// The DNS the cell needs (E-538): one zone connected, a record a person
// decides, one set by hand elsewhere.
function dnsView(c: Cell): S["DNS"] {
  const host = c.mail.ownServer?.host ?? "mail.example.com";
  const domain = c.mail.ownServer?.domain ?? "example.com";
  const v: S["DNS"] = {
    zones: zonesOf(domain),
    records: [
      { type: "A", name: `*.${domain}`, value: "203.0.113.7", for: "every app's address on the cell", zone: domain, state: "set", managed: true },
      { type: "A", name: host, value: "203.0.113.11", for: "the mail server's name", zone: domain, state: "set", managed: true },
      { type: "TXT", name: `cell._domainkey.${domain}`, value: "v=DKIM1; k=rsa; p=MIIBIjANBgkq...", for: "proves mail from the domain is yours (DKIM)", zone: domain, state: "set", managed: true },
      { type: "TXT", name: domain, value: `v=spf1 a:${host} include:_spf.google.com -all`, for: "names the servers that may send for the domain (SPF)", zone: domain, state: dnsDecided ? "set" : "change", ...(dnsDecided ? { managed: true } : { now: ["v=spf1 include:_spf.google.com -all"] }) },
      { type: "A", name: "files.example.com", value: "203.0.113.7", for: "Nextcloud's own name", zone: domain, state: "set", managed: true },
      { type: "A", name: "turn.example.com", value: "203.0.113.7", for: "Huddle's own name", zone: domain, state: "add" },
      { type: "PTR", name: "203.0.113.11", value: host, for: "lets receivers check the mail server's address", state: "hand" },
    ],
    setByCell: [
      { type: "A", name: "files.example.com", was: [], at: msAgo(3 * 86_400_000) },
      { type: "TXT", name: `cell._domainkey.${domain}`, was: [], at: msAgo(30 * 86_400_000) },
    ],
    lastRun: { at: msAgo(4 * 60_000), waiting: dnsDecided ? 0 : 1 },
  };
  v.records.push(...ownNames(c, v.zones.map((z) => z.zone)).filter((r) => !v.records.some((x) => x.name === r.name)));
  // Without the zone's key every record is set by hand.
  if (!v.zones.length) v.records = v.records.map((r) => (r.state === "set" ? { ...r, managed: undefined, zone: undefined } : { ...r, state: "hand", zone: undefined }));
  // The design's states: every record in place.
  return c.quiet ? { ...v, records: v.records.filter((r) => r.state !== "add" && r.state !== "hand").map((r) => ({ ...r, state: "set", managed: true, now: undefined })), lastRun: { at: v.lastRun!.at, waiting: 0 } } : v;
}
let dnsDecided = false;
// What an admin moved past the update window (E-562), by app.
let postponed: Record<string, { until: string; by: string; reason?: string }> = {};

/** The next moment the window is open at or after t; the mock counts in UTC. */
function nextOpen(w: S["UpdateSettings"], t: number): number {
  const d = new Date(t);
  d.setUTCMinutes(0, 0, 0);
  for (let i = 0; i < 49; i++, d.setUTCHours(d.getUTCHours() + 1)) if (((d.getUTCHours() - w.start + 24) % 24) < w.hours && d.getTime() + 3_600_000 > t) return Math.max(d.getTime(), t);
  return t;
}
/** When the n-th window from t on ends. */
function skipWindows(w: S["UpdateSettings"], t: number, n: number): number {
  for (let i = 0; i < n; i++) {
    t = nextOpen(w, t);
    while (((new Date(t).getUTCHours() - w.start + 24) % 24) < w.hours) t += 3_600_000;
  }
  return t;
}
/** What the catalog has of an app that comes from it, not from a repository, an image or a file (E-636). */
function catalogOf(c: Cell, a: S["App"]): S["App"]["catalog"] {
  const e = c.catalog.find((x) => x.name === a.name);
  if (!e || adaptedOf(a.name) || c.deploys.some((d) => (d.appUID ?? d.start?.appUID) === a.uid && d.input.kind !== "catalog")) return undefined;
  const version = e.follows?.version ?? e.version;
  return { version, newer: version.localeCompare(a.version, "en", { numeric: true }) > 0, follows: e.follows };
}
/** The platform's own update, in the next window from now while nobody moved it. */
function platformView(c: Cell): S["PlatformUpdate"] {
  const p = c.platformUpdate;
  return p.state === "window" ? { ...p, runsAt: new Date(nextOpen(c.updateSettings, Date.now())).toISOString() } : p;
}
function pendingUpdates(c: Cell, viewer: boolean): S["PendingUpdate"][] {
  const now = Date.now();
  return c.apps.flatMap((a) => {
    const e = catalogOf(c, a);
    const spec = a.spec as { autoUpdate?: boolean };
    if (!e?.newer || a.owner || a.copyOf || c.changes.some((x) => x.app === a.name && (x.phase === "WaitingForApproval" || x.phase === "Running" || x.phase === "Pending"))) return [];
    const u: S["PendingUpdate"] = { app: a.name, title: a.title || a.name, from: a.runningVersion || a.version, to: e.version, state: spec.autoUpdate ? "window" : "holds" };
    const p = postponed[a.name];
    if (u.state === "window" && !c.backupTarget.configured) u.state = "noBackup";
    if (u.state === "window") {
      u.runsAt = new Date(nextOpen(c.updateSettings, p && Date.parse(p.until) > now ? Date.parse(p.until) : now)).toISOString();
      if (p && Date.parse(p.until) > now) {
        u.state = "postponed";
        u.postponed = viewer ? { until: p.until } : p;
      }
    }
    return [u];
  });
}
// The project's own words, for the apps the mock knows them of.
const releaseNotes: Record<string, string[]> = {
  nextcloud: ["Fixed", "- Files that failed to upload on slow connections are retried", "- Calendar invitations from other servers show the right time zone", "Security", "- Closes a hole in public share links"],
  "uptime-kuma": ["- Faster dashboard for many monitors", "- Notification templates"],
};
// Data removed apps left in the cell (E-564): one with a backup, one without.
let leftovers: S["Storage"]["leftovers"] = [
  { app: "kanboard", size: 14 * 2 ** 30, backup: new Date(Date.now() - 23 * 86_400_000).toISOString() },
  { app: "survey", size: 3 * 2 ** 30 },
];

// The room for files (E-642): 0 sizes itself.
let fileLimit = 0;
function fileRoom(): NonNullable<S["Storage"]["files"]> {
  const gb = 2 ** 30;
  const disk = 320 * gb;
  const apps = [{ app: "nextcloud", bytes: 21 * gb }, { app: "forgejo", bytes: 6 * gb }];
  const used = apps.reduce((s, a) => s + a.bytes, 0);
  const max = disk * 0.7;
  const limit = Math.min(fileLimit || disk / 2, max);
  return { limit, auto: disk / 2, max, used, free: Math.max(0, limit - used), own: fileLimit > 0, plan: false, disk, machine: "m1", apps };
}

/** What the apps find in the demo, by the words in it. */
const FOUND: { app: string; title: string; url: string; found: { title: string; text?: string; url: string }[] }[] = [
  { app: "crm", title: "Eigen CRM", url: "https://crm.example-apps.com", found: [
    { title: "Hoffmann Dental", text: "Customer since May. An offer for the onboarding is open.", url: "https://crm.example-apps.com/to/company/12" },
    { title: "Petra Hoffmann", text: "Runs the practice of Hoffmann Dental", url: "https://crm.example-apps.com/to/person/31" },
  ] },
  { app: "erp", title: "Eigen ERP", url: "https://erp.example-apps.com", found: [
    { title: "Invoice 2026-0031, Hoffmann Dental", text: "1,240.00 euros, due on 28 December", url: "https://erp.example-apps.com/to/document/31" },
    { title: "Offer 2026-0044, Hoffmann Dental, onboarding", text: "3,200.00 euros, sent on Monday", url: "https://erp.example-apps.com/to/document/44" },
  ] },
  { app: "service", title: "Eigen Service", url: "https://service.example-apps.com", found: [{ title: "Hoffmann Dental asks how the onboarding works", url: "https://service.example-apps.com/to/request/7" }] },
];

export function answer(c: Cell, method: string, path: string, query: URLSearchParams, body: Record<string, unknown>): unknown {
  // What waited for room starts by itself once there is some.
  for (const w of c.changes.filter((x) => x.waitsFor === "no-room")) {
    if (weigh(c, { apps: [wishOf(w)] }).wishes[0]!.fits === "no") continue;
    Object.assign(w, { phase: "WaitingForApproval", message: undefined, waitsFor: undefined });
    respond(c, "POST", `/v0/changes/${w.name}/approve`, new URLSearchParams(), { revision: w.revision ?? "" });
  }
  const out = respond(c, method, path, query, body);
  // What the person asks for and may decide themselves runs at once (E-692).
  const ch = out as Partial<S["ChangeRequest"]> | null;
  if (method === "GET" || path.startsWith("/v0/changes/") || !ch?.approval || ch.phase !== "WaitingForApproval" || !ch.mayDecide) return out;
  return ch.requester?.name === me.username ? respond(c, "POST", `/v0/changes/${ch.name}/approve`, new URLSearchParams(), { revision: ch.revision ?? "" }) : out;
}
/** An app goes back to a backup: first it is backed up itself, as on a cell, then it takes a moment. */
function goesBack(c: Cell, change: S["ChangeRequest"]) {
  const at = new Date().toISOString();
  Object.assign(change, { phase: "Running", finishedAt: null, backup: `${change.name}-pre` });
  setTimeout(() => {
    const like = c.backups.find((x) => x.name === change.restores) ?? c.backups.find((x) => x.app === change.app);
    if (like) c.backups.unshift({ ...like, name: change.backup!, reason: "pre-change", createdAt: at, completedAt: new Date().toISOString() });
    tell({ type: "ADDED", kind: "Backup", name: change.backup!, app: change.app, phase: "Completed" });
  }, 2000);
  setTimeout(() => {
    Object.assign(change, { phase: "Succeeded", finishedAt: new Date().toISOString() });
    tell({ type: "MODIFIED", kind: "ChangeRequest", name: change.name, app: change.app, phase: change.phase });
  }, 8000);
}
function respond(c: Cell, method: string, path: string, query: URLSearchParams, body: Record<string, unknown>): unknown {
  const parts = path.split("/");
  // The API has no route with an empty part or past /v0/<a>/<b>/<d>/<e>/<f>: /v0/context/7/ is none.
  if (parts.length > 7 || parts.slice(1).includes("")) throw new Refused(404, `No route ${method} ${path}.`);
  const [, , a, b, d, e, f] = parts.map(decodeURIComponent); // /v0/<a>/<b>/<d>/<e>/<f>
  const now = new Date().toISOString();
  // models/usage and mail/revoking are the paths whose second part is no name.
  // models/cell/<name> and models/keys/<name> are the models paths with a name in them.
  const key = `${method} ${[a, b && (a === "models" || a === "mail" || a === "health" ? b : ":name"), d && (a === "models" && (b === "cell" || b === "keys" || b === "providers" || b === "jobs") ? ":name" : d), e && a === "context" ? ":id" : e && a === "shared-mailboxes" ? (d === "apps" ? ":app" : ":username") : e, f && ":id"].filter(Boolean).join("/")}`;
  if (method === "DELETE" && a === "me" && b === "assistants" && d) {
    if (!assistants.some((x) => x.id === d)) throw new Refused(404, `assistant "${d}": not found`);
    assistants = assistants.filter((x) => x.id !== d);
    return undefined;
  }
  // Where one is signed in oneself (E-1143): here, on a phone and on something nothing is known of.
  if (a === "me" && b === "sessions") {
    const others = mySessions().filter((x) => !x.here);
    if (method === "DELETE") for (const x of others) if (!d || x.id === d) mineOver.add(x.id);
    return method === "DELETE" && !d ? { ended: others.length } : mySessions();
  }
  if (a === "me" && b === "assistant" && (d === "notes" || d === "routines" || d === "files" || d === "skills")) return deskAnswer(method, d, e, f, body, query.get("name"));
  if (a === "me" && b === "assistant") return ownAnswer(method, d, body);
  if (a === "me" && b === "tools") return toolsAnswer(role, method, d, body);
  if (a === "tool-logins" && method === "PUT") {
    makers.find((m) => m.name === b)!.done = true;
    return toolsView(role);
  }
  if (a === "me" && b === "handoffs" && d) return handoff(method, d, body);
  // Preferences, promises, notes, learning and handovers (E-554 to E-558).
  const manner = soul(c, me, !!process.env.MOCK_HOSTED, method, a!, b, d, e, body, ownOn());
  if (manner) return manner.answer;
  const own = ai(c, role, method, a, b, d, body);
  if (own) return own.answer;
  const door = doors(c, me, method, a!, b, d, e, body); // who gets in to an app, and how much
  if (door) return door.answer;
  const comp = computers(role, me.username, (status, text) => new Refused(status, text), method, [a, b, d, e], body, query);
  if (comp) return comp.answer;
  const shown = shelf(c, method, a!, b, query);
  if (shown) return shown.answer;
  const waits = inbox({ ...c, changes: c.changes.map((x) => decides(c, x)) }, role, () => (c.mail.ownServer ? (sendersOf(c).held ?? []) : []), (status, text) => new Refused(status, text), method, [a, b, d, e, f], body, c.sensor.alerts.map((x) => sensed(c, x)));
  if (waits) return waits.answer;
  const kept = edge(c, role, me.username, mailGuard, (status, text, parts) => new Refused(status, text, parts), method, [a, b, d, e], body);
  if (kept) return kept.answer;
  if (method === "PUT" && a === "dns") return dnsView(c);
  // Taking back a command rule (E-531) is a change of the app, as an update is.
  if (method === "DELETE" && a === "apps" && d === "command-rules") return answer(c, "PATCH", `/v0/apps/${b}`, query, { patch: { commandRules: { takeBack: Number(e) } }, reason: "took back a command that ran by itself" });
  // Their own apps and starts (E-500): the API checks the owner; the mock's are all theirs.
  const ownersOwn = ["POST deploys/:name/allow", "POST deploys/:name/cancel", "POST deploys/:name/again", "PUT deploys/:name/credentials", "DELETE apps/:name", "POST apps/:name/restart"].includes(key);
  if (role === "none" && !openToAll.includes(key) && !ownersOwn) throw new Refused(403, noRole);
  if (a === "assistants") {
    if (role !== "admin") throw new Refused(403, "only admins see everyone's assistants");
    if (method === "PUT" && b === "settings") Object.assign(ownSettings, body as S["AssistantSettings"]);
    else if (method !== "GET" || b) throw new Refused(404, `No route ${method} ${path}.`);
    return everyone(c.quiet);
  }
  if (a === "exports" || a === "move-in") {
    if (role !== "admin") throw new Refused(403, "admins only");
    return moves(c, domain, method, a, b, d, body, me.username);
  }
  if (a === "end" && !b) {
    if (role !== "admin") throw new Refused(403, "admins only");
    return endPlan(c, domain, !!process.env.MOCK_HOSTED, me.username, method === "POST" ? (body as Parameters<typeof endPlan>[4]) : undefined);
  }
  if (method === "GET" && a === "move-out") {
    if (role !== "admin") throw new Refused(403, "admins only");
    if ((query.get("for") ?? "move") === "move" && !process.env.MOCK_HOSTED) return movePlan(c, domain);
    return outPlan(c, domain, query.get("for") === "leave", !!process.env.MOCK_HOSTED);
  }
  if ((method === "POST" || method === "DELETE") && a === "move-out" && !b) {
    if (role !== "admin") throw new Refused(403, "admins only");
    return method === "POST" ? startMove(c, domain, me.username) : stopMove(c, domain);
  }
  if ((method === "POST" || method === "DELETE") && a === "move-out" && b === "announcement") {
    if (role !== "admin") throw new Refused(403, "admins only");
    return tellMove(c, domain, method === "POST" ? String((body as { at: string }).at) : undefined);
  }
  if (method === "POST" && a === "move-out" && b === "name") {
    if (role !== "admin") throw new Refused(403, "admins only");
    if (!process.env.MOCK_HOSTED) throw new Refused(409, `There is no name to take along | ${domain} is your company's own domain. | Point its DNS record at the new server.`);
    return { file: `CELL_NAMES_URL=https://names.example\nCELL_NAMES_LABEL=${domain.split(".")[0]}\nCELL_NAMES_DOMAIN=${domain}\nCELL_NAMES_TOKEN=${"0".repeat(64)}\n` };
  }
  if ((method === "PUT" || method === "DELETE") && a === "tasks" && d === "ratings" && e) {
    const t = find(c.tasks, b!, "task");
    const at = Number(e);
    t.ratings = (t.ratings ?? []).filter((x) => x.at !== at);
    if (method === "PUT") t.ratings.push({ at, rating: body.rating as "up" | "down", comment: String(body.comment ?? "") });
    return undefined;
  }
  if (method === "POST" && a === "tasks" && d === "todos" && f === "answer") {
    const task = find(c.tasks, b!, "task");
    const d = task.todos.find((x) => String(x.id) === e);
    if (!d || d.state !== "open") throw new Refused(409, `to-do ${e} does not wait any more`);
    Object.assign(d, { state: body.outcome, by: me.username, at: now, note: body.reason ?? "", checkAt: undefined });
    task.phase = "Running";
    task.startedAt = now;
    task.finishedAt = null;
    task.reply = { by: me.username, at: now, text: body.outcome === "done" ? `${me.username} says to-do ${d.id} is done: ${d.title}.` : `${me.username} will not do to-do ${d.id}: ${d.title}.` };
    tell({ type: "MODIFIED", kind: "Task", name: task.name, phase: task.phase });
    // The agent looks, and closes it.
    if (body.outcome === "done")
      setTimeout(() => {
        Object.assign(d, { state: "closed", by: "ops", note: "outline.example.com leads to the cell; the certificate renewed.", at: new Date().toISOString() });
        task.phase = "Succeeded";
        task.finishedAt = new Date().toISOString();
        c.health.findings = c.health.findings.filter((f) => f.task !== task.name);
        task.answer = { ...task.answer, summary: "**outline.example.com** leads to the cell again and its certificate renewed. Nothing is left to do." };
        tell({ type: "MODIFIED", kind: "Task", name: task.name, phase: task.phase });
      }, 6000);
    return d;
  }
  if (a === "tasks" && d === "rights" && e) {
    const task = find(c.tasks, b!, "task");
    const r = task.rights.find((x) => String(x.id) === e);
    if (!r) throw new Refused(404, `task ${b} has no request ${e} for a right`);
    if (method === "DELETE") {
      if (r.state !== "task") throw new Refused(409, `This right does not count any more | It was revoked or ran out. | Ask again if it is still needed. | raw: request ${e}, ${r.state}`);
      return Object.assign(r, { state: "taken", by: me.username, at: now });
    }
    if (r.state !== "open") throw new Refused(409, `This was decided already | Nothing waits here. | Look at it again. | raw: request ${e}, ${r.state}`);
    const state = ({ task: "task", always: "always", no: "refused" } as const)[body.answer as "task" | "always" | "no"];
    Object.assign(r, { state, by: me.username, at: now });
    if (state === "always") {
      const x = find(c.agents, r.agent, "agent");
      x.rights = [...(x.rights ?? []), { tool: r.tool, app: r.app, by: me.username, at: now }];
    }
    task.phase = "Running";
    task.startedAt = now;
    task.finishedAt = null;
    task.reply = { by: me.username, at: now, text: state === "refused" ? `${me.username} said no to your request to call ${r.tool} about app ${r.app}.` : `${me.username} gave you the right to call ${r.tool} about app ${r.app}, ${state === "task" ? "in this task only" : "in every task from now on"}.` };
    tell({ type: "MODIFIED", kind: "Task", name: task.name, phase: task.phase });
    setTimeout(() => {
      task.phase = "Succeeded";
      task.finishedAt = new Date().toISOString();
      if (r.state === "task") r.state = "ended";
      task.answer = {
        ...task.answer,
        summary: state === "refused" ? "Without a look at Nextcloud the cause stays a guess: Paperless gets no answer from it since 08:40. Open Nextcloud's page and check that its app password for Paperless still works." : "Nextcloud refused Paperless: its app password ended this morning. Make a new one in Nextcloud and enter it in Paperless; new scans then come in again.",
      };
      tell({ type: "MODIFIED", kind: "Task", name: task.name, phase: task.phase });
    }, 8000);
    return r;
  }
  if (method === "DELETE" && a === "agents" && d === "rights" && e) {
    const x = find(c.agents, b!, "agent");
    const app = query.get("app") ?? "";
    x.rights = (x.rights ?? []).filter((r) => r.tool !== e || r.app !== app);
    return x;
  }
  // A held sender (E-541): released, or the person whose mailbox spammed locked.
  if (method === "POST" && a === "mail" && b === "senders" && d && (e === "release" || e === "lock") && !f) {
    if (role !== "admin") throw new Refused(403, "only admins release or lock a sender");
    const local = d.split("@")[0];
    const h = mailGuard.held?.find((x) => x.address === local);
    if (!h) throw new Refused(404, `${d} is not held`, { code: "hold-none" });
    if (e === "lock") {
      const u = c.users.find((x) => x.username === local);
      if (!u) throw new Refused(409, `${d} is no person's mailbox: an app or a program sends as it`, { code: "sender-no-person" });
      u.active = false;
    }
    mailGuard.held = mailGuard.held?.filter((x) => x !== h);
    return { says: e === "lock" ? `${d} is locked: no sign-in, no mail passwords, and the waiting mail is gone. Mail to it still arrives.` : `${d} sends again: what waited goes out now, and the guard leaves it alone for a day.` };
  }
  // Lifting a ban (E-541): the address is in at once.
  if (method === "DELETE" && a === "protection" && b === "bans" && d) {
    if (role !== "admin") throw new Refused(403, "only admins lift a ban");
    if (!edgeBans.some((x) => x.address === d)) throw new Refused(404, `${d} is not banned`, { code: "ban-none" });
    edgeBans = edgeBans.filter((x) => x.address !== d);
    return undefined;
  }
  // A backup that began ends a little later, with what the app's others hold.
  const completes = (k: Cell["backups"][number], a: S["App"]) =>
    setTimeout(() => {
      Object.assign(k, { phase: "Completed", completedAt: new Date().toISOString(), holds: c.backups.find((x) => x.app === a.name && x.holds)?.holds });
      a.lastBackup = { name: k.name, at: k.completedAt! };
      tell({ type: "MODIFIED", kind: "Backup", name: k.name, app: a.name, phase: k.phase });
    }, 4000);

  switch (key) {
    case "GET whoami":
      if (guest) return { ...me, agentReady: undefined, outside: { company: c.company?.name || "Example GmbH", invitedBy: "Anna Weber", until: c.users.find((u) => u.username === me.username)?.leave?.at } };
      return { ...me, agentReady: ready(c), ...(role === "admin" && !ready(c) && onDuty(me.username)) };
    case "GET me/models": {
      const { ownApps, currency, spent } = c.modelsBudget;
      const closed = ownApps ? {} : { closed: "The AI models are closed to people's own apps: an admin opens them with a monthly limit per person, under Organization, Budget." };
      return { ...closed, limit: ownApps, spent: spent.people[me.username] ?? 0, currency, reached: false };
    }
    case "GET me/:name":
      // Everything a person may see (E-1215): what their apps have now, and the knowledge.
      if (b === "search") {
        const q = (query.get("q") ?? "").trim();
        if (!q) throw new Refused(400, "There is nothing to search for | The search came without a word. | Say a name or a few words of it. | raw: q is empty");
        const words = q.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter((w) => w.length > 2);
        const apps = FOUND.map((a) => ({ ...a, found: a.found.filter((f) => words.some((w) => `${f.title} ${f.text ?? ""}`.toLowerCase().includes(w))) })).filter((a) => a.found.length);
        return { apps, known: answer(c, "GET", "/v0/context", new URLSearchParams({ q, limit: "10" }), {}), unreached: words.includes("travel") ? [{ app: "forgejo", title: "Forgejo" }] : [] };
      }
      // A person's own apps (E-500).
      if (b === "own-apps") {
        const day = (d: number) => new Date(Date.now() - d * 86400e3).toISOString();
        const apps = [
          { name: "quote-calc", title: "Quote calculator", owner: me.username, phase: "Ready", url: "https://quote-calc.example-apps.com", since: day(2), reaches: ["Uses the cell's AI models, which can cost money"] },
          { name: "trip-costs", title: "Trip costs", owner: me.username, phase: "Ready", url: "https://trip-costs.example-apps.com", since: day(9), reaches: [] },
          { name: "price-watch", title: "Price watch", owner: me.username, phase: "NeedsAttention", url: "https://price-watch.example-apps.com", since: day(16), reaches: ["Reaches websites and services on the internet"] },
        ].filter((a) => !c.ended?.includes(a.name));
        const lea = c.deploys.filter((d) => d.start?.owner === "lea");
        const mine = lea.filter((d) => !d.cancelled && !["Ready", "Failed", "Cancelled"].includes(d.stage));
        const waiting = mine.filter((d) => d.asks?.length).map((d) => ({ deploy: d.name, app: d.start!.name, question: d.question ?? "", asks: d.asks! }));
        const startOf = (d: (typeof lea)[number]) => ({
          deploy: d.name,
          app: d.start!.name,
          stage: d.stage,
          summary: d.summary,
          at: d.history.at(-1)?.at ?? d.createdAt,
          ...(d.stage === "WaitingForYou" ? { question: d.question, credentials: d.credentials.filter((x) => !x.set && !x.optional) } : {}),
          held: !!d.malware?.held,
          again: ["git", "image", "app"].includes(d.input.kind),
        });
        const starting = mine.filter((d) => !d.asks?.length).map(startOf);
        const failed = lea.filter((d) => d.stage === "Failed" && !lea.some((x) => x.start?.follows === d.name)).map(startOf);
        const may = me.role === "admin" || c.ownPolicy?.who === "everyone";
        return {
          may: may && apps.length < 5,
          ...(may ? {} : { why: "Only admins start own apps in this cell. An admin can let everyone, on the Apps page under People's own apps." }),
          perPerson: 5,
          apps,
          waiting,
          starting,
          failed,
          decideAt: "https://console.cell.example.org/own",
        };
      }
      // What the caller's own apps may spend on the models (E-492).
      if (b === "models") return { limit: 10, spent: 1.2, currency: "EUR", reached: false };
      if (b === "apps") {
        const q = query.get("for")?.trim() ?? "";
        const want = asked(q);
        return c.apps
          .filter((a) => !guest || c.users.find((u) => u.username === me.username)?.apps?.includes(a.name))
          .filter((a) => a.url && !a.copyOf && (!a.owner || a.owner === me.username))
          .map((a) => ({ name: a.name, title: a.title || a.name, url: a.url!, capabilities: c.purposes[a.name]?.capabilities ?? [] }))
          .filter((a) => !q || a.capabilities.some((j) => want.includes(j.capability)) || q.toLowerCase().split(/\W+/).includes(a.name));
      }
      if (!assistants.length && !connecting && Date.now() - lastRead < 6_000)
        connecting = setTimeout(() => {
          const t = Date.now();
          assistants = [
            { id: "cell-assistant-m1", name: "Claude Code (cell) on this computer", since: new Date(t).toISOString(), lastUsed: new Date(t).toISOString() },
            { id: "cell-assistant-m2", name: "app.langdock.com", since: new Date(t - 86_400_000).toISOString(), lastUsed: new Date(t - 20 * 60_000).toISOString() },
            { id: "cell-assistant-m3", name: "chatgpt.com", since: new Date(t - 3 * 86_400_000).toISOString(), lastUsed: new Date(t - 2 * 3_600_000).toISOString() },
          ];
          connecting = undefined;
        }, 12_000);
      lastRead = Date.now();
      return ownOn() ? [...assistants, { id: `cell-assistant-${ownView().app}`, name: ownView().name ?? "Mika", since: ownView().since!, lastUsed: new Date().toISOString() }] : assistants;
    case "GET guide":
      return guide(domain);
    case "DELETE me/:name": {
      const signedOut = assistants.length;
      assistants = [];
      return { signedOut };
    }
    case "GET agents":
      return c.agents;
    case "PATCH agents/:name": {
      const { paused, model, instructions, maxTasks, askFirst, withoutKinds, withoutTools } = body as { paused?: unknown; model?: unknown; instructions?: unknown; maxTasks?: unknown; askFirst?: unknown; withoutKinds?: unknown; withoutTools?: unknown };
      if ((paused ?? model ?? instructions ?? maxTasks ?? askFirst ?? withoutKinds ?? withoutTools) === undefined) throw new Refused(400, "send paused, model, instructions, maxTasks, askFirst, withoutKinds or withoutTools");
      if ((withoutKinds !== undefined && !Array.isArray(withoutKinds)) || (withoutTools !== undefined && !Array.isArray(withoutTools))) throw new Refused(400, "withoutKinds and withoutTools are lists");
      if (askFirst !== undefined && (!Array.isArray(askFirst) || askFirst.some((k) => k !== "update" && k !== "restart" && k !== "call"))) throw new Refused(400, "askFirst holds update, restart or call");
      if ((paused !== undefined && typeof paused !== "boolean") || (model !== undefined && typeof model !== "string") ||
        (instructions !== undefined && typeof instructions !== "string") || (maxTasks !== undefined && (!Number.isInteger(maxTasks) || (maxTasks as number) < 1 || (maxTasks as number) > 20)))
        throw new Refused(400, "paused true or false, model and instructions text, maxTasks 1 to 20");
      const a = find(c.agents, b!, "agent");
      if (paused === true) a.paused = true;
      else if (paused === false) delete a.paused;
      if (model === "") delete a.model;
      else if (typeof model === "string") a.model = model;
      if (typeof instructions === "string") a.instructions = instructions;
      if (typeof maxTasks === "number") a.maxTasks = maxTasks;
      if (Array.isArray(askFirst)) a.askFirst = [...new Set(askFirst as string[])];
      if (Array.isArray(withoutKinds)) a.withoutKinds = [...new Set(withoutKinds as string[])];
      if (Array.isArray(withoutTools)) a.withoutTools = [...new Set(withoutTools as string[])];
      return a;
    }
    case "GET remote-agents":
      return c.remoteAgents;
    case "PUT remote-agents/:name": {
      const { url, description = "", agents = [], token } = body as { url?: unknown; description?: unknown; agents?: unknown; token?: unknown };
      if (typeof url !== "string" || !url.startsWith("https://") || typeof description !== "string" || !Array.isArray(agents) || (token !== undefined && typeof token !== "string"))
        throw new Refused(400, "url: the agent's A2A endpoint, https; description, agents and token as the API takes them");
      const i = c.remoteAgents.findIndex((r) => r.name === b);
      const old = c.remoteAgents[i];
      // No token keeps the saved one while the URL stays; an empty one drops it.
      const r = { name: b!, url, description, agents: agents.map(String), credential: token === undefined ? !!old?.credential && old.url === url : token !== "" };
      if (i < 0) c.remoteAgents.push(r);
      else c.remoteAgents[i] = r;
      return r;
    }
    case "DELETE remote-agents/:name":
      c.remoteAgents.splice(c.remoteAgents.indexOf(find(c.remoteAgents, b!, "remote agent")), 1);
      return undefined;
    case "GET mcp-servers":
      return c.mcpServers;
    case "PUT mcp-servers/:name": {
      const { url, description = "", agents = [], readOnly = [], token, version = "" } = body as { url?: unknown; description?: unknown; agents?: unknown; readOnly?: unknown; token?: unknown; version?: unknown };
      if (typeof url !== "string" || !url.startsWith("https://") || typeof description !== "string" || !Array.isArray(agents) || !Array.isArray(readOnly) || (token !== undefined && typeof token !== "string"))
        throw new Refused(400, "url: the server's MCP endpoint, https; description, agents, readOnly and token as the API takes them");
      const i = c.mcpServers.findIndex((r) => r.name === b);
      const old = c.mcpServers[i];
      if (version !== (old?.version ?? "")) throw new Refused(409, `Someone changed this at the same time | You now see how ${b} stands. | Look at it again, then save.`);
      const r = { name: b!, url, description, agents: agents.map(String), readOnly: readOnly.map(String), credential: token === undefined ? !!old?.credential && old.url === url : token !== "", version: String(Number(old?.version ?? 0) + 1) };
      if (i < 0) c.mcpServers.push(r);
      else c.mcpServers[i] = r;
      return r;
    }
    case "DELETE mcp-servers/:name":
      c.mcpServers.splice(c.mcpServers.indexOf(find(c.mcpServers, b!, "MCP server")), 1);
      return undefined;
    case "GET mcp-servers/:name/tools":
      find(c.mcpServers, b!, "MCP server");
      return { tools: c.mcpTools[b!] ?? [] };
    // The setup in a deploy's words (E-361), as the API derives it from the manifest.
    case "GET apps": {
      const q = query.get("for")?.trim() ?? "";
      const want = asked(q);
      return c.apps
        .filter((a) => !q || c.purposes[a.name]?.capabilities.some((j) => want.includes(j.capability)) || (c.purposes[a.name] && q.toLowerCase().split(/\W+/).includes(a.name)))
        .map((a) => ({ ...withSetup(a), adapted: adaptedOf(a.name), catalog: catalogOf(c, a), ...(c.purposes[a.name] ? { purpose: c.purposes[a.name] } : {}), ...(c.malware[a.name]?.open ? { badPackage: true } : {}) }));
    }
    case "GET apps/:name": {
      const a = find(c.apps, b!, "app");
      return { ...withSetup(a), adapted: adaptedOf(a.name), catalog: catalogOf(c, a), ...(c.malware[a.name] ? { malware: c.malware[a.name], badPackage: !!c.malware[a.name]!.open } : {}), ...(c.vulns[a.name] ? { vulnerabilities: c.vulns[a.name]!.check } : {}), ...(c.purposes[a.name] ? { purpose: c.purposes[a.name] } : {}) };
    }
    // Changed copies of a project, and the private repositories the cell may read (E-497 to E-499).
    case "GET apps/:name/adaptation":
      return adaptation(c, find(c.apps, b!, "app").name);
    case "PUT apps/:name/adaptation": {
      const r = body as S["AdaptationRequest"];
      const v = adaptation(c, find(c.apps, b!, "app").name);
      if (r.keeper) return keep(c, b!, r.keeper);
      const project = r.project ?? v.project;
      if (!project) throw new Refused(400, "project: say which project this is a copy of, its host does not know");
      const deploy: Cell["deploys"][number] = {
        name: `${b}-${Math.random().toString(36).slice(2, 6)}`, input: { kind: "git", url: r.url ?? v.copy?.url, ref: "main" }, requester: { kind: "Human", name: me.username }, cancelled: false, revision: 0,
        stage: "Reading", summary: "", manifest: null, history: [{ stage: "Reading", at: now }], createdAt: now, credentials: [],
        start: { by: me.username, at: now, name: b!, mode: "company", appUID: `uid-${b}`, imageOnly: true }, adapts: { project, keeper: me.username }, updates: { follow: "releases" },
      };
      c.deploys.unshift(deploy);
      if (b === "vikunja") again(c, deploy, () => tell({ type: "MODIFIED", kind: "Deploy", name: deploy.name }));
      return deploy;
    }
    // Its own repository instead of the catalog (E-641): read, built, then the person's yes.
    case "PUT apps/:name/source": {
      const app = find(c.apps, b!, "app");
      const r = body as S["SourceRequest"];
      const follow = r.follow ?? "releases";
      if (r.url.includes("empty")) throw new Refused(400, "This project publishes no releases | There are no versions like v1.4.0. | Follow every change instead.");
      if (c.deploys.some((x) => x.start?.name === b && x.start.switch === "Now" && !["Ready", "Failed", "Cancelled"].includes(x.stage))) throw new Refused(409, `app ${b} is being switched already`);
      const major = Number(app.version.split(".")[0]);
      const ref = r.ref ?? (follow === "releases" ? `v${major}.99.0` : "main");
      const deploy: Cell["deploys"][number] = {
        name: `${b}-${Math.random().toString(36).slice(2, 6)}`, input: { kind: "git", url: r.url, ref }, requester: { kind: "Human", name: me.username }, cancelled: false, revision: 0,
        stage: "Reading", summary: "", manifest: null, history: [{ stage: "Reading", at: now }], createdAt: now, credentials: [],
        start: { by: me.username, at: now, name: b!, mode: "company", appUID: app.uid, switch: "Now" }, ...(follow === "hold" ? {} : { updates: { follow, ...(r.apply ? { apply: r.apply } : {}), ...(follow === "releases" ? { since: ref } : {}) } }),
      };
      c.deploys.unshift(deploy);
      const step = (after: number, stage: typeof deploy.stage, more: () => void = () => {}) =>
        setTimeout(() => {
          deploy.stage = stage;
          deploy.history.push({ stage, at: new Date().toISOString() });
          more();
          tell({ type: "MODIFIED", kind: "Deploy", name: deploy.name });
        }, after);
      step(1500, "Build", () => (deploy.detected = { kind: "manifest", path: "cell.yaml" }));
      step(4000, "WaitingForApproval", () => {
        const change = asks(b!, "update", `${deploy.name}-update`, {
          risk: "medium", revision: `${b}-uid/1`, editable: false,
          reason: `Takes ${b} from its repository ${r.url} at ${ref} from now on. Its data, settings, addresses and who may open it stay. It then ${follow === "releases" ? "follows each new release" : follow === "commits" ? "follows every new commit" : "holds its version"}.`,
          patch: { version: ref.replace(/^v/, ""), source: { image: { repository: `registry.cell/${b}` } } },
        });
        c.changes.unshift(change);
        deploy.change = change.name;
      });
      return deploy;
    }
    case "DELETE apps/:name/adaptation":
      if (adaptation(c, b!).state === "none") throw new Refused(409, `${b} runs unchanged | There are no changes of yours to undo. | Nothing to do here.`);
      original(c, b!);
      tell({ type: "MODIFIED", kind: "App", name: b! });
      return undefined;
    case "GET git-access":
      return gitAccess(query.get("url") ?? "");
    case "PUT git-access":
      return gitAccess(String(body.url), body as { token?: string });
    case "DELETE git-access":
      forgetAccess(query.get("url") ?? "");
      return undefined;
    // What the apps are for (E-464).
    case "GET capabilities":
      return map(c.apps, c.purposes);
    case "PUT apps/:name/capabilities": {
      const was = c.purposes[find(c.apps, b!, "app").name]!;
      const of = was.basis === "person" ? (was.read ?? []) : was.capabilities;
      c.purposes[b!] = { basis: "person", capabilities: jobs(...(body.capabilities as S["Capability"][])), gaps: was.gaps, by: me.username, at: now, ...(of.length ? { read: of } : {}) };
      return c.purposes[b!];
    }
    case "DELETE apps/:name/capabilities":
      find(c.apps, b!, "app");
      c.purposes[b!] = unsaid(b!);
      return c.purposes[b!];
    // The check for malicious packages (E-463).
    case "GET malware":
      return {
        index: { refreshed: new Date(Date.now() - 7 * 3600_000).toISOString(), entries: 243_538, stale: false },
        checked: new Date(Date.now() - 6 * 3600_000).toISOString(),
        testPackage: "cell-malware-test-package",
        apps: c.apps
          .filter((a) => !a.copyOf && !["orders", "reports"].includes(a.name)) // databases on their own
          .map((a) => ({ app: a.name, title: a.title || a.name, cutOff: a.cutOff, malware: c.malware[a.name] }))
          .sort((x, y) => Number(y.cutOff) - Number(x.cutOff) || x.app.localeCompare(y.app)),
      };
    // The scan for known holes (E-606).
    case "GET vulnerabilities": {
      const only = query.get("app") ?? "";
      const min = query.get("min") || "high";
      const rank = ["unknown", "low", "medium", "high", "critical"];
      if (!rank.includes(min)) throw new Refused(400, `min "${min}" is no severity`);
      const serious = (x?: S["VulnCheck"]) => (x?.fixable?.critical ?? 0) * 1000 + (x?.fixable?.high ?? 0);
      const apps = c.apps
        .filter((a) => !a.copyOf && !["orders", "reports"].includes(a.name) && (!only || a.name === only))
        .map((a) => {
          const v = c.vulns[a.name];
          return {
            app: a.name,
            title: a.title || a.name,
            takesUpdates: (a.spec as { autoUpdate?: boolean }).autoUpdate === true,
            ...(v ? { check: v.check } : {}),
            ...(only && v ? { vulnerabilities: v.list.filter((x) => rank.indexOf(x.severity) >= rank.indexOf(min)) } : {}),
          };
        })
        .sort((x, y) => serious(y.check) - serious(x.check) || x.app.localeCompare(y.app));
      if (only && !apps.length) throw new Refused(404, `No app ${only} whose images are scanned`);
      return { database: vulnDatabase(), apps, limits: vulnLimits };
    }
    // The malware scanner for files and mail (E-470). MOCK_SCANNER shows
    // another phase of it: idle, noRoom, starting, down, old or off.
    case "GET quarantine":
      return c.quarantine;
    case "PUT malware/:name": {
      const s = c.quarantine.scanner;
      const mode = (s.mode = body.mode as S["MalwareScanner"]["mode"]);
      // The operator follows a little later.
      setTimeout(() => {
        if (s.mode !== mode) return;
        scanner(s, mode === "off" ? "off" : s.phase === "off" || mode === "on" ? "starting" : s.phase);
        if (s.phase === "starting") setTimeout(() => s.phase === "starting" && scanner(s, "on"), 8000);
      }, 5000);
      return c.quarantine;
    }
    case "POST quarantine/:name/release":
    case "DELETE quarantine/:name": {
      const f = c.quarantine.finds.find((x) => x.id === b);
      if (!f) throw new Refused(404, "This file is not locked away any more | It was released, or deleted for good after 30 days. | Nothing to do here.");
      const sends = method === "POST" && f.kind === "mail" && !f.sent && f.kept;
      Object.assign(f, { state: method === "POST" ? "released" : "deleted", by: me.username, decided: now, kept: method === "POST" && f.kind === "file" && f.kept });
      return { find: f, ...(method === "POST" ? { delivered: sends } : {}) };
    }
    // The sensor for apps that run (E-515 to E-518).
    case "GET alerts": {
      const only = query.get("app");
      return {
        machines: c.nodes.length,
        watched: c.nodes.length,
        alerts: c.sensor.alerts.filter((x) => !only || x.app === only).map((x) => sensed(c, x)),
        allowed: c.sensor.allowed.filter((x) => !only || x.app === only),
      };
    }
    case "GET alerts/:name": {
      const x = find(c.sensor.alerts, b!, "alert");
      return { alert: sensed(c, x), others: c.sensor.alerts.filter((o) => o.app === x.app && o.name !== x.name).map((o) => sensed(c, o)) };
    }
    case "POST alerts/:name/decide": {
      const x = find(c.sensor.alerts, b!, "alert");
      const verdict = body.verdict as "harmless" | "malicious";
      if (verdict !== "harmless" && verdict !== "malicious") throw new Refused(400, "an admin's verdict is harmless or malicious");
      Object.assign(x, { verdict, reason: `An admin judged it ${verdict}`, sortedAt: now, decidedBy: me.username });
      if (verdict === "malicious") {
        const a = find(c.apps, x.app, "app");
        if (a.cutOff) throw new Refused(409, `${a.name} is disconnected already | Nobody opens it, and it reaches nothing. | Look at it on its page, then put it back or remove it.`);
        a.cutOff = true;
        const cr = { ...c.changes.find((y) => y.action === "isolate")!, name: `${a.name}-isolate-1`, app: a.name, reason: "An admin judged it malicious", requester: { kind: "Human" as const, name: me.username }, approval: { required: true, decision: "Approved" as const, by: me.username, at: now }, createdAt: now, startedAt: now, finishedAt: now, backup: "none" };
        c.changes.unshift(cr);
        Object.assign(x, { state: "cut", cut: cr.name, toldAt: now });
      } else x.state = "harmless";
      return sensed(c, x);
    }
    case "PUT apps/:name/sensor": {
      const a = find(c.apps, b!, "app");
      const rules = [...new Set((body.allowed as S["SensorRule"][] | undefined) ?? [])].sort();
      c.sensor.allowed = c.sensor.allowed.filter((x) => x.app !== a.name);
      if (rules.length) c.sensor.allowed.push({ app: a.name, title: a.title || a.name, rules });
      return { app: a.name, title: a.title || a.name, rules };
    }
    case "POST apps/:name/reconnect": {
      const a = find(c.apps, b!, "app");
      for (const x of c.sensor.alerts) if (x.app === a.name && x.state === "cut") x.state = "back";
      const m = c.malware[a.name];
      if (!a.cutOff) throw new Refused(409, `${a.name} is not disconnected | There is nothing to put back. | Look at it on its page; someone may have decided already.`);
      if (m?.open && !String(body.reason ?? "").trim()) throw new Refused(400, "One sentence is missing | Others should see later why this was safe. | Say in a few words why it is a false alarm.");
      if (m) c.malware[a.name] = { ...m, open: 0, found: m.found.map((f) => ({ ...f, accepted: true })) };
      a.cutOff = false;
      const cr = { ...c.changes.find((x) => x.action === "isolate")!, name: `${a.name}-reconnect-1`, app: a.name, action: "reconnect" as const, reason: "Put back on the network", requester: { kind: "Human" as const, name: me.username }, approval: { required: true, decision: "Approved" as const, by: me.username, at: now }, createdAt: now, startedAt: now, finishedAt: now, backup: undefined };
      c.changes.unshift(cr);
      return cr;
    }
    case "POST deploys/:name/malware/replace":
    case "POST deploys/:name/malware/accept": {
      const x = find(c.deploys, b!, "deploy");
      const m = x.malware;
      if (!m?.open) throw new Refused(409, `deploy ${x.name} has no find to decide on`);
      const goOn = (note: string) => {
        x.stage = "Build";
        x.summary = note;
        x.history.push({ stage: "Build", at: new Date().toISOString(), note });
      };
      if (e === "accept") {
        x.malware = { ...m, open: 0, held: false, found: m.found.map((f) => ({ ...f, accepted: true })), decision: { by: me.username, at: now, reason: String(body.reason) } };
        goOn(`${me.username} let it go on: ${String(body.reason)}`);
        return x;
      }
      const replacement = { by: me.username, at: now, task: "package-office-b7m1", edits: [], state: "working" as const, status: "The agent looks for a replacement." };
      x.malware = { ...m, replacement };
      setTimeout(() => {
        x.malware = {
          ...m, at: new Date().toISOString(), packages: 409, found: [], open: 0, held: false,
          replacement: {
            ...replacement, state: "made", status: "",
            why: "`colour-logger-demo` only printed colored log lines. I replaced it with **pino**, which most Node.js projects use for logs, and changed the one file that calls it.",
            edits: [
              { path: "package.json", find: '"colour-logger-demo": "^2.1.0"', replace: '"pino": "^9.5.0"' },
              { path: "src/log.js", find: 'import { logger } from "colour-logger-demo";\nexport const log = logger();', replace: 'import pino from "pino";\nexport const log = pino();' },
              { path: "package-lock.json", remove: true },
            ],
          },
        };
        goOn("The packages it brings are fine now: it goes on.");
      }, 6000);
      return x;
    }
    case "GET apps/:name/backups":
      return c.backups.filter((x) => x.app === b);
    case "GET backups":
      return c.backups.filter((x) => !query.get("batch") || x.batch === query.get("batch"));
    case "POST backups": {
      const named = Array.isArray(body.apps) ? body.apps.map(String) : [];
      const pick = named.length ? c.apps.filter((a) => named.includes(a.name)) : c.apps;
      const batch = `batch-${Date.now()}`;
      const made = pick
        .filter((a) => !a.owner && !a.copyOf)
        .map((a) => ({ name: `${a.name}-${Date.now()}`, app: a.name, reason: `manual, by anna, ${named.length ? `${pick.length} apps` : "all apps"} at once`, phase: "Running" as const, createdAt: new Date().toISOString(), completedAt: null, batch }));
      c.backups.unshift(...made);
      for (const k of made) completes(k, find(c.apps, k.app, "app"));
      return { batch, backups: made, skipped: pick.filter((a) => a.owner || a.copyOf).map((a) => ({ app: a.name, reason: a.owner ? "it is personal: the platform keeps no backups of it" : "it is a copy and reads its original's backups" })) };
    }
    // A restore, a restore to a minute (E-534) and a copy from a backup
    // (E-318): each a change that waits for a person's yes.
    case "POST apps/:name/restore":
    case "POST apps/:name/copy":
    case "POST apps/:name/database/restore": {
      const a = find(c.apps, b!, "app");
      const copy = d === "copy";
      const minute = d === "database" ? String(body.at ?? "") : "";
      if (d === "database" && !(Date.parse(minute) > Date.now() - 30 * 864e5 && Date.parse(minute) < Date.now()))
        throw new Refused(409, `${a.title} reaches back to the last 30 days only`, { code: "outside-window", detail: "Pick a minute inside the spans listDatabases names.", next: [], evidence: "/v0/databases" });
      const pick = d === "database" ? undefined : String(body.backup ?? "") || c.backups.find((x) => x.app === a.name && x.phase === "Completed")?.name;
      if (pick !== undefined && !c.backups.some((x) => x.name === pick && x.app === a.name && x.phase === "Completed")) throw new Refused(404, `${a.name} has no completed backup ${pick}`);
      // One file of the backup (E-570): it comes back beside the original.
      const file = d === "restore" && typeof body.path === "string" ? body.path : "";
      const day = pick ? (c.backups.find((x) => x.name === pick)!.completedAt ?? now).slice(0, 10) : "";
      const fit = copy ? weigh(c, { apps: [{ copyOf: a.name }] }).wishes[0]! : undefined;
      if (fit?.fits === "no" && !body.whenRoom) throw new Refused(409, `There is no room for ${a.title} (copy) yet`, { code: "no-room", detail: `${fit.why} Nothing was installed.`, ways: ways(c) });
      const ch = asks(copy ? `${a.name}-copy` : a.name, copy ? "install" : "restore", `${a.name}-${copy ? "copy" : "restore"}-${Math.random().toString(36).slice(2, 7)}`, {
        reason: String(body.reason || (copy ? "look into a backup" : "restore the data")),
        risk: file ? "low" : "high",
        ...(pick ? { restores: pick } : {}),
        ...(file ? { path: file, output: file.includes("Invoice") ? file : file.replace(/(\.[^./]+)?$/, (ext) => ` (${day})${ext}`) } : {}),
        ...(minute ? { at: minute.replace(/:\d\d(\.\d+)?Z$/, ":00Z") } : {}),
        ...(fit?.fits === "no" ? { phase: "Pending" as const, waitsFor: "no-room" as const, message: `Waits for room. ${fit.why}`, approval: { required: true, decision: "Approved" as const, by: me.username, at: now } } : {}),
      });
      c.changes.unshift(ch);
      // The copy shows at once, so Storage's clean up has something to remove.
      if (copy && pick && fit?.fits !== "no" && !c.apps.some((x) => x.name === ch.app)) c.apps.push({ ...a, name: ch.app, title: `${a.title} (copy)`, copyOf: { app: a.name, backup: pick } });
      tell({ type: "ADDED", kind: "ChangeRequest", name: ch.name, app: ch.app, phase: ch.phase });
      return ch;
    }
    // A restart (E-552's app page): a change that waits for a yes, as the restore does.
    case "POST apps/:name/restart": {
      const a = find([...c.apps, { name: "price-watch" }], b!, "app");
      return add(c, asks(a.name, "restart", `${a.name}-restart-${Math.random().toString(36).slice(2, 7)}`, { reason: String(body.reason ?? "") }));
    }
    // A backup now is no change: it starts at once and ends a little later.
    case "POST apps/:name/backups": {
      const a = find(c.apps, b!, "app");
      const k: Cell["backups"][number] = { name: `${a.name}-now-${Math.random().toString(36).slice(2, 7)}`, app: a.name, phase: "Running", createdAt: now, completedAt: null, reason: String(body.reason ?? "backed up from the console") };
      c.backups.unshift(k);
      completes(k, a);
      return k;
    }
    // What changed in an app's files since a backup (E-570): admins only;
    // the first look takes two seconds, the files are made up per app.
    case "GET backups/:name/changes":
    case "POST backups/:name/changes": {
      if (role !== "admin") throw new Refused(403, "only admins read the names of an app's files");
      const k = find(c.backups, b!, "backup");
      const newest = c.backups.find((x) => x.app === k.app && x.phase === "Completed")!;
      const base = { backup: k.name, since: k.completedAt ?? k.createdAt, files: [], cut: false };
      if (newest.name === k.name) return { ...base, state: "newest" } satisfies S["BackupChanges"];
      const asked = lookedAt.get(k.name);
      if (!asked && method === "GET") return { ...base, state: "none", to: newest.name, until: newest.completedAt ?? newest.createdAt } satisfies S["BackupChanges"];
      if (!asked) lookedAt.set(k.name, Date.now());
      if (Date.now() - (asked ?? Date.now()) < 2000) return { ...base, state: "looking", to: newest.name, until: newest.completedAt ?? newest.createdAt } satisfies S["BackupChanges"];
      return { ...base, state: "listed", to: newest.name, until: newest.completedAt ?? newest.createdAt, at: new Date(asked!).toISOString(), files: changedFiles(k.app) } satisfies S["BackupChanges"];
    }
    case "PUT backups/:name/keep":
    case "DELETE backups/:name/keep": {
      const k = find(c.backups, b!, "backup");
      if (method === "PUT" && k.phase !== "Completed") throw new Refused(409, `This backup was not finished | It would be of no use later. | Keep another night, or back up now (createBackup) | raw: backup ${k.name}`);
      k.keep = method === "PUT";
      k.kept = k.keep;
      return k;
    }
    case "GET apps/:name/events":
      return c.events[b!] ?? [];
    case "GET apps/:name/pods":
      return c.pods[b!] ?? [];
    case "GET apps/:name/first-sign-in": {
      // What the platform took over of each app's first sign-in (E-420).
      const a = find(c.apps, b!, "app");
      return { way: a.firstSignIn.way, pending: a.firstSignIn.pending, values: c.signIns[a.name]?.values ?? [], ...(c.signIns[a.name]?.problem ? { problem: c.signIns[a.name]!.problem } : {}) };
    }
    case "POST apps/:name/first-sign-in/done": {
      const a = find(c.apps, b!, "app");
      if (!a.firstSignIn.pending) throw new Refused(409, `The setup is done already | ${a.name} does not wait for anything. | Open it on its page.`);
      return add(c, asks(a.name, "update", `${a.name}-update-mock-${c.changes.length}`, { reason: "setup done: open the app to the people its access names", patch: { firstSignIn: { pending: null } } }));
    }
    case "POST apps/:name/first-sign-in/password": {
      // A new password for its admin (E-635), by the app's own command.
      const a = find(c.apps, b!, "app");
      if (!a.firstSignIn.reset) throw new Refused(409, `The platform does not know how ${a.title} sets a new admin password.`);
      return add(c, asks(a.name, "password", `${a.name}-password-mock-${c.changes.length}`, { reason: "a new password for its admin" }));
    }
    case "GET apps/:name/logs":
      return Array.from({ length: 40 }, (_, i) => logLine(b!, Date.now() - (40 - i) * 7000, i, query.get("previous") === "true")).join("\n");
    case "GET apps/:name/usage":
      return marked(c, { ...reach(usage(end(query), query.get("range") ?? "24h", b === "nextcloud" ? 0.5 : 0.08, (b === "nextcloud" ? 470 : 180) * 1024 ** 2), !!c.sample), ...(b === "nextcloud" ? { memoryRequest: 512 * 1024 ** 2, memoryLimit: 1024 ** 3, cpuRequest: 0.5, cpuLimit: 2 } : { memoryRequest: 128 * 1024 ** 2 }) }, `app/${b}`, query);
    case "GET nodes":
      return machines(c.nodes);
    case "GET health":
      return held(c);
    case "PUT nodes/:name/planned": {
      const n = find(c.nodes, b!, "machine");
      const until = Date.parse(String(body.until));
      if (!(until > Date.now()) || until - Date.now() > 24 * 3600_000) throw new Refused(400, "until: a time in the next 24 hours");
      n.planned = { kind: "window", until: new Date(until).toISOString(), by: me.username };
      return n;
    }
    case "DELETE nodes/:name/planned": {
      const n = find(c.nodes, b!, "machine");
      if (n.planned?.kind === "window") n.planned = undefined;
      return n;
    }
    case "PATCH nodes/:name": {
      const n = find(c.nodes, b!, "machine");
      if (typeof body.site === "string") n.site = body.site.trim() || undefined;
      if (typeof body.trusted === "boolean") n.trusted = body.trusted;
      return n;
    }
    case "PUT apps/:name/reach": {
      // From where an app opens (E-528): a change like any other; an app
      // with ports answers the internet past its web address.
      const a = find(c.apps, b!, "app");
      const ports = (a.spec as { access?: { ports?: { port: number }[] } }).access?.ports ?? [];
      if (body.reach === a.reach)
        throw new Refused(409, `${a.title} already opens to ${String(body.reach)}`, { code: "reach-same", detail: "Nothing to change.", next: [{ text: "Choose another reach.", operation: "setReach" }] });
      if (body.reach === "network" && ports.length)
        throw new Refused(409, `${a.title} answers the internet past its web address`, {
          code: "reach-open-ports",
          detail: `${a.title} takes ${ports.map((p) => `port ${p.port}`).join(", ")} on the cell's address for its devices and calls; the limit to the company network covers only the web, so it would stay open there.`,
          next: [{ text: "Take those away first, in its setup.", operation: "setAppSetup" }, { text: "Or let only people signed in to the cell open its web address.", operation: "setReach" }],
        });
      body.patch = { access: { reach: body.reach } };
    }
    // falls through: the change is recorded as an update
    case "PUT apps/:name/access":
      if (key === "PUT apps/:name/access") {
        const done = letIn(c, find(c.apps, b!, "app"), body as S["AccessChange"]);
        if (Array.isArray(done)) body.patch = { access: { groups: done } };
        else return done;
      }
    // falls through
    case "PUT apps/:name/setup":
    case "PATCH apps/:name": {
      const a = find(c.apps, b!, "app");
      const closed = officeClosed(body.patch, c.nodes.flatMap((n) => [n.address, n.address6 ?? ""]));
      if (closed) throw new Refused(400, `needs.outbound: ${closed}`);
      // A new secret comes with its value, or takes over a setting's (E-800).
      const bare = ((body.setup as S["DeploySetup"] | undefined)?.secrets ?? []).find((x) => !x.remove && !x.optional && !a.credentials.some((k) => k.name === x.name) && !(body.values as Record<string, string> | undefined)?.[x.name] && x.name !== "HOSTING_ACCESS");
      if (bare) throw new Refused(400, `${bare.name} has no value yet | ${a.name} would stop and wait for it. | Enter it with the name.`);
      // Another version is read at the registry first (E-417). The mock
      // registry has no tag ending in .9 and does not answer for one in .8.
      const asked = key === "PATCH apps/:name" ? (body.patch as Record<string, unknown> | undefined) : undefined;
      const repo = (a.spec as { source?: { image?: { repository?: string } } }).source?.image?.repository;
      if (asked && typeof asked.version === "string" && repo) {
        const v = asked.version;
        if (v.endsWith(".9")) throw new Refused(409, `The registry has no image for version ${v} that the cell can read. Check the version's tag at the registry; nothing changed. (image: ${repo} has no manifests/${v})`);
        if (v.endsWith(".8")) throw new Refused(502, `The registry did not answer for version ${v}: nothing changed, try again in a minute. (registry ${repo.split("/")[0]}: 503 Service Unavailable)`);
        body.patch = { ...asked, digests: { [v]: mockDigest(`${repo}:${v}`) } };
      }
      const ch = asks(a.name, "update", `${a.name}-update-mock-${c.changes.length}`, { reason: String(body.reason ?? ""), risk: "high", patch: (body.patch as Record<string, unknown> | undefined) ?? null });
      // The owner's own change is theirs to decide and runs at once (E-190).
      const net = (body.setup as S["DeploySetup"] | undefined)?.internet;
      if (a.owner === me.username && net) {
        const spec = a.spec as { needs?: Record<string, unknown> };
        spec.needs = { ...spec.needs, internet: net.use };
        Object.assign(ch, { phase: "Succeeded", patch: { needs: { internet: net.use } }, approval: { required: true, decision: "Approved", by: "policy:personal", at: ch.createdAt }, finishedAt: ch.createdAt });
      }
      return add(c, ch);
    }
    case "GET hosting":
      return process.env.MOCK_HOSTED ? { plan: { name: "Example Hosting", url: "https://hosting.example/account", machine: { price: 59, currency: "EUR", disk: 240 * 2 ** 30 }, books: true } } : {};
    case "GET bookings":
      return bookings();
    case "POST bookings":
      if (role !== "admin") throw new Refused(403, "admins only");
      return book(me.username, body.memory ? "What you picked needs more memory than is free." : "Memory is 86 % promised to apps, and a cell should stay under 80 %.");
    case "POST bookings/:name":
      if (role !== "admin") throw new Refused(403, "admins only");
      return askBudget(me.username);
    case "DELETE bookings/:name":
      if (role !== "admin") throw new Refused(403, "admins only");
      return endBudget();
    // What takes the disks' room, and what removed apps left (E-564).
    case "GET storage": {
      const apps = c.apps
        .filter((a) => a.data && a.data.volumes > 0)
        .map((a, i) => {
          const copies = a.data!.secondCopy === "On" ? 2 : 1;
          const base = (a.spec.needs as { database?: { size?: string } } | undefined)?.database;
          const db = base ? roomOf(base.size ?? "1Gi") * 0.4 : 0;
          const kept = fileRoom().apps.find((x) => x.app === a.name)?.bytes ?? 0;
          return { app: a.name, files: Math.round(Math.max(roomOf(a.data!.size) - (base ? roomOf(base.size ?? "1Gi") : 0), 0) * Math.max(0.1, 0.7 - i * 0.08) * copies) + kept, database: Math.round(db * copies) };
        })
        .map((u) => {
          const a = c.apps.find((x) => x.name === u.app)!, kept = fileRoom().apps.find((x) => x.app === u.app)?.bytes ?? 0, runs = c.nodes.filter((n) => n.apps.includes(a.name)).map((n) => n.name);
          const at = a.data!.secondCopy === "On" && a.data!.machines?.length ? a.data!.machines : runs.slice(0, 1), on = new Map(at.map((m) => [m, (u.files + u.database - kept) / at.length]));
          if (kept) on.set(fileRoom().machine, (on.get(fileRoom().machine) ?? 0) + kept);
          return { ...u, on: [...on].map(([machine, bytes]) => ({ machine, bytes: Math.round(bytes) })) };
        })
        .sort((x, y) => y.files + y.database - (x.files + x.database));
      return { measured: true, apps, leftovers: c.sample ? [] : leftovers, files: fileRoom(), ...(!c.sample && c.nodes.some((n) => n.name === "m1") && { assistants: { on: [{ machine: "m1", bytes: 11 * 2 ** 30 }] } }) };
    }
    case "PUT storage/:name": {
      if (role !== "admin") throw new Refused(403, "admins only");
      fileLimit = Number(body.limit);
      return fileRoom();
    }
    case "DELETE leftovers/:name": {
      if (role !== "admin") throw new Refused(403, "admins only");
      if (c.apps.some((a) => a.name === b)) throw new Refused(409, `This data is still in use | ${b} runs with it. | Remove the app together with its data if you need neither.`);
      if (!leftovers.some((l) => l.app === b)) throw new Refused(404, `There is no such data any more | Nothing of ${b} is left here. | Its backups may still hold it (listBackups)`);
      // Recorded waiting; the page's confirm approves it, and the data goes.
      const left = leftovers.find((l) => l.app === b)!;
      leftovers = leftovers.filter((l) => l.app !== b);
      return add(c, asks(b!, "remove", `${b}-remove-${Math.random().toString(36).slice(2, 7)}`, { deleteData: true, risk: "high", mayDecide: role === "admin", reason: `delete the data ${b} left when it was removed; ${left.backup ? "its newest backup stays" : "no backup holds it, so it is gone for good"}` }));
    }
    case "GET extras":
      return listExtras(c);
    case "PUT extras/:name": {
      const x = extras.find((e) => e.name === b);
      if (!x) throw new Refused(404, `no extra "${b}": voice-input or read-aloud`);
      const mode = (x.mode = body.mode as S["Extra"]["mode"]);
      x.chosen = true;
      // The operator follows a little later.
      setTimeout(() => {
        if (x.mode !== mode) return;
        x.phase = mode === "off" ? "off" : "on";
        x.why = undefined;
      }, 4000);
      return listExtras(c);
    }
    case "GET capacity": {
      const ready = c.nodes.filter((n) => n.ready && !n.leaving);
      const memory = ready.reduce((s, n) => s + n.memory, 0);
      const cpu = ready.reduce((s, n) => s + n.cpu, 0);
      const disk = ready.reduce((s, n) => s + n.disk, 0);
      const used = ready.reduce((s, n) => s + (n.diskUsed ?? 0), 0);
      const { size, free } = memoryOf(c);
      return {
        ...(c.sample || process.env.MOCK_ROOM ? { enough: true, summary: "The machines have room.", memory: { size, reserved: size - free, peak: size - free }, cpu: { size: cpu, reserved: 0.1 * cpu, peak: 0.1 * cpu }, disk: { size: disk, used, growth: 0 }, reasons: [] } : {
        enough: false,
        summary: "Add a machine with at least 16 GB of memory. If m2 failed, nextcloud and outline would not fit on the other machines: 16 GB of memory short.",
        memory: { size: memory, reserved: 0.55 * memory, peak: 0.71 * memory },
        cpu: { size: cpu, reserved: 0.2 * cpu, peak: 0.45 * cpu },
        disk: { size: disk, used, images: 9 * 2 ** 30, growth: 1.6 * 2 ** 30 },
        add: { memory: 16 * 2 ** 30 },
        spare: { machine: "m2", apps: ["nextcloud", "outline"], short: 16 * 2 ** 30 },
        reasons: ["If m2 failed, nextcloud and outline would not fit on the other machines: 16 GB of memory short."],
        }),
      };
    }
    case "GET nodes/:name/removal": {
      const n = find(c.nodes, b!, "machine");
      if (n.role === "server") return { machine: n.name, refusal: `${n.name} is the cell's server: the cell does not run without it`, apps: [], data: 0, minutes: 0, risks: [] };
      const others = c.nodes.filter((o) => o.name !== n.name && o.ready && !o.leaving).map((o) => o.name);
      const data = n.diskUsed ?? 0;
      return {
        machine: n.name,
        apps: n.apps.map((a) => ({ name: a, to: others })),
        data,
        minutes: 2 + Math.floor(data / (30 * 2 ** 20) / 60),
        risks: n.apps.length ? ["Each app on it restarts once on another machine: about a minute without it.", `${n.apps[0]} has no backup yet.`] : [],
      };
    }
    case "POST nodes/:name/removal": {
      const n = find(c.nodes, b!, "machine");
      n.leaving = { since: new Date().toISOString(), by: me.username, stage: "moving", data: n.diskUsed ?? 0 };
      return { machine: n.name, apps: [], data: 0, minutes: 2, risks: [] };
    }
    case "DELETE nodes/:name/removal": {
      find(c.nodes, b!, "machine").leaving = undefined;
      return undefined;
    }
    // A join key for one more machine (E-44): POST nodes/joins.
    case "POST nodes/:name": {
      if (b !== "joins") throw new Refused(404, `No route ${method} ${path}.`);
      joins();
      return { command: `curl -fsSL https://console.${c.mailboxes.domain}/api/v0/nodes/join.sh | sudo bash`, key: `${Math.random().toString(36).slice(2, 8).padEnd(6, "0")}.${Math.random().toString(36).slice(2, 18).padEnd(16, "0")}`, expiresAt: new Date(Date.now() + 3600_000).toISOString() };
    }
    case "POST nodes/:name/gone": {
      const n = find(c.nodes, b!, "machine");
      if (n.role === "server" || n.ready) throw new Refused(409, `${b} is not a machine that can be declared gone`);
      n.gone = true;
      return n;
    }
    case "GET nodes/:name/usage": {
      const n = find(machines(c.nodes), b!, "machine");
      return marked(c, disk(usage(end(query), query.get("range") ?? "24h", n.cpuUsed ?? 1, n.memoryUsed ?? 0), n.diskUsed ?? 0, n.disk, n.diskGrowth ?? 0), `node/${b}`, query);
    }
    case "GET trends": {
      const range = query.get("range") ?? "7d";
      const span = (range === "24h" ? 1 : 7) * 86_400_000;
      const on = (target: string) => (me.role === "admin" ? c.actions.filter((a) => a.targets.includes(target) && Date.now() - Date.parse(a.startedAt) < span) : undefined);
      const shift = (target: string, figure: string, before: number, now: number, worse: boolean) => ({ target, figure, before, now, worse, ...(on(target)?.length ? { actions: on(target) } : {}) });
      return {
        range,
        from: new Date(Date.now() - span).toISOString(),
        to: new Date().toISOString(),
        shifts:
          range === "24h"
            ? [shift("app/vaultwarden", "available", 1, 0.62, true)]
            : [
                shift("app/vaultwarden", "available", 1, 0.91, true),
                shift("app/nextcloud", "responseTime", 0.31, 0.74, true),
                shift("app/nextcloud", "memory", 520 * 2 ** 20, 690 * 2 ** 20, true),
                shift("app/forgejo", "errors", 0, 0.004, true),
                shift("node/m2", "cpu", 1.8, 0.9, false),
              ],
      };
    }
    case "GET changes":
      if (role === "none") return []; // of their own apps, and none changed
      return listed(c.changes, query).filter((x) => !query.get("app") || x.app === query.get("app")).map((x) => decides(c, x));
    case "GET changes/:name":
      return decides(c, find(c.changes, b!, "change"));
    case "GET tasks":
      // Everyone but the admins sees their own conversations (E-892).
      return listed(c.tasks, query).filter((t) => role === "admin" || t.requester.name === me.username).map((t) => between(taskView(t)));
    case "GET tasks/:name":
      return between(taskView(find(c.tasks, b!, "task"), true));
    case "GET tasks/:name/items": {
      const t = c.tasks.find((x) => x.name === b);
      if (t && between(taskView(t)).withheld) throw new Refused(403, `This stays between ${t.requester.name} and the agent`);
      return c.items[b!] ?? [];
    }
    case "GET catalog":
      return c.catalog;
    case "GET catalog/:name":
      return find(c.catalog, b!, "catalog entry");
    case "GET notes":
      return c.notes;
    case "GET users":
      return c.users.map((u) => (ownedBy(c, u.username).length ? { ...u, ownApps: ownedBy(c, u.username) } : u));
    case "GET groups":
      return c.groups;
    // People and groups as Team and Access change them (E-552); members live on both sides.
    case "POST users": {
      const r = body as S["UserRequest"];
      if (!/^[a-z0-9][a-z0-9._-]{1,62}$/.test(r.username ?? "")) throw new Refused(400, "username: small letters, digits and . _ -, 2 to 63 characters");
      if (c.users.some((u) => u.username === r.username)) throw new Refused(409, `${r.username} is taken`);
      const u: S["User"] = { username: r.username!, name: r.name ?? r.username!, ...(r.email ? { email: r.email } : {}), groups: [...(r.groups ?? []), ...(r.guest ? ["cell-guests"] : [])], active: true, ...(r.machine ? { machine: true } : {}), ...(r.guest ? { guest: true, apps: r.apps ?? [] } : {}), ...(r.until ? { leave: { at: r.until, mailbox: "stays" as const, by: me.username } } : {}) };
      if (r.guest && !u.email) throw new Refused(400, "Their mail address is missing | The invite goes there, and a new password when they forget theirs. | Type their address.");
      // The invite goes along where mail reaches them (E-1136).
      if (r.invite && u.email && c.mail.configured) u.invite = { state: "pending", sentAt: new Date().toISOString(), expires: new Date(Date.now() + 7 * 864e5).toISOString(), by: me.username };
      c.users.push(u);
      for (const g of c.groups) if (u.groups.includes(g.name)) g.members.push(u.username);
      return u;
    }
    // What someone from outside opens, app by app (E-939).
    case "PUT users/:name/apps": {
      const u = c.users.find((x) => x.username === b);
      if (!u) throw new Refused(404, `Nobody here has this name | "${b}" left, or was renamed. | See who is there (listUsers)`);
      u.apps = (body as { apps: string[] }).apps;
      return u;
    }
    case "PATCH users/:name": {
      const u = c.users.find((x) => x.username === b);
      if (!u) throw new Refused(404, `Nobody here has this name | "${b}" left, or was renamed. | See who is there (listUsers)`);
      if (typeof body.name === "string") u.name = body.name;
      if (typeof body.email === "string") u.email = body.email || undefined;
      return u;
    }
    case "POST users/:name/password":
      if (b === me.username) throw new Refused(400, "not on yourself");
      signedOut.add(b!);
    // falls through: the way to a new one goes out as an invite does.
    case "POST users/:name/invite": {
      const u = c.users.find((x) => x.username === b);
      if (!u) throw new Refused(404, `Nobody here has this name | "${b}" left, or was renamed. | See who is there (listUsers)`);
      if (!u.active) throw new Refused(409, `${b} is locked: unlock them first`);
      const sentAt = new Date().toISOString();
      if (u.email && c.mail.configured) {
        const expires = new Date(Date.now() + 7 * 864e5).toISOString();
        u.invite = { state: "pending", sentAt, expires, by: me.username };
        return { mailed: true, expires };
      }
      u.invite = { state: "pending", sentAt, by: me.username };
      return { mailed: false, link: `https://console.${c.mailboxes.domain}`, password: "mock-" + crypto.randomUUID().slice(0, 8) };
    }
    case "POST users/:name/tokens":
      return { token: "mock-" + crypto.randomUUID().replaceAll("-", "") };
    // Where someone is signed in: the console and two apps on a laptop, for some one app on a phone too.
    case "GET users/:name/sessions": {
      const u = c.users.find((x) => x.username === b);
      if (!u) throw new Refused(404, `Nobody here has this name | "${b}" left, or was renamed. | See who is there (listUsers)`);
      if (!u.active || u.machine || !u.lastLogin || signedOut.has(u.username)) return [];
      const t = Date.parse(u.lastLogin), apps = c.apps.filter((a) => a.phase === "Ready").map((a) => a.name);
      const at = (ms: number) => new Date(ms).toISOString();
      const laptop = { browser: "Chrome", system: "Windows", address: "203.0.113.24", started: at(t - 3 * 36e5), lastSeen: at(t), stays: false, console: true, start: false, terminal: false, apps: apps.slice(0, 2) };
      return u.username.length % 2 ? [laptop, { address: "198.51.100.7", started: at(t - 5 * 36e5), lastSeen: at(t - 2 * 36e5), stays: true, console: false, start: true, terminal: false, apps: apps.slice(2, 3) }] : [laptop];
    }
    case "DELETE users/:name/sessions":
      if (b === me.username) throw new Refused(400, "not on yourself");
      signedOut.add(b!);
      return { ended: 2 };
    case "DELETE users/:name/authenticators": {
      if (b === me.username) throw new Refused(400, "not on yourself");
      const had = !c.security.noSecondFactor.includes(b!);
      if (had) c.security.noSecondFactor.push(b!);
      return { removed: had ? 1 : 0 };
    }
    case "POST groups": {
      const r = body as S["GroupRequest"];
      if (!/^[a-z0-9][a-z0-9._-]{1,62}$/.test(r.name ?? "")) throw new Refused(400, "name: small letters, digits and . _ -");
      if (c.groups.some((g) => g.name === r.name)) throw new Refused(409, `${r.name} is taken`);
      if (r.title && c.groups.some((g) => g.title.toLowerCase() === r.title!.trim().toLowerCase())) throw new Refused(409, "This name is taken");
      const g: S["Group"] = { name: r.name, title: r.title?.trim() || r.name, members: [], kind: r.kind ?? "group", ...(r.kind === "team" && r.parent ? { parent: r.parent } : {}) };
      c.groups.push(g);
      return g;
    }
    case "PATCH groups/:name": {
      const g = find(c.groups, b!, "group");
      if (g.name.startsWith("cell-")) throw new Refused(403, "the console roles neither nest nor hold groups");
      if (body.title) g.title = String(body.title).trim();
      if (!body.kind) return g;
      const kind = body.kind as S["GroupKind"];
      if (kind !== "department" && c.groups.some((x) => x.parent === g.name)) throw new Refused(409, `${g.name} has teams: it stays a department until they move`);
      g.kind = kind;
      if (kind === "team") g.parent = String(body.parent ?? "");
      else delete g.parent;
      return g;
    }
    case "GET groups/:name/removal":
      return removalOf(c, find(c.groups, b!, "group"));
    // The apps' side first, then the group; its people stay (E-602).
    case "DELETE groups/:name": {
      const g = find(c.groups, b!, "group");
      if (g.name.startsWith("cell-")) throw new Refused(403, `${g.name} is one of the platform's roles`);
      const rm = removalOf(c, g);
      if (rm.teams.length) throw new Refused(409, `${g.name} still has teams: ${rm.teams.join(", ")}`);
      for (const a of c.apps) {
        if (!a.groups.includes(g.name)) continue;
        a.groups = a.groups.filter((x) => x !== g.name);
        if (!a.groups.length) a.groups = ["cell-admins"];
      }
      for (const a of c.apps) a.appTools = (a.appTools ?? []).map((t) => ({ ...t, groups: t.groups.filter((x) => x !== g.name) })).filter((t) => t.groups.length);
      c.groups = c.groups.filter((x) => x !== g);
      for (const u of c.users) u.groups = u.groups.filter((x) => x !== g.name);
      return rm;
    }
    case "PATCH groups/:name/members": {
      if (b === "cell-guests") {
        const { add = [], remove = [] } = body as S["MemberChange"];
        for (const u of c.users) {
          if (add.includes(u.username)) Object.assign(u, { guest: true, apps: [], groups: [...u.groups, b] });
          if (remove.includes(u.username)) { delete u.guest; delete u.apps; delete u.leave; u.groups = u.groups.filter((x) => x !== b); }
        }
        return { name: b, title: "", kind: "group", members: c.users.filter((u) => u.guest).map((u) => u.username) };
      }
      const g = find(c.groups, b!, "group");
      const { add = [], remove = [] } = body as S["MemberChange"];
      for (const n of [...add, ...remove]) if (!c.users.some((u) => u.username === n)) throw new Refused(400, `Nobody here has this name | "${n}" left, or was renamed. | See who is there (listUsers)`);
      g.members = [...new Set([...g.members.filter((m) => !remove.includes(m)), ...add])];
      for (const u of c.users) u.groups = g.members.includes(u.username) ? [...new Set([...u.groups, g.name])] : u.groups.filter((x) => x !== g.name);
      return g;
    }
    case "GET mail":
      return c.mail;
    case "DELETE mail/pause":
      if (!c.mail.ownServer) throw new Refused(409, "The cell runs no mail server of its own");
      c.mail = { ...c.mail, ownServer: { ...c.mail.ownServer, pausedSince: undefined } };
      return undefined;
    // The cell's sender: its own server, or another server's login, which
    // the mock takes without checking it.
    case "PUT mail": {
      if (body.own === true) {
        if (!c.mail.ownServer) throw new Refused(409, "This cell sends its mail through another server | So there are no mailboxes here. | An admin can set up the cell's own under Mail (getMail)");
        startMail(c);
        c.mail = { ...c.mail, configured: true, own: true, from: c.mail.ownServer.from, host: undefined, port: undefined, username: undefined };
        return c.mail;
      }
      const host = String(body.host ?? "").trim();
      const from = String(body.from ?? "").trim();
      if (!host || !/^[^@\s]+@[^@\s]+$/.test(from)) throw new Refused(400, "host and from: a server such as smtp.example.com and a plain sender address");
      const tls = body.tls === true;
      c.mail = { ...c.mail, configured: true, own: false, host, port: Number(body.port) || (tls ? 465 : 587), username: (body.username as string | undefined) || undefined, from, tls };
      return c.mail;
    }
    case "GET mail/senders":
      if (!c.mail.ownServer) throw new Refused(409, "The cell runs no mail server of its own", { code: "mail-none" });
      return sendersOf(c);
    // The DNS the cell needs (E-538); setting the records a person decides is played.
    // What to do at another company's site (E-1880).
    case "GET steps-elsewhere/:name":
      return elsewhere(c, b!, query.get("name"), query.get("server"));
    case "GET dns":
      return dnsView(c);
    // The certificates (E-566): the wildcard, the mail server's, each own name's.
    case "GET certificates":
      if (role === "viewer" || role === "manager") throw new Refused(403, "admins, agents and auditors read the certificates");
      return certificatesOf(c);
    case "POST dns/:name": {
      if (b !== "records") throw new Refused(404, `No route ${method} ${path}.`);
      if (role !== "admin") throw new Refused(403, "only admins set records");
      const wanted = ((body.records ?? []) as { name: string }[]).map((r) => r.name);
      if (wanted.some((n) => dnsView(c).records.some((r) => r.name === n && r.state === "change"))) dnsDecided = true;
      leads(c, wanted);
      return dnsView(c);
    }
    // The cell's public ports, checked from outside (E-538).
    case "GET ports/:name": {
      if (b !== "outside") throw new Refused(404, `No route ${method} ${path}.`);
      const mail = !!c.mail.ownServer;
      return {
        checked: new Date().toISOString(),
        from: "naming.example.net",
        address: "203.0.113.11",
        ports: [
          { port: 80, for: "web, for certificates", state: "open" as const, says: "The internet reaches it." },
          { port: 443, for: "web", state: "open" as const, says: "The internet reaches it." },
          ...(mail
            ? [
                { port: 25, for: "mail from other servers", state: "blocked" as const, says: "Nothing answered: a firewall on the way drops it, so other servers cannot deliver mail to the cell.", next: "Ask your hosting provider to open port 25; many block it for new servers until asked.", greeting: "" },
                { port: 465, for: "mail apps sending", state: "open" as const, says: "The internet reaches it." },
                { port: 993, for: "mail apps reading", state: "open" as const, says: "The internet reaches it." },
              ]
            : []),
        ],
      } satisfies S["OutsidePorts"];
    }
    case "GET mail/revoking":
      return { revoking: c.users.filter((u) => u.deleteAt).map((u) => u.username) };
    case "GET mail/backup":
      return c.mailBackup;
    case "POST mail/restore": {
      const copy = String(body.copy ?? "");
      if (!c.mailBackup.copies.some((k) => k.name === copy)) throw new Refused(404, `This copy of the mail is not there any more | It was older than you keep them. | Pick another night (getMail) | raw: ${copy}; GET /v0/mail/backup lists those it holds`);
      return add(c, asks("cell-mail", "restore", `cell-mail-restore-${Math.random().toString(36).slice(2, 7)}`, { backup: copy, risk: "high", reason: String(body.reason || "restore the mailboxes") }));
    }
    // The mail domain (E-340): a domain whose name starts with "new" lacks
    // its DKIM record, so the switch waits for it.
    case "GET mail/domain":
    case "PUT mail/domain": {
      const own = c.mail.ownServer;
      if (!own) throw new Refused(409, "This cell sends its mail through another server | So there are no mailboxes here. | An admin can set up the cell's own under Mail (getMail)");
      const raw = String((method === "GET" ? query.get("name") : body.domain) ?? "").trim().toLowerCase().replace(/\.$/, "");
      const name = raw || own.cellDomain;
      if (!/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(name)) throw new Refused(400, "This is no domain | It looks like example.com, without https:// and without a path. | Check it for a typo.");
      const proven = name === own.cellDomain || !name.startsWith("new");
      const ip = own.records.find((r) => r.type === "A")?.value ?? "203.0.113.11";
      const view: S["MailServer"] = {
        from: `cell@${name}`, domain: name, cellDomain: own.cellDomain, host: own.host, proven,
        records: [
          { type: "TXT", name, value: `v=spf1 ip4:${ip} -all`, set: name === own.cellDomain },
          { type: "TXT", name: `mail._domainkey.${name}`, value: "v=DKIM1; k=rsa; p=MIIBIjANBgkq...", set: proven },
          { type: "TXT", name: `_dmarc.${name}`, value: "v=DMARC1; p=quarantine", set: proven },
          { type: "A", name: own.host, value: ip, set: true },
          { type: "PTR", name: ip, value: own.host, set: false },
          { type: "MX", name, value: `10 ${own.host}`, set: name === own.cellDomain },
        ],
      };
      const on = c.users.filter((u) => !u.machine && u.email?.toLowerCase().endsWith(`@${name}`));
      const missing = on.filter((u) => !c.mailboxes.mailboxes.some((m) => m.name === u.email!.split("@")[0].toLowerCase())).map((u) => u.email!);
      if (method === "GET") return name === own.domain ? view : { ...view, missing: missing.length ? missing : undefined };
      if (!proven) throw new Refused(409, `add the TXT record mail._domainkey.${name} first: it shows ${name} is yours and lets receivers trust its mail`);
      c.mail = { ...c.mail, from: c.mail.own ? view.from : c.mail.from, ownServer: view };
      c.mailboxes.domain = name;
      c.mailboxes.mailboxes = c.mailboxes.mailboxes.map((m) => ({ ...m, address: `${m.name}@${name}` }));
      return c.mail;
    }
    case "GET models":
      return c.models;
    case "PUT models": {
      // Providers are pending until the gateway runs them (E-211, E-280): a
      // few seconds.
      const { provider = "anthropic", baseUrl, model, fast, monthly, apiKey } = body as S["ModelsRequest"];
      if (apiKey) aiSaysNo(baseUrl, apiKey, model ?? "claude-sonnet-5-6");
      const cell = provider === "cell";
      // The first one that costs money comes with a limit (E-897).
      const limit = monthly ?? (cell || c.modelsBudget.monthly || c.models.providers.some((x) => x.provider !== "cell") ? undefined : 50);
      if (limit !== undefined) c.modelsBudget = { ...c.modelsBudget, monthly: limit, ...(monthly === undefined && { ownApps: 5 }) };
      const name = (body as S["ModelsRequest"]).name || (cell ? "cell" : provider);
      const p = { name, provider, baseUrl: cell ? undefined : baseUrl, model: model ? (cell && !model.startsWith("cell-") ? `cell-${model}` : model) : cell ? "cell-gemma-4-e2b" : "claude-sonnet-5-6", ...(fast && { fast }) };
      // A model the platform knows starts by its name (E-1560).
      const own = cell && p.model.slice("cell-".length);
      if (own && !c.cellModels.some((m) => m.name === own)) {
        const m = OPEN_MODELS.find((x) => x.name === own);
        if (!m) throw new Refused(400, `Your cell does not run a model called ${own} | The agents would wait for it forever. | Pick one from the list, or add this one first.`);
        runCellModel(c, own, { file: m.file, memory: m.memory, storage: m.storage, replicas: 1 });
      }
      const providers = c.models.providers.some((x) => x.name === name) ? c.models.providers.map((x) => (x.name === name ? p : x)) : [...c.models.providers, p];
      return settle(c, { ...c.models, providers });
    }
    case "GET models/offered":
      return c.models.providers.filter((p) => p.provider !== "cell").map((p) => offered(c, p));
    case "POST models/offered": {
      const { provider = "anthropic", baseUrl, model = "", apiKey, name } = body as S["ModelsRequest"];
      if (apiKey) aiSaysNo(baseUrl, apiKey);
      return offered(c, { name: name || provider, provider, baseUrl, model });
    }
    case "GET models/jobs":
      return modelJobs(c);
    case "PUT models/jobs/:name": {
      const way = body as S["ModelWay"], { [d!]: _, ...ways } = c.models.ways ?? {};
      return (c.models = { ...c.models, ways: way.models?.length ? { ...ways, [d!]: way } : ways });
    }
    case "POST media": {
      const m = modelJobs(c).find((j) => j.job === body.kind)?.models[0];
      if (!m) throw new Refused(409, "None of your AI providers makes pictures | Everything else of the AI works on. | Connect OpenRouter or OpenAI. One key is enough. (setModels)", { code: "no-image-ai" });
      return { id: "made-1", kind: body.kind, state: "done", model: m.model, cost: 0.12, currency: "EUR", type: "image/svg+xml", at: new Date().toISOString(), until: new Date(Date.now() + 7 * 864e5).toISOString() };
    }
    case "PUT models/routing": {
      const { order, tokensPerHour, longContext } = body as S["ModelRoutingRequest"];
      const providers = order ? order.map((n) => c.models.providers.find((x) => x.name === n)!) : c.models.providers;
      return settle(c, { ...c.models, providers, tokensPerHour, longContext });
    }
    case "DELETE models/providers/:name":
      return settle(c, { ...c.models, ways: undefined, providers: c.models.providers.filter((x) => x.name !== d) });
    case "GET models/cell": {
      const main = c.models.providers.filter((p) => p.provider === "cell").map((p) => p.model);
      return c.cellModels.map((m) => ({ ...m, main: main.includes(m.model) }));
    }
    case "GET models/open": {
      const link = query.get("link");
      const free = Math.max(...c.machineRoom.filter((r) => r.open).map((r) => r.memory - r.requested));
      const gib = (q: string) => Number.parseFloat(q) * 2 ** 30;
      const view = (m: (typeof OPEN_MODELS)[number]) => ({ ...m, copies: c.machineRoom.reduce((n, r) => n + (r.open ? Math.max(0, Math.floor((r.memory - r.requested) / gib(m.memory))) : 0), 0), running: c.cellModels.some((x) => x.name === m.name), recommended: false });
      if (link) {
        const page = /^https:\/\/huggingface\.co\/([\w.-]+)\/([\w.-]+)/.exec(link);
        if (!page) throw new Refused(400, "This is no link to a model | It has to lead to the model's page or its file. | Copy it from the address bar. It looks like https://huggingface.co/google/gemma-4-E4B-it.");
        const has = OPEN_MODELS.find((m) => m.page!.toLowerCase() === page[0].toLowerCase());
        if (has) return [view(has)];
        const title = page[2]!.replace(/-GGUF$/i, "");
        return [view({ name: title.toLowerCase().replace(/[^a-z0-9]+/g, "-"), title, maker: page[1], license: "mit", page: link, file: `https://huggingface.co/${page[1]}/${page[2]}/resolve/0a1b2c/${title}-Q4_K_M.gguf`, size: 2_490_000_000, memory: "4Gi", storage: "3Gi" })];
      }
      const best = OPEN_MODELS.find((m) => gib(m.memory) <= free * 0.8) ?? OPEN_MODELS.find((m) => gib(m.memory) <= free) ?? OPEN_MODELS.at(-1)!;
      return OPEN_MODELS.map((m) => ({ ...view(m), recommended: m === best }));
    }
    case "GET models/room": {
      const units: Record<string, number> = { Ki: 2 ** 10, Mi: 2 ** 20, Gi: 2 ** 30, Ti: 2 ** 40, K: 1e3, M: 1e6, G: 1e9 };
      const q = query.get("memory");
      const m = q && /^(\d+(?:\.\d+)?)([KMGT]i?)?$/.exec(sized(q) ?? "");
      if (q && !m) throw new Refused(400, "The memory is missing | The model needs it to think. | Enter one like 8 GB.");
      const need = m ? Number(m[1]) * (units[m[2] ?? ""] ?? 1) : 0;
      const own = query.get("model") ?? "";
      let all = 0;
      const machines = c.machineRoom.map((r) => {
        const free = Math.max(r.memory - r.requested + (r.models[own] ?? 0), 0);
        const copies = need ? (r.open ? Math.floor(free / need) : 0) : undefined;
        all += copies ?? 0;
        return { name: r.name, memory: r.memory, requested: r.requested, free, open: r.open, copies };
      });
      return { machines, copies: need ? all : undefined };
    }
    case "PUT models/cell/:name": {
      const { file, replicas = 1, ...asked } = body as { file?: string; memory?: string; replicas?: number; storage?: string };
      const known = OPEN_MODELS.find((m) => m.name === d), was = c.cellModels.find((m) => m.name === d);
      const from = file ?? was?.file ?? known?.file;
      if (!from) throw new Refused(400, `I do not know a model called ${d} | I run it once I know where its file is. | Pick one from the list, or send the link to its page.`);
      const memory = asked.memory ? sized(asked.memory) : (was?.memory ?? known?.memory ?? "4Gi");
      if (!memory) throw new Refused(400, "This size does not work | The model needs memory to think. | Enter one like 8 GB, or leave it empty and I work it out.");
      const storage = asked.storage ? sized(asked.storage) : (known?.storage ?? "8Gi");
      if (!storage) throw new Refused(400, "The size is missing | The model needs room on the disk. | Enter one like 8 GB.");
      return runCellModel(c, d!, { file: from, memory, storage, replicas });
    }
    case "DELETE models/cell/:name": {
      if (!c.cellModels.some((m) => m.name === d)) throw new Refused(404, `No model ${d}.`);
      if (c.models.providers.some((p) => p.provider === "cell" && p.model === `cell-${d}`)) throw new Refused(409, "Your cell thinks with this model | Without it the agents and apps that name no other one get no answer. | Choose another one for them first, then remove this one.");
      c.cellModels = c.cellModels.filter((m) => m.name !== d);
      return undefined;
    }
    case "GET support":
      return c.support;
    case "POST support": {
      const r = body as S["SupportRequest"];
      const a = r.account ? c.support.find((x) => x.username === r.account) : c.support.length === 1 ? c.support[0] : undefined;
      if (!a) throw new Refused(404, `${r.account ?? "the account"} is no support account`);
      if (!r.reason?.trim()) throw new Refused(400, "One sentence is missing | Support should know where to look. | Say in a few words what it is about.");
      const minutes = r.minutes ?? 240;
      Object.assign(a, { open: true, level: r.level ?? "look", since: new Date().toISOString(), until: new Date(Date.now() + minutes * 60e3).toISOString(), reason: r.reason.trim(), by: "you" });
      return { ...a, invite: a.email ? `an invite went to ${a.email}, valid until the access ends` : `no invite went out: ${a.username} has no address; invite them under Team for a one-time password` };
    }
    case "POST support/:name/end": {
      const a = c.support.find((x) => x.username === b);
      if (!a) throw new Refused(404, `${b} is no support account`);
      Object.assign(a, { open: false, level: undefined, since: undefined, until: undefined, reason: undefined, by: undefined });
      return a;
    }
    case "GET sso-clients":
      return c.ssoClients;
    case "POST sso-clients":
    case "PUT sso-clients/:name": {
      const r = body as S["SSOClientRequest"];
      const name = b ?? r.name ?? "";
      if (!/^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$/.test(name)) throw new Refused(400, `"${name}" does not work as a name | It takes small letters, digits and dashes, 40 at most, a letter first. | Try one like office-1.`);
      if (!r.everyone === !(r.groups ?? []).length) throw new Refused(400, "Nobody is chosen yet | Someone has to be able to sign in. | Choose groups, or everyone.");
      if (r.redirectUris.some((u) => !u.startsWith("https://") || u.includes("*"))) throw new Refused(400, "redirect addresses: https without wildcards");
      const was = c.ssoClients.find((x) => x.name === name);
      if (!b && was) throw new Refused(409, `single sign-on "${name}": the name is taken`);
      if (b && !was) throw new Refused(404, `single sign-on "${name}": not found`);
      const v: S["SSOClient"] = { name, title: r.title || name, clientId: `cell-sso-${name}`, issuer: `https://auth.${c.mailboxes.domain}/realms/cell`, redirectUris: r.redirectUris, groups: r.everyone ? [] : (r.groups ?? []), everyone: !!r.everyone };
      c.ssoClients = [...c.ssoClients.filter((x) => x.name !== name), v].sort((x, y) => x.name.localeCompare(y.name));
      return b ? v : { ...v, secret: crypto.randomUUID().replaceAll("-", "") };
    }
    case "DELETE sso-clients/:name": {
      if (!c.ssoClients.some((x) => x.name === b)) throw new Refused(404, `single sign-on "${b}": not found`);
      c.ssoClients = c.ssoClients.filter((x) => x.name !== b);
      return undefined;
    }
    case "GET channels":
      return c.channels;
    case "PUT channels/:name": {
      const url = String((body as { url?: unknown }).url ?? "").trim();
      if (!/^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$/.test(b)) throw new Refused(400, "This name does not work | It takes small letters, digits and dashes, 40 at most. | Try one like office-1.");
      if (!url || url.startsWith("http://")) throw new Refused(400, "url: an https webhook URL or a service URL such as telegram://TOKEN@telegram?chats=@channel");
      if (url.includes("fail")) throw new Refused(400, `test message to ${b} failed: sending message: got unexpected HTTP status: 404 Not Found`);
      const host = url.startsWith("https://") ? new URL(url).host : "";
      const service = host === "hooks.slack.com" ? "slack" : host.endsWith("discord.com") ? "discord" : host === "chat.googleapis.com" ? "googlechat"
        : host.endsWith(".powerplatform.com") ? "teams" : host === "ntfy.sh" ? "ntfy" : host ? "generic" : url.split(":")[0].split("+")[0];
      const ch = { name: b, service };
      c.channels = [...c.channels.filter((x) => x.name !== b), ch].sort((x, y) => x.name.localeCompare(y.name));
      return ch;
    }
    case "DELETE channels/:name":
      c.channels = c.channels.filter((x) => x.name !== b);
      return undefined;
    case "GET health/ping":
      return c.ping;
    case "PUT health/ping": {
      const url = String(body.url ?? "").trim();
      if (!/^https?:\/\/[^/]+/.test(url)) throw new Refused(400, "This is no address the cell can call | It starts with https:// and leads to a service on the internet. | Copy the whole ping address from the service again.");
      const host = new URL(url).hostname;
      if (url.includes("fail")) throw new Refused(400, `The service at ${host} did not take the call | The cell called the address once before saving it, and nothing good came back. Nothing changed. | Check that you copied the whole address, and that the service is on the internet: the cell calls none in its own network. | raw: it answered 404 Not Found`);
      return (c.ping = { host, at: new Date().toISOString() });
    }
    case "DELETE health/ping":
      c.ping = {};
      return undefined;
    case "POST channels/:name/test":
      if (!c.channels.some((x) => x.name === b)) throw new Refused(404, `This channel is not there any more | ${b} was removed. | Connect it again if you want messages there.`);
      return undefined;
    case "GET databases/:name":
      if (b !== "clients") throw new Refused(404, `No route ${method} ${path}.`);
      return c.databaseClients;
    case "POST apps/:name/database/clients": {
      const app = find(c.apps, b!, "app");
      const { name, write = false, public: pub = false } = body as { name: string; write?: boolean; public?: boolean };
      if (!/^[a-z][a-z0-9-]{0,29}$/.test(name)) throw new Refused(400, `"${name}" does not work as a name | It takes small letters, digits and dashes, 30 at most, a letter first. | Try one like office-1.`);
      const spec = app.spec as { owner?: string; copyOf?: unknown; needs?: { database?: { engine?: "postgres" | "mariadb" | "mysql" } } };
      const engine = spec.needs?.database?.engine;
      if (spec.copyOf) throw new Refused(400, `The database of a copy stays inside | ${app.name} is there to try things on. | Open the one of the original instead.`);
      if (!engine) throw new Refused(400, `${app.name} has no database | So there is nothing to open. | Its page shows where it keeps its data.`);
      if (spec.owner && spec.owner !== me.username) throw new Refused(403, `This is someone's own app | ${app.name} belongs to ${spec.owner}, and nobody else looks into its data. | Ask them.`);
      if (spec.owner && pub) throw new Refused(400, "A personal app stays off the internet | Its database opens only to its owner's own computers. | Make it a company app if it must be reached from outside.");
      if (engine === "mysql" && name.length > 24) throw new Refused(400, "This name is too long | The database takes 24 characters at most. | Pick a shorter one.");
      if (c.databaseClients.some((x) => x.app === app.name && x.name === name)) throw new Refused(409, `There is already an access of this name | ${app.name} has one called "${name}". | Pick another name, or remove the old one first.`);
      // As the API: the address is the app's once the operator opened it,
      // which takes a moment for its first client.
      const first = !c.databaseClients.some((x) => x.app === app.name);
      const base = engine === "postgres" ? 5432 : 3306;
      const port = c.databaseClients.find((x) => x.app === app.name)?.outside?.port ?? base + new Set(c.databaseClients.filter((x) => (x.engine === "postgres") === (engine === "postgres")).map((x) => x.app)).size;
      const pubAt = pub || c.databaseClients.some((x) => x.app === app.name && x.public) ? "203.0.113.7" : undefined;
      const k: S["DatabaseClient"] = { app: app.name, engine, name, user: `outside_${name.replaceAll("-", "_")}`, database: app.name.replaceAll("-", "_"), write, public: pub, created: now, by: me.username, owner: spec.owner, outside: { state: "Open", port, mesh: "cell.mesh.internal", public: pubAt } };
      c.databaseClients = [...c.databaseClients.map((x) => (x.app === app.name ? { ...x, outside: k.outside } : x)), k].sort((x, y) => `${x.app}.${x.name}`.localeCompare(`${y.app}.${y.name}`));
      return { ...k, outside: first ? undefined : k.outside, password: crypto.randomUUID().replaceAll("-", "") };
    }
    case "DELETE apps/:name/database/clients/:id": {
      if (!c.databaseClients.some((x) => x.app === b && x.name === f)) throw new Refused(404, `This access is not there any more | "${f}" of ${b} was removed already. | Nothing to do here.`);
      c.databaseClients = c.databaseClients.filter((x) => !(x.app === b && x.name === f));
      return undefined;
    }
    case "GET models/keys":
      return c.modelKeys;
    case "POST models/keys": {
      const { name } = body as { name: string };
      if (!/^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$/.test(name)) throw new Refused(400, `"${name}" does not work as a name | It takes small letters, digits and dashes, 40 at most, a letter first. | Try one like office-1.`);
      if (c.modelKeys.some((k) => k.name === name)) throw new Refused(409, `There is already a key of this name | It is called "${name}". | Pick another name, or remove the old one first.`);
      const k = { name, created: now, by: me.username, stopped: false };
      c.modelKeys = [...c.modelKeys, k].sort((x, y) => x.name.localeCompare(y.name));
      const host = `https://models.${c.mailboxes.domain}`;
      return { ...k, key: `cell-${crypto.randomUUID().replaceAll("-", "").toUpperCase()}`, anthropicUrl: host, openaiUrl: `${host}/v1` };
    }
    case "DELETE models/keys/:name": {
      if (!c.modelKeys.some((k) => k.name === d)) throw new Refused(404, `This key is not there any more | "${d}" was removed already. | Nothing to do here.`);
      c.modelKeys = c.modelKeys.filter((k) => k.name !== d);
      delete c.modelsBudget.keys[d];
      return undefined;
    }
    case "GET models/usage":
      return c.modelsUsage;
    case "GET models/prices":
      return c.modelPrices;
    case "GET models/spend": {
      // Made-up spend per day, scaled so this month adds up to what the
      // budget says everyone spent, and the agents' part to theirs.
      const now = new Date();
      const sp = c.modelsBudget.spent, sum = (o: Record<string, number>) => Object.values(o).reduce((s, v) => s + v, 0);
      const shape = (i: number) => 1 + ((i * 7) % 5) * 0.3;
      const raw = Array.from({ length: now.getUTCDate() }, (_, i) => shape(i)).reduce((s, v) => s + v, 0);
      const agents = sum(sp.agents) / raw, all = sp.all / raw;
      const days = (month: number, n: number) =>
        Array.from({ length: n }, (_, i) => ({ day: new Date(Date.UTC(now.getUTCFullYear(), month, i + 1)).toISOString().slice(0, 10), agents: +(shape(i) * agents).toFixed(2), all: +(shape(i) * all).toFixed(2) }));
      const thisMonth = days(now.getUTCMonth(), now.getUTCDate());
      // Per account and model (E-566): what the budget says each spent, shared by its models' tokens (else 5 per million
      // tokens); the cell's own models cost nothing.
      const of: [string, Record<string, number>][] = [["cell-agent-", sp.agents], ["app-", sp.apps], ["client-", sp.keys], ["own-", sp.people]];
      const models = c.modelsUsage.accounts
        .flatMap((a) => {
          const paid = a.models.filter((m) => !m.model.startsWith("cell-")).reduce((t, m) => t + m.inputTokens + m.outputTokens, 0) || 1;
          const [p, by] = of.find(([p]) => a.account.startsWith(p)) ?? ["", {}];
          const total = by[a.account.slice(p.length)] ?? (paid / 1e6) * 5;
          return a.models.map((m) => {
            const tokens = m.inputTokens + m.outputTokens;
            return { account: a.account, model: m.model, tokens, spent: m.model.startsWith("cell-") ? 0 : +((tokens / paid) * total).toFixed(2) };
          });
        })
        .sort((x, y) => y.spent - x.spent || y.tokens - x.tokens);
      return { currency: c.modelsBudget.currency, timeZone: "Europe/Berlin", monthly: c.modelsBudget.monthly ?? 0, thisMonth, lastMonth: days(now.getUTCMonth() - 1, 30), unpriced: [], models } satisfies S["ModelsSpend"];
    }
    case "GET databases":
      // Made-up sizes: every third app keeps no database of its own.
      return c.apps
        .filter((_, i) => i % 3 !== 2)
        .map((a, i) => ({ app: a.name, title: a.title || a.name, engine: i % 4 === 3 ? "mariadb" : "postgres", room: String(((a.spec.needs as { database?: { size?: string } } | undefined)?.database?.size) ?? ["5Gi", "10Gi", "2Gi", "5Gi"][i % 4]), size: Math.round(1.2e9 / (i + 1)), sizeAt: new Date().toISOString(), growth: i % 2 ? null : Math.round(4e7 / (i + 1)), growthSince: i % 2 ? null : new Date(Date.now() - 7 * 86400e3).toISOString(), restore: i % 4 === 3 || i === 4 ? [] : [{ from: new Date(Date.now() - 30 * 86400e3).toISOString(), to: new Date().toISOString(), now: true }] })) satisfies S["Database"][];
    case "GET models/budget":
      return c.modelsBudget;
    case "PUT models/budget": {
      // The mock checks nothing; the spend stays, and so does what the call leaves out.
      const b = (c.modelsBudget = { ...c.modelsBudget, ...(body as S["ModelsBudget"]) });
      b.spent = { ...b.spent, reached: b.monthly > 0 && b.spent.all >= b.monthly, knowledgeReached: b.knowledge > 0 && b.spent.knowledge >= b.knowledge };
      if (!b.spent.reached) for (const t of paidAgain(c)) tell({ type: "MODIFIED", kind: "Task", name: t.name, phase: t.phase });
      return b;
    }
    case "GET backup-gaps":
      return c.backupGaps;
    case "GET backup-target":
      return c.backupTarget;
    case "GET setup":
      if (role !== "admin") throw new Refused(403, "admins and agents read the setup");
      return setupView(c);
    case "PATCH setup":
      if (role !== "admin") throw new Refused(403, "only admins set up the cell");
      return changeSetup(c, body);
    case "POST setup/:name":
      if (role !== "admin") throw new Refused(403, "only admins plan the cell");
      return planOf(c, body as { about?: string; jobs?: S["Capability"][] }, listExtras(c));
    case "GET company":
      return c.company;
    case "PUT company": {
      const name = String((body as S["Company"]).name ?? "").trim();
      if ([...name].length > 100) throw new Refused(400, "the company's name has at most 100 characters");
      const renamed = name !== c.company.name;
      c.company = { name, language: (body as S["Company"]).language ?? c.company.language };
      return { ...c.company, ...(renamed ? { appsFrom: new Date(new Date().setHours(26, 0, 0, 0)).toISOString() } : {}) };
    }
    case "GET updates":
      return pendingUpdates(c, role === "viewer" || role === "manager");
    case "GET updates/:name/notes": {
      const version = query.get("version") || pendingUpdates(c, false).find((u) => u.app === b)?.to;
      if (!version) throw new Refused(404, `no update of "${b}" waits; name the version to read its notes`);
      const lines = releaseNotes[b!];
      return lines
        ? { app: b, version, available: true, title: `${find(c.apps, b!, "app").title ?? b} ${version}`, url: `https://github.com/example/${b}/releases/tag/v${version}`, lines }
        : { app: b, version, available: false, why: `The project has no release notes for version ${version}.`, lines: [] };
    }
    case "PUT updates/:name/postponement": {
      const { windows, reason } = body as S["PostponeRequest"];
      if (!Number.isInteger(windows) || windows < 1 || windows > 30) throw new Refused(400, "windows is 1 to 30, reason at most 200 characters");
      const u = pendingUpdates(c, false).find((x) => x.app === b);
      if (!u?.runsAt) throw new Refused(409, `No update waits here | "${b}" is up to date, or its update runs already. | Nothing to do here (listUpdates)`);
      postponed[b!] = { until: new Date(skipWindows(c.updateSettings, Date.parse(u.runsAt), windows)).toISOString(), by: me.username, ...(reason ? { reason } : {}) };
      return pendingUpdates(c, false).find((x) => x.app === b);
    }
    case "DELETE updates/:name/postponement":
      delete postponed[b!];
      return undefined;
    case "GET platform-update":
      return platformView(c);
    case "GET platform-update/:name": {
      const version = query.get("version") || c.platformUpdate.latest || c.platformUpdate.version;
      return { version, available: true, title: version, url: `https://github.com/example/platform/releases/tag/${version}`, lines: ["Highlights", "- Updates of the platform come by themselves, and go back by themselves when something is wrong.", "- The map of the cell opens faster.", "- Restoring one file no longer needs the whole backup."] };
    }
    case "PUT platform-update": {
      if (role !== "admin") throw new Refused(403, "only admins decide when the platform updates");
      const { do: what, windows, reason } = body as S["PlatformUpdateRequest"];
      if (what === "later" && !(Number.isInteger(windows) && windows! >= 1 && windows! <= 30)) throw new Refused(400, "windows is 1 to 30, and only for later");
      const p = c.platformUpdate;
      const by = { by: me.username, ...(reason ? { reason } : {}) };
      const { by: _by, reason: _reason, runsAt: _runsAt, ...rest } = p;
      if (what === "now") c.platformUpdate = { ...rest, state: "waits", says: `${p.latest} comes within a few minutes.` };
      else if (what === "hold") c.platformUpdate = { ...rest, ...by, state: "held", says: p.latest ? `${p.latest} is out. The platform stays on ${p.version} until an admin lets it update again.` : `The platform stays on ${p.version} until an admin lets it update again.` };
      else if (what === "later") c.platformUpdate = { ...rest, ...by, state: "postponed", says: `${p.latest} waits, as an admin asked for.`, runsAt: new Date(nextOpen(c.updateSettings, skipWindows(c.updateSettings, nextOpen(c.updateSettings, Date.now()), windows!))).toISOString() };
      else c.platformUpdate = { ...rest, state: p.latest ? "window" : "current", says: p.latest ? `${p.latest} comes by itself.` : "The platform is up to date." };
      return platformView(c);
    }
    case "GET update-settings":
      return c.updateSettings;
    case "PUT update-settings": {
      const { start = c.updateSettings.start, hours = c.updateSettings.hours, timeZone = c.updateSettings.timeZone, sourceUpdates = c.updateSettings.sourceUpdates, restarts = c.updateSettings.restarts } = body as S["UpdateSettingsRequest"];
      if (!Number.isInteger(start) || start < 0 || start > 23 || !Number.isInteger(hours) || hours < 1 || hours > 24) throw new Refused(400, "start is an hour from 0 to 23, hours from 1 to 24");
      if (sourceUpdates !== "apply" && sourceUpdates !== "wait") throw new Refused(400, "sourceUpdates is apply or wait");
      try {
        if (timeZone) new Intl.DateTimeFormat("en", { timeZone });
      } catch {
        throw new Refused(400, `timeZone "${timeZone}" is no time zone; name one like Europe/Berlin or America/New_York`);
      }
      c.updateSettings = { start, hours, timeZone, sourceUpdates, restarts };
      return c.updateSettings;
    }
    case "GET backup-settings":
      return c.backupSettings;
    case "PUT backup-settings": {
      const { retentionDays, keepCopies } = body as S["BackupSettings"];
      if (!Number.isInteger(retentionDays) || retentionDays < 7 || retentionDays > 365) throw new Refused(400, "retentionDays must be 7 to 365");
      if (!Number.isInteger(keepCopies) || keepCopies < 1 || keepCopies > 100) throw new Refused(400, "keepCopies: from 1 to 100");
      c.backupSettings = { retentionDays, keepCopies };
      return c.backupSettings;
    }
    case "GET security":
      return c.security;
    // The edge (E-541): what is on, what the detection caught today.
    case "GET protection":
    case "PUT protection":
      return {
        ...protection(c, mailGuard, edgeBans.length),
        underAttack: underAttack(),
      } satisfies S["Protection"];
    case "GET protection/:name":
      if (b !== "bans") throw new Refused(404, `No route ${method} ${path}.`);
      return { on: true, bans: edgeBans } satisfies S["Bans"];
    case "GET sign-ins":
      return signIns();
    case "GET login-policy":
      return c.loginPolicy;
    case "PUT login-policy": {
      const { secondFactorRequired, passwordMinLength } = body as S["LoginPolicy"];
      if (typeof secondFactorRequired !== "boolean" || !Number.isInteger(passwordMinLength) || passwordMinLength < 8 || passwordMinLength > 128) throw new Refused(400, "secondFactorRequired true or false, passwordMinLength 8 to 128");
      c.loginPolicy = { secondFactorRequired, passwordMinLength };
      return c.loginPolicy;
    }
    case "GET duty":
      return dutyView(c, people.admin.username, role === "admin");
    case "DELETE duty":
      return endDuty();
    case "GET rounds":
      return roundsView(c);
    case "PUT rounds": {
      const { every } = body as { every: S["Rounds"]["every"] };
      if (!["day", "week", "month", "off"].includes(every)) throw new Refused(400, "I do not know this rhythm");
      c.roundsEvery = every;
      return roundsView(c);
    }
    case "GET web-access":
      return c.webAccess;
    case "PUT web-access": {
      const { enabled } = body as S["WebAccess"];
      if (typeof enabled !== "boolean") throw new Refused(400, "enabled is required");
      c.webAccess = { enabled };
      return c.webAccess;
    }
    // What the cell proves to an auditor (E-607): admins, as the API.
    case "GET evidence": {
      if (role !== "admin") throw new Refused(403, "only admins read the audit evidence");
      const since = query.get("since") ?? "";
      if (Number.isNaN(Date.parse(since))) throw new Refused(400, "The period has no start", { detail: "It is the first day the evidence is about." });
      return evidence(c, since, query.get("until"), pendingUpdates(c, false));
    }
    case "GET actions":
      // Newest first, as the API answers.
      return { actions: c.actions.filter((x) => (!query.get("task") || x.task === query.get("task")) && (!query.get("broke") || (x.action.startsWith("notice") && (x.endedAt ?? "9") > (query.get("since") ?? "")))).sort((x, y) => y.startedAt.localeCompare(x.startedAt)) };
    // What was done in one go goes back in one go (E-1033, E-1040), unless somebody has used it since.
    case "POST actions/:name/undo": {
      const a = c.actions.find((x) => x.id === b);
      if (!a) throw new Refused(404, "There is no such entry | The record knows nothing under this number. | Look for it in the audit log (listActions)");
      if (a.undo === "done") throw new Refused(409, "This is undone already | Nothing of it is left to undo. | Look in the audit log who did it (listActions)", { code: "undone" });
      const go = c.actions.filter((x) => x === a || (a.run && x.task === a.task && x.run === a.run && !x.undoneBy)), parts = go.flatMap((x) => x.parts ?? []);
      const used = parts.filter((p) => p.action === "createUser").map((p) => c.users.find((u) => p.targets[0] === `user/${u.username}`)).find((u) => u?.lastLogin);
      if (used) throw new Refused(409, `${used.name} has signed in since`, { code: "in-use", detail: "The account may hold something by now, so an undo leaves it alone.", next: [{ text: `Remove ${used.name} under Team: it says what goes along, and they can come back for 20 days.`, operation: "removeUser" }] });
      const now = new Date().toISOString(), id = String(Math.max(...c.actions.map((x) => Number(x.id))) + 1);
      for (const p of parts) {
        const g = c.groups.find((x) => p.targets[0] === `group/${x.name}`), who = p.targets.slice(1).map((t) => t.slice(5));
        if (!g) continue;
        g.members = p.action === "joinGroup" ? g.members.filter((m) => !who.includes(m)) : [...new Set([...g.members, ...who])];
        for (const u of c.users) u.groups = g.members.includes(u.username) ? [...new Set([...u.groups, g.name])] : u.groups.filter((x) => x !== g.name);
      }
      for (const x of go) Object.assign(x, { undo: "done", undoneBy: id });
      c.actions.unshift({ id, actorKind: "person", actor: me.username, action: "undoAction", targets: [`action/${a.id}`, ...new Set(parts.flatMap((p) => p.targets))], ...(a.task ? { task: a.task } : {}), outcome: "succeeded", startedAt: now, endedAt: now });
      return { tookBack: parts.filter((p) => !p.stays), stays: parts.filter((p) => p.stays) };
    }
    // Who gets in and what leaves (E-511); the names marked expected are kept.
    case "GET boundary":
      return boundary(c, Date.now(), expectedHosts);
    // The record of processing (E-1262).
    case "GET processing":
      return processing(c, expectedHosts);
    case "PATCH processing": {
      const b = body as Partial<typeof saidProcessing>;
      if (b.contact !== undefined) saidProcessing.contact = b.contact;
      if (b.officer !== undefined) saidProcessing.officer = b.officer;
      Object.assign(saidProcessing.apps, b.apps);
      Object.assign(saidProcessing.contracts, b.contracts);
      return processing(c, expectedHosts);
    }
    // Data that may have got out (E-1263).
    case "GET breaches":
      if (role !== "admin" && role !== "auditor") throw new Refused(403, "Only admins and auditors see the cases");
      return breaches();
    case "POST breaches":
      return tellBreach(String((body as { what: string }).what), me.username);
    case "PATCH breaches/:name": {
      const x = changeBreach(b!, body as Record<string, unknown>, me.username);
      if (x === "why") throw new Refused(409, "Why nobody has to be told is missing | The authority may ask for the reason later, so it stays on file. | Say in a sentence why nobody is at risk (updateBreach)");
      if (!x) throw new Refused(404, "This case is not on file | It may be gone after its years, or the link is wrong. | See all cases (listBreaches)");
      return x;
    }
    // The wiring (E-530): admins, auditors and agents.
    case "GET wiring":
      if (role !== "admin" && role !== "auditor") throw new Refused(403, "only admins and auditors read the wiring");
      if (query.get("app") && !c.apps.some((x) => x.name === query.get("app"))) throw new Refused(404, `There is no such app | ${query.get("app")} is no app here. It has another name, or was removed. | See what runs under Apps (listApps)`);
      return wiring(c, Date.now(), query.get("app"), query.get("range") ?? "7d");
    case "PUT apps/:name/expected-hosts": {
      find(c.apps, b!, "app");
      const hosts = (body.hosts as string[] | undefined) ?? [];
      if (hosts.length > 200) throw new Refused(400, `at most 200 names, not ${hosts.length}`);
      expectedHosts[b!] = [...new Set(hosts)].sort();
      return { hosts: expectedHosts[b!] };
    }
    case "GET actions/:name/impact":
      return impact(c, b!);
    case "GET deploys":
      return c.deploys;
    case "GET deploys/:name": {
      const x = find(c.deploys, b!, "deploy");
      return x.waitsFor && x.stage === "Build" ? { ...x, room: stepWaits(c, x.start!.name) } : x;
    }
    case "GET deploys/:name/files": {
      const deploy = find(c.deploys, b!, "deploy");
      const path = query.get("path") ?? "";
      if (deploy.source?.startsWith("sources/office-")) {
        const f = officeFile(path);
        if (!f) throw new Refused(404, `deploy ${deploy.name}'s source has no ${path}`);
        return f;
      }
      if (deploy.name.startsWith("tickets-") && path === "package.json") return { path, text: '{\n  "name": "tickets",\n  "type": "module",\n  "dependencies": {\n    "colour-logger-demo": "^2.1.0",\n    "express": "^5.1.0"\n  }\n}\n' };
      if (/(^|\/)\.env(\.\w+)?$/.test(path)) return { path, text: "MAIL_PASSWORD=\nTRACKER_TOKEN=\n", withheld: "An env file is sent with its names only." };
      return { path, text: deploy.input.text ?? `# ${path} of ${deploy.name}\nFROM node:24-alpine\nWORKDIR /app\nCOPY . .\nRUN npm ci\nEXPOSE 3000\nCMD ["node", "server.js"]\n` };
    }
    // The source's tree: eigen Office's repository, else the files the scan names.
    case "GET deploys/:name/tree": {
      const deploy = find(c.deploys, b!, "deploy");
      if (!deploy.source) throw new Refused(409, `deploy ${deploy.name} fetched no source`);
      if (deploy.source.startsWith("sources/office-")) return officeTree();
      const paths = [...(deploy.detected?.scan?.files ?? []).map((f) => f.path), ...(deploy.detected?.path ? [deploy.detected.path] : [])];
      const files = new Map<string, S["DeployTree"]["files"][number]>();
      for (const p of paths) {
        const parts = p.split("/");
        for (let i = 1; i < parts.length; i++) files.set(parts.slice(0, i).join("/"), { path: parts.slice(0, i).join("/"), kind: "folder" });
        files.set(p, { path: p, kind: "file", size: 900 + p.length * 41 });
      }
      return { files: [...files.values()].sort((x, y) => x.path.localeCompare(y.path)) };
    }

    // A deploy's steps, played at once: read, started, credentials entered.
    case "POST deploys":
    case "POST deploys/:name": {
      if (b && b !== "upload") throw new Refused(404, `The mock has no POST ${path}.`);
      const kind = (b ? "upload" : body.kind) as Cell["deploys"][number]["input"]["kind"];
      const text = (k: string) => (typeof body[k] === "string" ? (body[k] as string) : undefined);
      const input = b ? { kind, file: query.get("file") ?? "upload.zip" } : { kind, url: text("url"), ref: text("ref"), path: text("path"), text: text("text"), catalog: text("catalog"), app: text("app") };
      const given = kind === "image" ? String(input.url).split(/[:@]/)[0] : String(input.file ?? input.url ?? input.catalog ?? input.app ?? kind);
      const name = given.split(/[/:@.]/).filter(Boolean).at(kind === "upload" ? 0 : -1) ?? kind;
      const proposed = name.toLowerCase().replace(/[^a-z0-9-]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40) || "app";
      const deploy: Cell["deploys"][number] = {
        name: `${proposed}-${Math.random().toString(36).slice(2, 6)}`,
        input,
        requester: { kind: "Human", name: me.username },
        cancelled: false,
        revision: 0,
        stage: "Understood",
        summary: "The mock read it as an app with a Dockerfile that listens on port 8080.",
        proposedName: proposed,
        detected: { kind: "dockerfile", path: "Dockerfile", port: 8080 },
        manifest: null,
        history: [{ stage: "Reading", at: now }, { stage: "Understood", at: now }],
        createdAt: now,
        credentials: [],
        ...(query.get("again") ? { start: { ...find(c.deploys, query.get("again")!, "deploy").start!, at: now, follows: query.get("again")! }, stage: "Build" as const } : {}),
      };
      c.deploys.unshift(deploy);
      return deploy;
    }
    case "POST deploys/:name/start":
    case "POST deploys/:name/adjust": {
      const old = find(c.deploys, b!, "deploy");
      if (d === "start" && (old.stage !== "Understood" || old.start)) throw new Refused(409, `${b} is not waiting for its start.`);
      if (d === "adjust" && old.stage !== "WaitingForApproval") throw new Refused(409, `${b} is past its install.`);
      const mode = body.mode === "personal" ? "personal" : "company";
      const appName = String(body.name);
      if (d === "adjust" && appName === old.start?.name && mode === old.start.mode && !body.setup && !body.note) return old;
      nameFree(c, appName, b!);
      const setup = body.setup as S["DeploySetup"] | undefined;
      const deploy = d === "start" ? old : { ...old, name: `${appName}-${Math.random().toString(36).slice(2, 6)}`, createdAt: now, history: [{ stage: "Reading", at: now }] };
      if (d === "adjust") {
        old.cancelled = true;
        old.stage = "Cancelled";
        old.history.push({ stage: "Cancelled", at: now, note: "adjusted" });
        c.deploys.unshift(deploy);
      }
      const note = typeof body.note === "string" && body.note.trim() ? body.note.trim() : "";
      deploy.start = { by: me.username, at: now, name: appName, mode, ...(mode === "personal" ? { owner: me.username } : {}), ...(setup ? { setup } : {}), ...(note ? { note } : {}) };
      // The mock's packer does what the note asks: the service it names runs (E-414).
      const asked = /service (\S+)/.exec(note)?.[1];
      if (asked && deploy.services) deploy.services = deploy.services.map((x) => (x.name === asked || x.of === asked ? { name: x.name, image: x.image, build: x.build, profiles: x.profiles, runs: "app" as const } : x));
      // The mock prepares at once: what the platform found, the person's
      // setup on top, and the install waiting for their one look (E-355).
      deploy.found = { login: setup?.login ?? "proxy", database: setup?.database ?? { use: true, engine: "postgres" }, storage: setup?.storage ?? [{ path: "/data", size: "5Gi" }] };
      if (mode === "company") {
        const change = asks(appName, "install", `${deploy.name}-r0`, { reason: `Deploy ${deploy.name}` });
        c.changes.unshift(change);
        deploy.change = change.name;
        deploy.stage = "WaitingForApproval";
        deploy.summary = `App ${appName} is ready to install: look at what it gets, then install it.`;
      } else deploy.stage = "Build";
      deploy.history.push({ stage: deploy.stage, at: now });
      return deploy;
    }
    case "POST deploys/:name/allow": {
      const deploy = find(c.deploys, b!, "deploy");
      if (!deploy.asks?.length) throw new Refused(409, `Nothing is asked here any more | Someone answered already, or it went on by itself. | Look at the install again. | raw: deploy ${b}`);
      delete deploy.asks;
      delete deploy.question;
      deploy.stage = "Start";
      deploy.summary = "The app starts; the platform checks that it answers.";
      deploy.history.push({ stage: "Start", at: now, note: "You decided what it reaches: the installation goes on." });
      return deploy;
    }
    case "GET own-apps": {
      const day = (d: number) => new Date(Date.now() - d * 86400e3).toISOString();
      const mine = c.apps.filter((a) => a.owner).map((a, i) => ({ name: a.name, title: a.title || a.name, owner: a.owner!, phase: a.phase, url: a.url, since: day(3 + i), reaches: ["Uses the cell's AI models, which can cost money"] }));
      const apps = [
        ...mine,
        { name: "lead-scorer", title: "Lead scorer", owner: "jonas", phase: "Ready", since: day(1), reaches: ["Reaches websites and services on the internet", "Works on a copy of the data of crm, from its backup crm-20261211-0200"] },
        { name: "shift-planner", title: "Shift planner", owner: "jonas", phase: "Ready", since: day(12), reaches: [] },
        { name: "label-printer", title: "Label printer", owner: "mia", phase: "Ready", since: day(30), reaches: ["Reaches Label printer in your own network, port 9100"] },
      ].filter((a) => !c.ended?.includes(a.name));
      return { policy: c.ownPolicy ?? { who: "admins", missing: ["the cell has no second domain for own apps (appsDomain)"] }, perPerson: 5, apps, spent: { jonas: 7.4, mia: 0, [me.username]: 1.2 }, limit: 10, currency: "EUR" };
    }
    case "PUT own-apps/policy": {
      const who = String((body as { who?: string }).who);
      if (who === "everyone" && !c.ownPolicy) throw new Refused(409, "everyone may start own apps once the cell has every wall they need; missing: the cell has no second domain for own apps (appsDomain)");
      c.ownPolicy = { who: who === "everyone" ? "everyone" : "admins", missing: [] };
      return c.ownPolicy;
    }
    case "DELETE apps/:name": {
      c.ended = [...(c.ended ?? []), b!];
      c.apps = c.apps.filter((a) => a.name !== b);
      return asks(b!, "remove", `${b}-remove-${Math.random().toString(36).slice(2, 7)}`, { reason: "remove " + b, phase: "Running" });
    }
    case "GET apps/:name/data-copy":
      return [
        { app: "nextcloud", title: "Nextcloud", backup: "nextcloud-20261211-0200", at: new Date(Date.now() - 10 * 3600e3).toISOString(), size: "4Gi", fits: true },
        { app: "invoices", title: "Invoices", backup: "invoices-20261211-0200", at: new Date(Date.now() - 10 * 3600e3).toISOString(), size: "1Gi", fits: true },
        { app: "erp", title: "ERP", backup: "erp-20261211-0200", at: new Date(Date.now() - 10 * 3600e3).toISOString(), size: "120Gi", fits: false },
      ];
    case "POST apps/:name/data-copy": {
      const a = find(c.apps, b!, "app");
      const from = String((body as { from?: string }).from);
      return add(c, asks(a.name, "update", `${a.name}-update-${Math.random().toString(36).slice(2, 7)}`, {
        risk: "medium", patch: { needs: { database: { engine: "postgres", copyOf: { app: from, backup: `${from}-20261211-0200` } } } },
        reason: `Put a copy of the data of ${from}, from its backup of last night, into ${a.name}, the own app of ${me.username}. Only ${me.username} opens it; it replaces what its database holds now, and goes when the app goes.`,
      }));
    }
    case "GET apps/:name/wishes": {
      const a = find(c.apps, b!, "app");
      const internet = (a.spec as { needs?: { internet?: boolean } }).needs?.internet;
      return a.owner && !internet ? [{ key: "internet", hosts: ["api.open-meteo.com", "quotes.example.org"], line: "Error: getaddrinfo ENOTFOUND api.open-meteo.com at GetAddrInfoReqWrap.onlookupall [as oncomplete]" }] : [];
    }
    case "POST deploys/:name/cancel": {
      const deploy = find(c.deploys, b!, "deploy");
      if (deploy.stage === "Ready" || deploy.stage === "Failed") throw new Refused(409, `${b} has ended.`);
      deploy.cancelled = true;
      deploy.stage = "Cancelled";
      deploy.history.push({ stage: "Cancelled", at: now, note: `cancelled by ${me.username}` });
      return deploy;
    }
    case "POST deploys/:name/again": {
      const old = find(c.deploys, b!, "deploy");
      if (c.deploys.some((x) => x.start?.follows === old.name)) throw new Refused(409, `${b} ran again already.`);
      const note = typeof body.note === "string" ? body.note.trim() : "";
      if (note && !old.start) throw new Refused(400, `note: deploy ${old.name} was never started, so no packer reads it`);
      const deploy = { ...old, name: `${old.start?.name ?? old.name}-${Math.random().toString(36).slice(2, 6)}`, stage: "Reading" as const, summary: "", question: undefined, detected: undefined, services: undefined, app: undefined, appUID: undefined, task: undefined, change: undefined, cancelled: false, createdAt: now, history: [{ stage: "Reading", at: now }], ...(old.start ? { start: { ...old.start, at: now, follows: old.name, ...(note ? { note } : { note: undefined }), ...(old.appUID ? { appUID: old.appUID } : {}) } } : {}) };
      if (typeof body.text === "string" && body.text) deploy.input = { ...old.input, text: body.text };
      if (typeof body.ref === "string" && body.ref) deploy.input = { ...old.input, ref: body.ref };
      c.deploys.unshift(deploy);
      if (deploy.adapts && deploy.start?.name === "vikunja") again(c, deploy, () => tell({ type: "MODIFIED", kind: "Deploy", name: deploy.name }));
      return deploy;
    }
    case "PUT deploys/:name/updates": {
      const deploy = find(c.deploys, b!, "deploy");
      if (deploy.input.kind !== "git" || !deploy.start) throw new Refused(400, `${b} is no started Git deploy.`);
      if (body.follow === "commits" && /^v?\d/.test(deploy.input.ref ?? "")) throw new Refused(400, `${deploy.input.ref} is no branch, so it gets no new commits.`);
      if (body.follow === "hold") delete deploy.updates;
      else deploy.updates = { follow: body.follow as "commits" | "releases", ...(body.follow === "releases" ? { since: "v1.3.0" } : {}), ...(body.apply ? { apply: body.apply as "apply" | "wait" } : {}) };
      return deploy;
    }
    case "PUT apps/:name/credentials": {
      const a = find(c.apps, b!, "app");
      const values = (body.values ?? {}) as Record<string, string>;
      for (const [k, v] of Object.entries(values)) {
        const cred = a.credentials.find((x) => x.name === k);
        if (!cred) throw new Refused(400, `app ${b} reads no credential "${k}"`);
        if (!v && !cred.optional) throw new Refused(400, `credential ${k}: ${b} needs it, so it cannot be taken away`);
        cred.set = !!v; // the mock keeps no value, as the platform returns none
        a.without = a.without.filter((w) => w.name !== k);
        if (!v) a.without.push({ need: "credential", name: k, message: `${cred.without || k}: ${k} is not set` });
      }
      return undefined;
    }
    case "PUT deploys/:name/credentials": {
      const deploy = find(c.deploys, b!, "deploy");
      if (!deploy.start || deploy.cancelled) throw new Refused(409, `${b} is not started or cancelled.`);
      const values = (body.values ?? {}) as Record<string, string>;
      for (const k of Object.keys(values)) {
        const cred = deploy.credentials.find((x) => x.name === k);
        if (!cred) throw new Refused(400, `${k} is none of the deploy's credentials.`);
        cred.set = true; // the mock keeps no value, as the platform returns none
      }
      if (deploy.stage === "WaitingForYou" && deploy.credentials.every((x) => x.set || x.optional)) {
        deploy.stage = "Start";
        delete deploy.question;
        deploy.history.push({ stage: "Start", at: now, note: "Credentials entered." });
      }
      return undefined;
    }
    // ponytail: every word must start a word of the title or text, or the
    // entry is about the same (ABOUT); the mock knows no phrases, or and
    // ranking.
    case "GET context": {
      const [q, app] = [query.get("q") ?? "", query.get("app") ?? ""];
      if ([...q].length > 500) throw new Refused(400, "q: at most 500 characters of UTF-8");
      if (app && !APP.test(app)) throw new Refused(400, `app ${app} is no app name`);
      const most = limit(query.get("limit") || "10");
      const words = (s: string) => s.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean);
      const asked = words(q);
      const seen = c.context.filter(readable).filter((e) => !app || e.app === app);
      const has = (e: Known) => asked.every((w) => words(`${e.title} ${e.body ?? ""}`).some((h) => h.startsWith(w)));
      const means = asked.length && learned(c) ? about(q) : [];
      return [...seen.filter(has), ...seen.filter((e) => !has(e) && e.kind !== "reference" && about(e.title, e.body).some((t) => means.includes(t))).slice(0, 5).map((e) => ({ ...e, similar: true }))]
        .slice(0, most)
        .map(({ body, ...e }) => ({ ...asRead(e, c), ...(asked.length && body ? { snippet: body.split("\n")[0] } : {}) }));
    }
    case "GET context/:name/similar": {
      const e = c.context.find((x) => x.id === b && readable(x));
      if (!e) throw new Refused(404, `This entry is not there, or not for you | Only those it is shared with can read it. | Ask whoever sent you the link. | raw: entry ${b}, ${me.username}`);
      if (!learned(c) || e.kind === "guide" || e.kind === "reference") return [];
      const mine = about(e.title, e.body);
      const linked = relations(c, e.id);
      return c.context
        .filter((x) => x.id !== e.id && readable(x) && x.kind !== "reference" && x.kind !== "guide" && said.get(pair(x.id, e.id)) !== "" && !linked.some((l) => l.id === x.id) && about(x.title, x.body).some((t) => mine.includes(t)))
        .slice(0, 3)
        .map((x) => ({ id: x.id, title: x.title, app: x.app, kind: x.kind, updatedAt: x.updatedAt, why: ["About the same"], by: "meaning" }));
    }
    case "GET knowledge-search":
      return searchView(c);
    case "PUT knowledge-search": {
      let by = String(body.by ?? "");
      const name = by.split("/")[0]!;
      if (!["cell", "off"].includes(by)) {
        const has = searchView(c).providers.find((p) => p.name === name);
        if (!has) throw new Refused(400, "by: off, cell, or a provider set under Organization, Models, with or without /<model>");
        if (has.has === "no") throw new Refused(400, `${name} has no model that makes vectors, which the search needs`);
        if (by.includes("/") && !/embed|bge/.test(by)) throw new Refused(400, `${by} makes no vectors: the model answered 404: no such model`);
        if (by === name) by = `${name}/${has.models[0]}`;
        const model = by.slice(name.length + 1);
        c.modelsBudget.prices[model] ??= { input: c.embedders[name]?.find(([m]) => m === model)?.[1] ?? 0, output: 0 };
        c.modelsBudget.spent.knowledge = 0.0003;
      }
      c.knowledgeSearch = { by, with: by, since: Date.now() };
      c.cellModels = c.cellModels.filter((m) => !m.search);
      if (by === "cell") c.cellModels.unshift(searchModel(0));
      return searchView(c);
    }
    case "GET context/:name": {
      if (b === "graph") {
        const { seen: es, all } = linksOf(c);
        const links = new Map<string, S["ContextGraph"]["links"][number]>();
        for (const t of all) {
          const was = links.get(pair(t.from, t.to));
          const by = says(t.kind) as S["ContextGraph"]["links"][number]["by"];
          if (!was || order.indexOf(by) < order.indexOf(was.by)) links.set(pair(t.from, t.to), { from: t.from, to: t.to, by });
        }
        return { entries: es.map(({ id, title, app, kind, externalId, owner, updatedAt }) => ({ id, title, app, kind, externalId, mine: owner === me.username && !externalId, updatedAt })), links: [...links.values()], more: false };
      }
      const e = c.context.find((x) => x.id === b && readable(x));
      if (!e) throw new Refused(404, `There is no entry ${b} that ${me.username} may read.`);
      return { ...asRead(e, c), links: relations(c, e.id) };
    }
    case "PUT context/:name/links/:id":
    case "DELETE context/:name/links/:id": {
      for (const id of [b, e]) if (!c.context.some((x) => x.id === id && readable(x))) throw new Refused(404, `This entry is not there, or not for you | Only those it is shared with can read it. | Ask whoever sent you the link. | raw: entry ${id}, ${me.username}`);
      if (b === e) throw new Refused(400, "an entry is not linked to itself");
      said.set(pair(b!, e!), method === "PUT" ? me.username : "");
      return undefined;
    }
    case "POST context": {
      seen(c);
      const e = { id: String(++lastEntry), owner: me.username, createdAt: now, updatedAt: now, ...written(body, c) };
      c.context.unshift(e);
      return asRead(e, c);
    }
    case "PUT context/:name":
    case "DELETE context/:name": {
      const i = c.context.findIndex((e) => e.id === b && e.owner === me.username && !e.externalId);
      seen(c);
      if (i < 0) throw new Refused(404, `No entry ${b} of ${me.username}: only its owner changes an entry.`);
      if (method === "DELETE") return void c.context.splice(i, 1);
      const { updatedAt, ...change } = body;
      // Go's zero time counts as none.
      const at = instant(updatedAt);
      if (!at || at.key === instant("0001-01-01T00:00:00Z")?.key) throw new Refused(400, "updatedAt: when the entry was last changed, as read");
      if (at.key !== instant(c.context[i].updatedAt)?.key) throw new Refused(409, `the entry changed since it was read: ${b}: read it again and change what it says now`);
      const fresh = written(change, c, c.context[i].readers);
      const { id, owner, createdAt } = c.context[i];
      // The version moves on, also when the clock repeats or goes back.
      const next = new Date(Math.max(Date.parse(now), at.ms + 1)).toISOString();
      return asRead((c.context[i] = { id, owner, createdAt, updatedAt: next, ...fresh }), c);
    }
    case "GET mailboxes":
      return c.mailboxes;

    case "DELETE users/:name": {
      const u = c.users.find((x) => x.username === b);
      if (!u) throw new Refused(404, `Nobody here has this name | "${b}" left, or was renamed. | See who is there (listUsers)`);
      if (u.username === me.username) throw new Refused(400, "you cannot remove yourself; another admin can");
      const box = query.get("mailbox") === "true";
      // Their own apps go with them, their assistant too (E-524).
      const ownApps = ownedBy(c, b!).map((a) => ({ ...a, change: `${a.name}-remove-${Math.random().toString(36).slice(2, 7)}` }));
      c.apps = c.apps.filter((a) => a.owner !== b);
      const helper = others.findIndex((o) => o.person === b);
      if (helper >= 0) others.splice(helper, 1);
      const lockedComputers = leaveComputers(b!);
      if (query.get("now") === "true" || u.machine) {
        c.users = c.users.filter((x) => x !== u);
        if (box || u.mailboxGoes) c.mailboxes.mailboxes = c.mailboxes.mailboxes.filter((m) => m.name !== b);
        return ownApps.length || lockedComputers.length ? { ownApps, lockedComputers } : undefined;
      }
      u.active = false;
      u.deleteAt ??= new Date(Date.now() + 20 * 24 * 3600_000).toISOString();
      delete u.leave;
      if (box) u.mailboxGoes = true;
      return { ...u, ...(ownApps.length ? { ownApps } : {}), ...(lockedComputers.length ? { lockedComputers } : {}) };
    }
    case "PUT users/:name/leave":
    case "DELETE users/:name/leave": {
      const u = c.users.find((x) => x.username === b);
      if (!u) throw new Refused(404, `Nobody here has this name | "${b}" left, or was renamed. | See who is there (listUsers)`);
      if (u.username === me.username) throw new Refused(400, "you cannot set your own leave; another admin can");
      if (method === "DELETE") return void delete u.leave;
      const q = body as { at: string; mailbox?: "stays" | "goes" | "shared"; reader?: string };
      if (!(Date.parse(q.at) > Date.now())) throw new Refused(400, "That time is over");
      u.leave = { at: new Date(q.at).toISOString(), mailbox: q.mailbox ?? "stays", ...(q.reader ? { reader: q.reader } : {}), by: me.username };
      return u;
    }
    case "POST users/:name/lock":
    case "POST users/:name/unlock": {
      const u = c.users.find((x) => x.username === b);
      if (!u) throw new Refused(404, `Nobody here has this name | "${b}" left, or was renamed. | See who is there (listUsers)`);
      u.active = d === "unlock";
      if (u.active) {
        if (u.deleteAt) delete u.leave;
        delete u.deleteAt;
        delete u.mailboxGoes;
        returnComputers(b!);
      }
      return u;
    }
    case "POST users/:name/mailbox": {
      const u = c.users.find((x) => x.username === b);
      if (!u) throw new Refused(404, `Nobody here has this name | "${b}" left, or was renamed. | See who is there (listUsers)`);
      if (c.mailboxes.mailboxes.some((m) => m.name === b)) throw new Refused(409, "There is already such a mailbox | Each address has one. | Open the one that is there (getMail)");
      startMail(c);
      const m = { name: b!, address: `${b}@${c.mailboxes.domain}`, description: u.name, created: now, used: 0, person: "active" as const, passwords: [],
        apps: c.apps.filter((a) => (a.spec as { needs?: { mailboxes?: boolean } }).needs?.mailboxes).map((a) => ({ name: a.name, title: a.title || a.name })) };
      c.mailboxes.mailboxes = [...c.mailboxes.mailboxes, m].sort((x, y) => x.name.localeCompare(y.name));
      return m;
    }
    case "POST users/:name/mailbox/share": {
      const m = find(c.mailboxes.mailboxes, b!, "mailbox");
      c.mailboxes.mailboxes = c.mailboxes.mailboxes.filter((x) => x !== m);
      const v = { name: m.name, address: m.address, description: String(body.description || m.description || m.name), created: now, used: m.used, people: [], apps: [] };
      c.mailboxes.shared = [...c.mailboxes.shared, v].sort((x, y) => x.name.localeCompare(y.name));
      return v;
    }
    case "POST shared-mailboxes": {
      const name = String(body.name ?? "");
      if (!/^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$/.test(name)) throw new Refused(400, `"${name}" does not work as an address | It takes small letters, digits, dots, dashes and underscores. | Try one like contact.`);
      if (c.users.some((u) => u.username === name))
        throw new Refused(409, `${name}@${c.mailboxes.domain} belongs to ${name}`, { code: "person-has-address", detail: "Their own mailbox has, or would get, this address." });
      if (c.mailboxes.mailboxes.some((m) => m.name === name) || c.mailboxes.shared.some((m) => m.name === name)) throw new Refused(409, `${name}@${c.mailboxes.domain} is taken`);
      startMail(c);
      const v = { name, address: `${name}@${c.mailboxes.domain}`, description: String(body.description ?? name), created: now, used: 0, people: [], apps: [] };
      c.mailboxes.shared = [...c.mailboxes.shared, v].sort((x, y) => x.name.localeCompare(y.name));
      return v;
    }
    case "DELETE shared-mailboxes/:name":
      find(c.mailboxes.shared, b!, "shared mailbox");
      c.mailboxes.shared = c.mailboxes.shared.filter((m) => m.name !== b);
      return undefined;
    case "PUT shared-mailboxes/:name/people/:username": {
      const m = find(c.mailboxes.shared, b!, "shared mailbox");
      const u = c.users.find((x) => x.username === e);
      if (!u) throw new Refused(404, `Nobody here has this name | "${e}" left, or was renamed. | See who is there (listUsers)`);
      if (!c.mailboxes.mailboxes.some((x) => x.name === e))
        throw new Refused(409, `${u.name || e} has no mailbox here`, { code: "no-mailbox", detail: "People read a shared mailbox with the login of their own mailbox." });
      const p = { username: u.username, name: u.name, sends: !!body.sends, state: u.active ? ("reads" as const) : ("locked" as const) };
      m.people = [...m.people.filter((x) => x.username !== e), p].sort((x, y) => (x.name || x.username).localeCompare(y.name || y.username));
      return m;
    }
    case "DELETE shared-mailboxes/:name/people/:username": {
      const m = find(c.mailboxes.shared, b!, "shared mailbox");
      if (!m.people.some((x) => x.username === e)) throw new Refused(404, `${e} does not use this mailbox | So there is nothing to take away. | Look at its people again.`);
      m.people = m.people.filter((x) => x.username !== e);
      return m;
    }
    case "PUT shared-mailboxes/:name/apps/:app": {
      const m = find(c.mailboxes.shared, b!, "shared mailbox");
      const app = find(c.mailboxes.mailApps, e!, "app");
      m.apps = [...m.apps.filter((x) => x.name !== e), { ...app, sends: !!body.sends, state: "reads" as const }];
      return m;
    }
    case "DELETE shared-mailboxes/:name/apps/:app": {
      const m = find(c.mailboxes.shared, b!, "shared mailbox");
      m.apps = m.apps.filter((x) => x.name !== e);
      return m;
    }
    case "DELETE users/:name/mailbox":
      find(c.mailboxes.mailboxes, b!, "mailbox");
      c.mailboxes.mailboxes = c.mailboxes.mailboxes.filter((m) => m.name !== b);
      return undefined;
    case "POST users/:name/mailbox/passwords": {
      const m = find(c.mailboxes.mailboxes, b!, "mailbox");
      const p = { id: String(Date.now()), description: String(body.description ?? ""), created: now };
      m.passwords.push(p);
      return { ...p, secret: "mock-" + Math.random().toString(36).slice(2, 18) };
    }
    case "DELETE users/:name/mailbox/passwords/:id": {
      const m = find(c.mailboxes.mailboxes, b!, "mailbox");
      if (!m.passwords.some((p) => p.id === f)) throw new Refused(404, "This mail password is not there any more | It was removed already. | Nothing to do here.");
      m.passwords = m.passwords.filter((p) => p.id !== f);
      return undefined;
    }

    case "POST apps": {
      // A database of the cell on its own (E-372): asked like an install.
      if (body.database) {
        const name = String(body.name ?? "");
        const engine = String((body.database as { engine?: string }).engine ?? "");
        if (c.apps.some((a) => a.name === name)) throw new Refused(409, `app "${name}" is already installed`);
        if (engine !== "postgres" && ["mysql", "sys", "information_schema", "performance_schema"].includes(name.replaceAll("-", "_")))
          throw new Refused(400, `${name} is the name of a schema the ${engine === "mariadb" ? "MariaDB" : "MySQL"} server keeps for itself: pick another name, such as ${name}-data`);
        return add(c, asks(name, "install", `${name}-install-${c.changes.length}`, { reason: `add database ${name}, for apps and clients to share` }));
      }
      // An install from the catalog; its approval adds the app as Installing.
      const entry = find(c.catalog, String(body.catalog ?? ""), "catalog entry");
      if (c.apps.some((a) => a.name === entry.name)) throw new Refused(409, `app "${entry.name}" is already installed`);
      const fit = weigh(c, { apps: [{ catalog: entry.name }] }).wishes[0]!;
      if (fit.fits === "no" && !body.whenRoom) throw new Refused(409, `${entry.title} has no room yet`, { code: "no-room", detail: fit.why, ways: ways(c) });
      return add(c, asks(entry.name, "install", `${entry.name}-install-${c.changes.length}`, {
        reason: String(body.reason ?? ""),
        ...(fit.fits === "no" ? { phase: "Pending" as const, waitsFor: "no-room" as const, message: `Waits for room. ${fit.why}`, approval: { required: true, decision: "Approved" as const, by: me.username, at: now } } : {}),
      }));
    }
    case "POST room":
      return weigh(c, body);
    case "GET requests":
    case "GET requests/:name":
    case "POST requests/:name/decision": {
      if (role !== "admin") throw new Refused(403, "Only an admin reads what staff ask for.");
      if (!c.requests.length && !c.sample) c.requests = requests(c, Date.now());
      if (!b) return c.requests.filter((x) => query.get("waits") !== "true" || x.waits).sort((x, y) => y.changedAt.localeCompare(x.changedAt));
      const asked = c.requests.find((x) => x.people.some((p) => p.request === b));
      if (!asked) throw new Refused(404, `This request is not there any more | It was withdrawn, or the link is old. | Look at your open requests. | raw: "${b}"`);
      if (method === "GET") {
        const git = query.get("git");
        const url = git ?? query.get("image");
        return withInstead(c, asked, { catalog: query.get("catalog"), app: query.get("app"), source: url ? { kind: git ? "git" : "image", url } : undefined });
      }
      if (asked.decision) throw new Refused(409, `This was decided already | Someone was faster. | Look at it again. | raw: request ${b} is ${asked.state}`);
      const instead = body.instead as { catalog?: string; app?: string; source?: S["RequestSource"] } | undefined;
      const seen = withInstead(c, asked, instead ?? {});
      const said = String(body.text ?? "").trim();
      const moved = (to: Partial<S["Request"]>, state = to.state!) => {
        Object.assign(asked, to, { changedAt: new Date().toISOString() });
        if (body.outcome !== "ask") asked.people.forEach((p) => (p.state = state));
        tell({ type: "MODIFIED", kind: "Request", name: asked.id, phase: asked.state });
      };
      if (body.outcome !== "yes" && !said) throw new Refused(400, "text: the reason of a no or the question, 1 to 2000 characters");
      if (body.outcome === "ask") {
        const p = asked.people.find((x) => x.request === b)!;
        p.messages.push({ at: now, from: "admin", name: me.username, text: said });
        p.state = "question";
        moved({ state: "question", waits: false });
      } else if (body.outcome === "no") {
        moved({ state: "declined", waits: false, decision: { outcome: "no", by: me.username, at: now, why: said } });
      } else {
        if (body.revision !== seen.revision) throw new Refused(409, `This request changed since you looked at it | Your decision might mean something else now. | Look at it again, then decide. | raw: request ${b}`);
        const app = { name: seen.plan?.app ?? "app", title: instead?.source ? instead.source.url : (seen.plan?.title ?? "") };
        moved({ state: "setup", waits: false, decision: { outcome: "yes", by: me.username, at: now }, app });
        setTimeout(() => moved({ state: "ready", app: { ...app, url: `https://${app.name}.example.org` } }), 12000);
      }
      return asked;
    }
    case "POST changes/:name/approve":
    case "POST changes/:name/reject": {
      const change = find(c.changes, b!, "change");
      const approved = d === "approve";
      if (change.phase !== "WaitingForApproval" && (approved || !change.waitsFor)) throw new Refused(409, `${b} does not wait for a decision.`);
      if (approved && typeof body.revision !== "string") throw new Refused(400, `an approval names the revision of app ${change.app} it saw: send the change's revision`);
      // Meet changes under its port change, so approving it is refused.
      if (approved && (body.revision !== (change.revision ?? "") || change.name === "meet-ports-4hd2"))
        throw new Refused(409, `${c.apps.find((a) => a.name === change.app)?.title || change.app} changed since you looked at this change`, {
          code: "app-changed",
          detail: "Another change reached the app after you opened this one, so an approval now could cover something you did not see.",
          next: [{ text: "Look at the change again, then decide." }],
          evidence: `/v0/changes/${change.name}`,
        });
      if (approved && Array.isArray(body.checks)) {
        if (!["update", "install", "restart"].includes(change.action)) throw new Refused(400, "checks: checks are only for update, install and restart");
        change.checks = body.checks.map((k: Record<string, unknown>) => ({ ...k, observed: null, before: null, at: null })) as typeof change.checks;
      }
      // Approved with another version or setting (E-527).
      if (approved && body.patch && typeof body.patch === "object") {
        if (!change.editable) throw new Refused(409, "This change cannot be edited", { code: "not-editable", detail: "Only an update's own patch is edited.", next: [], evidence: `/v0/changes/${change.name}` });
        const v = (body.patch as { version?: string }).version;
        change.proposed = change.patch as typeof change.proposed;
        change.patch = { ...body.patch, ...(v ? { digests: { [v]: `sha256:${"7e".repeat(32)}` } } : {}) };
      }
      const reason = approved ? "" : String(body.reason ?? "").trim();
      change.approval = { ...change.approval, decision: approved ? "Approved" : "Rejected", by: me.username, at: now, ...(reason ? { reason } : {}) };
      change.phase = approved ? "Succeeded" : "Rejected";
      delete change.waitsFor;
      change.startedAt = approved ? now : null;
      change.finishedAt = now;
      if (approved) took(c, change);
      // A new admin password (E-635) takes a moment, as on a cell.
      if (approved && change.action === "password") {
        change.phase = "Running";
        change.finishedAt = null;
        setTimeout(() => {
          c.signIns[change.app] = { values: [{ label: "Password", value: `new-${Date.now().toString(36)}`, login: c.signIns[change.app]?.values[0]?.login ?? "admin", source: "reset", where: change.name, context: "" }] };
          change.phase = "Succeeded";
          change.finishedAt = new Date().toISOString();
          tell({ type: "MODIFIED", kind: "ChangeRequest", name: change.name, app: change.app, phase: change.phase });
        }, 3000);
      }
      if (approved && change.action === "restore" && change.restores && !change.path) goesBack(c, change);
      // A pause or a start (E-569) takes effect at once in the mock.
      const pausing = c.apps.find((a) => a.name === change.app);
      const pause = (change.patch as { paused?: boolean | null } | null)?.paused;
      if (approved && pausing && change.patch && "paused" in change.patch) {
        pausing.phase = pause ? "Paused" : "Ready";
        pausing.paused = pause ? { since: now, by: change.requester.name, ...(change.reason ? { reason: change.reason } : {}) } : undefined;
        pausing.conditions = [{ type: "Ready", status: "True", reason: pause ? "Paused" : "Healthy" }];
        (pausing.spec as { paused?: boolean }).paused = !!pause;
      }
      const guarded = c.apps.find((a) => a.name === change.app && a.firstSignIn.pending);
      if (approved && guarded && (change.patch as { firstSignIn?: { pending: null } } | null)?.firstSignIn) guarded.firstSignIn = { ...guarded.firstSignIn, pending: false };
      // Who may open the app (setAccess) is its groups once approved.
      const opensTo = (change.patch as { access?: { groups?: string[] } } | null)?.access?.groups;
      const opened = c.apps.find((a) => a.name === change.app);
      if (approved && opened && Array.isArray(opensTo)) opened.groups = opensTo;
      const brings = (change.patch as { connector?: { off: boolean | null } } | null)?.connector;
      const brought = c.apps.find((a) => a.name === change.app)?.knowledge;
      if (approved && brings && brought) Object.assign(brought, brings.off ? { off: true, entries: 0, total: undefined, problem: undefined } : { off: false, at: undefined, since: undefined });
      // What the platform reads itself (E-920): on, off, or parts of it kept out.
      const reads = (change.patch as { knowledge?: { read?: boolean; leaveOut?: string[] } } | null)?.knowledge;
      if (approved && reads && opened && brought) {
        opened.spec = { ...opened.spec, knowledge: { ...(opened.spec as { knowledge?: object }).knowledge, ...reads } };
        if (reads.leaveOut) {
          const out = reads.leaveOut;
          brought.leaveOut = out;
          brought.places = brought.places?.map((p) => (out.includes(p.name) ? { ...p, read: 0, skipped: "leftOut" } : p.skipped === "leftOut" ? { ...p, read: p.found, skipped: undefined } : p));
        }
        if (reads.read === false) Object.assign(brought, { off: true, entries: 0, total: undefined, since: undefined, at: undefined, places: undefined });
        if (reads.read) {
          Object.assign(brought, { off: false });
          setTimeout(() => {
            Object.assign(brought, { entries: 214, total: 214, since: new Date().toISOString(), at: new Date().toISOString(), places: [{ name: "memo", kind: "table", title: "Memos", found: 214, read: 214 }, { name: "attachment", kind: "table", title: "Attachments", found: 31, read: 31 }] });
            tell({ type: "MODIFIED", kind: "App", name: opened.name, phase: opened.phase });
          }, 8000);
        }
      }
      const entry = c.catalog.find((e) => e.name === change.app);
      if (approved && change.action === "install" && entry) {
        const app: S["App"] = { ...(c.apps[0] ?? c.sample)!, name: entry.name, uid: `uid-${entry.name}`, title: entry.title, usedFor: entry.usedFor, version: entry.version, runningVersion: "", phase: "Installing", downloads: entry.downloads, url: `https://${entry.subdomain}.${c.mailboxes.domain}`, groups: [], lastBackup: null, conditions: [], ports: [], hosts: [], spec: { title: entry.title, version: entry.version, access: { subdomain: entry.subdomain, auth: { mode: entry.auth } } } };
        c.apps.push(app);
        setTimeout(() => {
          app.phase = "Ready";
          app.runningVersion = entry.version;
          app.conditions = [{ type: "Ready", status: "True", reason: "Healthy" }];
          tell({ type: "MODIFIED", kind: "App", name: app.name, phase: app.phase });
        }, c.sample ? 5000 + 4000 * c.apps.filter((a) => a.phase === "Installing").length : 20000); // in a new cell one after the other
      }
      const made = c.deploys.find((x) => x.change === change.name);
      if (made && approved) {
        made.stage = "Ready";
        made.app = change.app;
        made.url = `https://${change.app}.example.org`;
        made.summary = `App ${change.app} runs.`;
        made.history.push({ stage: "Ready", at: now });
        ran(c, change.name);
      }
      tell({ type: "MODIFIED", kind: "ChangeRequest", name: change.name, app: change.app, phase: change.phase });
      return change;
    }
    case "POST changes/:name/undo": {
      const done = find(c.changes, b!, "change");
      if (!["update", "restore"].includes(done.action) || done.phase !== "Succeeded") throw new Refused(409, `change ${b} is no update or restore that went through: nothing to undo`);
      const undo: Change = {
        ...done,
        name: `${done.app}-${done.action}-undo-${c.changes.length}`,
        ...(done.action === "restore" ? { risk: "high" as const, restores: done.backup ?? `${done.name}-pre` } : {}),
        reason: `Undo of ${done.name}`,
        undoes: done.name,
        requester: { kind: "Human" as const, name: me.username },
        approval: { required: true, decision: "Approved", by: me.username, at: now },
        task: undefined,
        createdAt: now,
        startedAt: now,
        finishedAt: now,
      };
      if (undo.action === "restore") goesBack(c, undo);
      return add(c, undo);
    }
    case "POST tasks": {
      const kind = body.kind as Cell["tasks"][number]["kind"];
      const name = `${kind}-mock-${c.tasks.length}`;
      const attachments = sent(c, body.attachments, name);
      const task: Cell["tasks"][number] = {
        name,
        kind,
        ...(attachments.length ? { attachments } : {}),
        app: typeof body.app === "string" ? body.app : "",
        input: typeof body.input === "string" ? body.input : "",
        ...(body.about ? { about: body.about as Cell["tasks"][number]["about"] } : {}),
        ...(kind === "round" ? { requester: { kind: "Operator", name: "cell-operator" }, askedBy: me.username } : { requester: { kind: "Human", name: me.username } }),
        phase: "Running",
        assignee: `cell-agent-${kind === "package" ? "packer" : "ops"}.mock`,
        createdAt: now,
        startedAt: now,
        finishedAt: null,
        result: "",
        answer: null,
        reply: null,
        queued: [],
        proposal: null,
        todos: [],
        rights: [],
        stopped: null,
        steps: [],
        attempt: 0,
      };
      c.tasks.unshift(task);
      tell({ type: "ADDED", kind: "Task", name: task.name, phase: task.phase });
      // A question is worked on and answered, so the conversation can be walked.
      if (kind === "ask" || kind === "round") begin(c, task, task.input);
      return task;
    }
    case "PUT backup-target": {
      // Checked for a few seconds, then in use; the mock checks nothing but the folder "old-cell", which holds another cell's backups (E-1784).
      if (c.backupTarget.check?.state === "checking") throw new Refused(409, "a backup target is being checked; wait for its result");
      const q = body as S["BackupTargetRequest"];
      const message = q.prefix === "old-cell" ? "The folder old-cell is in use already. What is in it stays as it is, and this cell uses old-cell-4f2a9c." : undefined;
      if (message) q.prefix = "old-cell-4f2a9c";
      const type = q.type ?? "s3";
      const port = q.port ?? (type === "sftp" ? 22 : 445);
      const root = [type === "s3" ? (q.bucket ??= "mueller-bau-backups-x7k2qa") : type === "smb" ? q.share : "", q.prefix || c.backupTarget.prefix].filter(Boolean).join("/");
      const where = type === "sftp" || type === "smb" ? `${type}://${q.host}:${port}/${root}` : `${(q.endpoint ?? "").replace(/\/$/, "")}/${root}`;
      const check = { state: "checking" as const, target: where, at: now, by: me.username };
      c.backupTarget = { ...c.backupTarget, check };
      setTimeout(() => {
        const t: S["BackupTarget"] = { configured: true, kind: type, where, prefix: q.prefix || c.backupTarget.prefix, sheet: { ...c.backupTarget.sheet, current: false } };
        if (type === "s3") Object.assign(t, { endpoint: q.endpoint, region: q.region ?? "us-east-1", bucket: q.bucket, accessKey: q.accessKey });
        else Object.assign(t, { endpoint: q.endpoint, host: q.host, port: type === "webdav" ? undefined : port, user: q.user, share: q.share, domain: q.domain, vendor: q.vendor });
        if (type === "sftp") t.hostKeys = ["ssh-ed25519 SHA256:pUQ4gk2Hn3mXxL3W8nX5vE0dYp9n1VQ6xqzK2mR7cJo", "ecdsa-sha2-nistp256 SHA256:Bq2m7xW0yJ4Vh1t8LkE3sZ9rN6cU5aP2dG7fQ0iHwXk"];
        c.backupTarget = { ...t, check: { ...check, state: "passed", message, at: new Date().toISOString() } };
      }, 4000);
      return c.backupTarget;
    }
    case "PUT backup-places/:name": {
      // A place for a copy (E-565): checked for a few seconds, then copying; the mock checks nothing.
      if (role !== "admin") throw new Refused(403, "only admins add a place for the backups");
      if (c.backupTarget.check?.state === "checking" || c.backupTarget.placeCheck?.state === "checking") throw new Refused(409, "Another place is being checked right now | One at a time, so each gets a clear result. | Wait for it: two minutes at most.");
      const q = body as S["BackupPlaceRequest"];
      const root = `${(q.bucket ??= "mueller-bau-backups-p3m9td")}/${q.prefix || c.backupTarget.prefix}`;
      const where = `${q.endpoint.replace(/\/$/, "")}/${root}`;
      if (c.backupTarget.places?.some((p) => p.name === b)) throw new Refused(409, `There is already a place of this name | It is called "${b}". | Pick another name.`);
      const check = { state: "checking" as const, target: where, place: b!, at: now, by: me.username };
      c.backupTarget = { ...c.backupTarget, placeCheck: check };
      setTimeout(() => {
        const host = new URL(q.endpoint).hostname;
        const place: S["BackupPlace"] = { name: b!, title: q.title, where, endpoint: q.endpoint, region: q.region ?? "us-east-1", bucket: q.bucket, accessKey: q.accessKey, root, local: /^(10|192\.168|172\.(1[6-9]|2\d|3[01]))\./.test(host), added: now, by: me.username,
          copy: { state: "copying", started: new Date().toISOString(), current: false } };
        c.backupTarget = { ...c.backupTarget, places: [...(c.backupTarget.places ?? []), place], placeCheck: { ...check, state: "passed", at: new Date().toISOString() } };
        setTimeout(() => {
          const t = new Date().toISOString();
          place.copy = { ...place.copy!, state: "copied", ended: t, copied: t, holds: place.copy!.started, bytes: 41.2 * 2 ** 30, current: true };
        }, 8000);
      }, 4000);
      return c.backupTarget;
    }
    case "DELETE backup-places/:name": {
      if (role !== "admin") throw new Refused(403, "only admins remove a place for the backups");
      if (!c.backupTarget.places?.some((p) => p.name === b)) throw new Refused(404, `This place is not there any more | "${b}" was removed already. | Nothing to do here (getBackupTarget)`);
      c.backupTarget = { ...c.backupTarget, places: c.backupTarget.places.filter((p) => p.name !== b) };
      return c.backupTarget;
    }
    case "POST tasks/:name/proposal/approve":
    case "POST tasks/:name/reply": {
      // As the API: a reply, an approval's too, drops the proposal and sends the agent on.
      const task = find(c.tasks, b!, "task");
      const approved = path.endsWith("/approve");
      // As the API: a round's letter stays when somebody answers it, and says what they took up (E-1039).
      if (task.kind === "round") {
        if (task.answer) task.letter ??= { at: task.finishedAt!, answer: task.answer, taken: [] };
        const n = (task.letter?.answer.options ?? []).findIndex((o, i) => body.text === `Go with option ${i + 1}: ${o.title}`) + 1;
        if (n && !task.letter!.taken.includes(n)) task.letter!.taken.push(n);
      }
      // As the API: a message while the agent works waits for its next call (E-218).
      if (task.phase === "Pending" || task.phase === "Running") {
        if (approved || body.proposal !== undefined) throw new Refused(409, `task ${task.name} is ${task.phase}`);
        task.queued = [...(task.queued ?? []), { by: me.username, at: now, text: String(body.text ?? "") }];
        tell({ type: "MODIFIED", kind: "Task", name: task.name, phase: task.phase });
        // One that waits for the AI provider tries at once (E-1055).
        if (task.waits) (delete task.waits, play(task, c.items, tell, String(body.text ?? "")));
        return task;
      }
      const step = approved ? body.step : body.proposal;
      if (step !== undefined && task.proposal?.step !== step) throw new Refused(409, `the proposal of task ${task.name} changed: look at it again`);
      // The mock applies only a mail proposal; the others stay as they are.
      if (approved && task.proposal?.operation === "setMail") {
        const { host, port, username, from, tls } = task.proposal.values as S["Mail"];
        c.mail = { ...c.mail, configured: true, own: false, host, port, username, from, tls };
      }
      // As the API: calls like the steps an admin trusted run by themselves from now on (E-608).
      let learned = "";
      if (approved && task.proposal?.operation === "runPlan" && Array.isArray(body.trust) && body.trust.length) {
        if (role !== "admin") throw new Refused(403, "This needs an admin in person | It lets agents act in an app without asking. | Ask an admin.");
        const steps = (task.proposal.values as { steps: { call?: { app: string; method: string; path: string }; offer?: { openable?: string[]; never?: string; by?: number } }[] }).steps;
        for (const t of body.trust as { step: number; open?: string[] }[]) {
          const st = steps[t.step - 1];
          if (!st?.call || !st.offer || st.offer.never || st.offer.by)
            throw new Refused(400, `Step ${t.step} offers no such rule`, { code: "no-rule", detail: st?.offer?.never ? `Calls like it are never learned: ${st.offer.never}.` : st?.offer?.by ? `The rule step ${st.offer.by} offers covers it.` : "Only a step that calls an app offers a rule." });
          if ((t.open ?? []).some((o) => !(st.offer?.openable ?? []).includes(o))) throw new Refused(400, `Step ${t.step} offers no such rule`, { code: "no-rule", detail: `Only places of the step's offer (${st.offer.openable}) may take other values.` });
          const segs = st.call.path.replace(/^\//, "").split("/").map((seg, i) => ((t.open ?? []).includes(`path/${i}`) ? "<any>" : seg));
          const like = `${st.call.method} /${segs.join("/")}`;
          const app = find(c.apps, st.call.app, "app");
          if (!app.commandRules.some((r) => r.like === like)) app.commandRules.push({ like, effect: "change", call: true });
          learned += `\nFrom now on calls like \`${like}\` run by themselves in ${st.call.app}, each after a backup of the app`;
        }
      }
      const text = approved ? `Approved your proposal of step ${task.proposal?.step}.${learned}` : String(body.text ?? "");
      const attachments = sent(c, approved ? undefined : body.attachments, task.name);
      task.proposal = null;
      task.reply = { by: me.username, at: now, text, ...(attachments.length ? { attachments } : {}) };
      task.phase = "Pending";
      task.finishedAt = null;
      tell({ type: "MODIFIED", kind: "Task", name: task.name, phase: task.phase });
      // The agent goes on with what the person said; a stopped one too.
      task.stopped = null;
      if (task.kind === "ask" || task.kind === "round") begin(c, task, text);
      return task;
    }
    case "DELETE tasks/:name": {
      const task = find(c.tasks, b!, "task");
      const mine = task.requester.kind === "Human" && task.requester.name === me.username;
      if (role !== "admin" && !mine) throw new Refused(403, "This conversation is not yours | You see and answer your own.", { next: [{ text: "Start one of your own, and tell me what you need.", operation: "createTask" }] });
      const waits = c.changes.find((x) => x.phase === "WaitingForApproval" && (task.changes ?? []).includes(x.name));
      if (waits) throw new Refused(409, "Something in this conversation still waits for approval", { detail: `“${headline(waits, c.apps.find((x) => x.name === waits.app)?.title || waits.app)}” rests on what is said in it.`, next: [{ text: "Approve or decline it first, then delete the conversation.", operation: "rejectChange" }] });
      // As the API: what its agent asked other agents for goes along.
      const drop = (name: string) => {
        c.tasks.filter((x) => x.parent === name).forEach((x) => drop(x.name));
        c.tasks = c.tasks.filter((x) => x.name !== name);
        delete c.items[name];
        tell({ type: "DELETED", kind: "Task", name });
      };
      drop(task.name);
      return undefined;
    }
    case "GET todos":
      return c.tasks.flatMap((t) => t.todos.filter((d) => d.state === "open" || d.state === "done"));
    case "POST tasks/:name/stop": {
      const task = find(c.tasks, b!, "task");
      // As the API: the tasks it asked for stop with it, down to the last (E-170).
      const stop = (t: typeof task) => {
        if (t.phase === "Succeeded" || t.phase === "Failed") return;
        t.phase = "Failed";
        t.finishedAt = now;
        t.stopped = { by: me.username, at: now };
        tell({ type: "MODIFIED", kind: "Task", name: t.name, phase: t.phase });
        c.tasks.filter((x) => x.parent === t.name).forEach(stop);
      };
      stop(task);
      return task;
    }
  }
  if (method === "GET") throw new Refused(404, `The mock has no answer for GET ${path}. Add it in console/mock/server.ts.`);
  throw new Refused(501, `The mock cell plays no ${method} ${path}. Use a real cell (make cell-up) for this.`);
}

export async function json(req: IncomingMessage): Promise<Record<string, unknown>> {
  req.setEncoding("utf8"); // a character split across chunks stays whole
  let raw = "";
  for await (const chunk of req) raw += chunk;
  // As Go's decoder: null is an empty object; anything else not an object is refused.
  let v: unknown = null;
  try {
    v = raw ? JSON.parse(raw) : null;
  } catch (e) {
    throw new Refused(400, `The body is no JSON: ${e instanceof Error ? e.message : String(e)}`);
  }
  if (v !== null && (typeof v !== "object" || Array.isArray(v))) throw new Refused(400, "The body is no JSON object.");
  return (v ?? {}) as Record<string, unknown>;
}

// What each read took on the test cell in December 2026, the median in milliseconds.
const SLOW: Record<string, number> = {
  protection: 1935, boundary: 1044, inbox: 769, security: 592, "sign-ins": 587, users: 584, updates: 549, alerts: 534, learning: 469, capabilities: 452, changes: 436, context: 413, tasks: 222,
  assistants: 380, apps: 358, certificates: 336, nodes: 333, storage: 310, capacity: 309, malware: 303, "knowledge-search": 283, todos: 255, deploys: 178, databases: 166, mail: 150, dns: 134, backups: 120, health: 9, whoami: 3,
};
const slowness = (path: string) => SLOW[path.split("/")[2] ?? ""] ?? 40;

let contract = "";

// The path as sent: URL parsing would resolve %2e segments the API refuses.
export const rawPath = (url = "/") => url.split(/[?#]/)[0];

export function mock(): Plugin {
  return {
    name: "mock-cell",
    transformIndexHtml: () => [{ tag: "script", children: signedIn, injectTo: "head-prepend" }],
    configureServer(server) {
      server.middlewares.use(async (req, res, next) => {
        const url = new URL(req.url ?? "/", "http://mock");
        const path = rawPath(req.url);
        // What the command for the terminal reads (E-1890).
        if (path === "/openapi.json") {
          res.writeHead(200, { "Content-Type": "application/json", ETag: '"mock"' });
          return res.end((contract ||= JSON.stringify(createRequire(import.meta.url)("js-yaml").load(readFileSync(new URL("../../api/openapi.yaml", import.meta.url), "utf8")))));
        }
        if (!path.startsWith("/v0/")) return next();
        // The cell's domain is the one the console was opened on, as on a real cell.
        if (!state) {
          domain = (req.headers.host ?? "localhost").replace(/:\d+$/, "").replace(/^console\./, "");
          state = say(adapt(cell(Date.now(), domain), Date.now(), domain));
          // A host that has not let one of Meet's ports through yet (E-720).
          const late = process.env.MOCK_HOSTED && state.apps.find((a) => a.name === "meet")?.ports.find((p) => p.name === "rtc-tcp");
          if (late) Object.assign(late, { state: "Waiting", address: undefined, message: "Example Hosting opens it at its firewall, which takes a few minutes" });
          if (process.env.MOCK_SCANNER) scanner(state.quarantine.scanner, process.env.MOCK_SCANNER);
          if (process.env.MOCK_NEW) newCell(state, process.env.MOCK_NEW, me.username);
          withoutModel(state);
          if (process.env.MOCK_MODELS === "budget") brokeAI(state);
          else if (process.env.MOCK_MODELS) awayAI(state, process.env.MOCK_MODELS as Parameters<typeof awayAI>[1]);
          // The guide's sections, as the API writes them into the index at start.
          const at = new Date(Date.now() - 2 * 86_400_000).toISOString();
          const { sections } = guide(domain);
          const refs = (g: (typeof sections)[number]) => sections.filter((o) => o !== g && g.body.includes(`Guide: ${o.title}`)).map((o) => o.slug);
          if (process.env.MOCK_ENTRIES) state.context = [];
          // MOCK_FULL=1 shows a cell without memory to spare (E-483);
          // MOCK_FULL=alone one whose provider has nothing for the search.
          if (process.env.MOCK_FULL) {
            for (const m of state.machineRoom) m.requested = m.memory - 180 * 2 ** 20;
            state.knowledgeSearch = { by: "", with: "off", since: 0 };
            state.cellModels = state.cellModels.filter((m) => !m.search);
            if (process.env.MOCK_FULL === "alone") state.models.providers.length = 1;
          }
          // MOCK_KNOWLEDGE=away shows an app whose content stopped coming.
          Object.assign(state.apps.find((a) => a.name === "bookstack")?.knowledge ?? {}, knowledgeStates(Date.now())[process.env.MOCK_KNOWLEDGE ?? ""]);
          if (!process.env.MOCK_NEW) state.context.push(...knowledge(Date.now(), domain, 8, process.env.MOCK_ENTRIES ? Number(process.env.MOCK_ENTRIES) : undefined));
          if (process.env.MOCK_GUIDE !== "no") state.context.push(...sections.map((g): Known => ({ id: `guide-${g.slug}`, title: `Guide: ${g.title}`, owner: "platform", readers: ["*"], externalId: g.slug, kind: "guide", body: `${g.summary}\n\n${g.body}`, createdAt: at, updatedAt: at, refs: refs(g) })));
        }
        const send = (status: number, body: unknown) => {
          const text = typeof body === "string";
          if (status >= 400 && !text) body = { code: codes[status] ?? "unknown", ...(body as object) };
          res.writeHead(status, { "Content-Type": text ? "text/plain; charset=utf-8" : "application/json" });
          res.end(text ? body : JSON.stringify(german(body)));
        };
        const over = ENDS[process.env.MOCK_ENDED ?? ""];
        if (over && path !== "/v0/login" && Date.now() > (opened ||= Date.now()) + 15_000) {
          const { message, parts } = new Refused(401, over);
          return send(401, { error: message, code: process.env.MOCK_ENDED, ...parts });
        }
        // The cookie mock-signin=away: the sign-in restarts (E-1056), until the cookie is gone.
        if (/(?:^|; )mock-signin=away/.test(req.headers.cookie ?? "")) {
          res.setHeader("Retry-After", "2");
          return send(503, { error: "The sign-in does not answer right now", code: "sign-in-away", detail: "Mostly it restarts, which takes a minute or two. You stay signed in, and nothing is lost.", next: [{ text: "Try again in a minute." }] });
        }
        // The cookie mock-update=on: an update is at the cell's data (E-1580), until the cookie is gone.
        if (/(?:^|; )mock-update=on/.test(req.headers.cookie ?? "") && req.method !== "GET") {
          res.setHeader("Retry-After", "3");
          return send(503, { error: "The platform updates itself right now", code: "updating", detail: "For less than a minute nothing can be changed, so that nothing gets lost on the way. Your apps keep running.", next: [{ text: "Try again in a minute." }] });
        }
        // The cookie mock-who=old: they signed in a while ago, and what they change waits until they did it once more (E-1142).
        if (/(?:^|; )mock-who=old/.test(req.headers.cookie ?? "") && req.method !== "GET" && !path.startsWith("/v0/identity")) {
          res.setHeader("WWW-Authenticate", 'Bearer error="insufficient_user_authentication", max_age="3600"');
          return send(401, { error: "Please confirm that it is you", code: "sign-in-again", detail: "You signed in over an hour ago. This deletes for good, costs money or makes somebody an admin.", next: [{ text: "Sign in once more, then it goes on." }] });
        }
        if (path === "/v0/events") {
          res.writeHead(200, { "Content-Type": "text/event-stream", "Cache-Control": "no-cache" });
          res.write(": connected\n\n");
          streams.add(res);
          const beat = setInterval(() => res.write(": keepalive\n\n"), 15_000);
          req.on("close", () => (clearInterval(beat), streams.delete(res)));
          return;
        }
        // A running task's own stream (E-248): its model thinks, then
        // writes, a few words at a time; the turn ends and the next starts.
        const run = /^\/v0\/tasks\/([^/]+)\/stream$/.exec(path);
        if (run) {
          const name = decodeURIComponent(run[1]!);
          res.writeHead(200, { "Content-Type": "text/event-stream", "Cache-Control": "no-cache" });
          const say = (e: S["RunEvent"]) => res.write(`data: ${JSON.stringify(e)}\n\n`);
          say({ type: "RUN_STARTED", threadId: name, runId: `${name}-0` });
          const words = (s: string) => s.match(/(\S+\s*){1,3}/g) ?? [];
          const packs = name.startsWith("package-");
          const thinks = packs
            ? "LiveKit needs UDP 7882 open for calls; the cell's TURN server covers people behind strict firewalls. Stalwart keeps its mail in /opt/stalwart, so that folder needs storage."
            : "The disk of m3 fills by about 2 GB a day. The logs of nextcloud grow fastest; I check whether their rotation runs before I name a cause.";
          const writes = packs
            ? "Calls get UDP 7882 and TCP 7881 on the cell's address; mail gets 25, 587 and 993. Next I read the api's start to see what it needs from the mail server."
            : "The disk of m3 fills with the logs of nextcloud: their rotation stopped on Tuesday, so they grew to 41 GB.";
          const turn = (id: string): S["RunEvent"][] => [
            { type: "REASONING_MESSAGE_START", messageId: `${id}-reasoning`, role: "reasoning" },
            ...words(thinks).map(
              (delta) => ({ type: "REASONING_MESSAGE_CONTENT", messageId: `${id}-reasoning`, delta }) as const,
            ),
            { type: "TEXT_MESSAGE_START", messageId: id, role: "assistant" },
            ...words(writes).map(
              (delta) => ({ type: "TEXT_MESSAGE_CONTENT", messageId: id, delta }) as const,
            ),
            { type: "REASONING_MESSAGE_END", messageId: `${id}-reasoning` },
            { type: "TEXT_MESSAGE_END", messageId: id },
          ];
          let n = 0;
          let queue: S["RunEvent"][] = [];
          // A question asked here plays its own scene (talk.ts): its steps say enough.
          if (/^ask-mock-/.test(name)) {
            const alive = setInterval(() => res.write(": keepalive\n\n"), 15_000);
            return void req.on("close", () => clearInterval(alive));
          }
          const beat = setInterval(() => {
            if (!queue.length) queue = turn(`${name}-m${n++}`);
            say(queue.shift()!);
          }, 250);
          req.on("close", () => clearInterval(beat));
          return;
        }
        // A followed log: its end, then a new line every second or two. Like
        // the API (after 15 minutes), it ends after a while: here 90 seconds.
        const logs = /^\/v0\/apps\/([^/]+)\/logs$/.exec(path);
        if (logs && url.searchParams.get("follow") === "true") {
          const app = decodeURIComponent(logs[1]!);
          res.writeHead(200, { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-cache" });
          const n = Math.min(40, Number(url.searchParams.get("tail") ?? 40));
          let i = 0;
          for (; i < n; i++) res.write(logLine(app, Date.now() - (n - i) * 7000, i, false) + "\n");
          const next = () => (beat = setTimeout(() => (res.write(logLine(app, Date.now(), i++, false) + "\n"), next()), 700 + Math.random() * 1600));
          let beat = setTimeout(next, 0);
          const end = setTimeout(() => (clearTimeout(beat), res.end()), 90_000);
          req.on("close", () => (clearTimeout(beat), clearTimeout(end)));
          return;
        }
        // A recording: the mock has no speech model, so it hears as many
        // words of a set line as the recording (16 kHz WAV) is long, as one
        // sentence, after a CPU's moment.
        if (path === "/v0/transcriptions" && req.method === "POST") {
          if (role !== "admin") return send(403, { error: "Only an admin speaks to Ops." });
          let size = 0;
          for await (const chunk of req) size += (chunk as Uint8Array).length;
          if (!size) return send(400, { error: "the recording is empty" });
          const words = "Why did the notes app restart last night, and is the backup from this morning complete?".split(" ");
          const seconds = (size - 44) / 32_000;
          const text = words.slice(0, Math.max(1, Math.round(seconds * 2.2))).join(" ");
          return void setTimeout(() => send(200, { text, segments: [{ start: 0, end: seconds, text }] }), 400);
        }
        // An answer read aloud (E-210): a rising tone, a second per 15 words.
        if (path === "/v0/speech" && req.method === "POST") {
          if (role !== "admin") return send(403, { error: "Only an admin has answers read aloud." });
          let body = "";
          for await (const chunk of req) body += chunk;
          const text = String(JSON.parse(body || "{}").text ?? "").trim();
          if (!text) return send(400, { error: "the text is empty" });
          const rate = 16_000;
          const n = Math.round(rate * Math.min(10, Math.max(1, text.split(/\s+/).length / 15)));
          const wav = Buffer.alloc(44 + 2 * n);
          wav.write("RIFF", 0);
          wav.writeUInt32LE(36 + 2 * n, 4);
          wav.write("WAVEfmt ", 8);
          wav.writeUInt32LE(16, 16);
          wav.writeUInt16LE(1, 20);
          wav.writeUInt16LE(1, 22);
          wav.writeUInt32LE(rate, 24);
          wav.writeUInt32LE(2 * rate, 28);
          wav.writeUInt16LE(2, 32);
          wav.writeUInt16LE(16, 34);
          wav.write("data", 36);
          wav.writeUInt32LE(2 * n, 40);
          for (let i = 0; i < n; i++) wav.writeInt16LE(Math.round(3000 * Math.sin((2 * Math.PI * (220 + (220 * i) / n) * i) / rate)), 44 + 2 * i);
          res.writeHead(200, { "Content-Type": "audio/wav" });
          return void setTimeout(() => res.end(wav), 600);
        }
        // A file for the next message (E-209), typed by its content as the API does.
        if (path === "/v0/attachments" && req.method === "POST") {
          if (role !== "admin") return send(403, { error: "Only an admin sends files to Ops." });
          const chunks: Uint8Array[] = [];
          for await (const chunk of req) chunks.push(chunk as Uint8Array);
          const data = Buffer.concat(chunks);
          if (!data.length) return send(400, { error: "the file is empty" });
          const mediaType = fileType(data);
          if (data.length > (/zip$/.test(mediaType) ? 20 : 5) << 20) return send(413, { error: "a file has at most 5 MB, an archive 20 MB" });
          if (!mediaType) return send(415, { error: "I cannot read this kind of file", detail: "I read pictures (PNG, JPEG, GIF, WebP), PDFs and plain text, and I take an app as a .zip or .tar.gz.", next: [{ text: "Save it as one of these and send it again." }] });
          if (mediaType === "text/plain" && data.length > 32 << 10) return send(413, { error: "a text file has at most 32 KB: the model reads it whole" });
          const id = Math.random().toString(36).slice(2, 14);
          const name = (url.searchParams.get("name") ?? "").split(/[/\\]/).pop()!.trim() || "file";
          state.files[id] = { id, name, mediaType, size: data.length, data };
          return send(201, { id, name, mediaType, size: data.length });
        }
        if (/^\/v0\/media\/[^/]+\/file$/.test(path)) {
          res.setHeader("Content-Type", "image/svg+xml");
          return res.end(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 400"><rect width="400" height="400" fill="#dfe7ee"/><path d="M0 300h400v100H0z" fill="#b9c6d2"/><g fill="none" stroke="#1d2a35" stroke-width="7"><circle cx="125" cy="265" r="58"/><circle cx="285" cy="265" r="58"/></g><path d="M125 265l45-90h85l30 90M170 175l40 90h-85M210 265l45-90-8-26h28M155 160h32" fill="none" stroke="#d3322c" stroke-width="9" stroke-linecap="round" stroke-linejoin="round"/></svg>`);
        }
        const file = /^\/v0\/tasks\/([^/]+)\/attachments\/([^/]+)$/.exec(path);
        if (file && req.method === "GET") {
          if (role !== "admin") return send(403, { error: "Only an admin reads the files sent to Ops." });
          const [task, id] = [decodeURIComponent(file[1]!), decodeURIComponent(file[2]!)];
          const f = state.files[id];
          if (!state.tasks.some((t) => t.name === task) || !f || f.task !== task) return send(404, { error: `task ${task} has no file ${id} (any more)` });
          res.writeHead(200, { "Content-Type": f.mediaType === "text/plain" ? "text/plain; charset=utf-8" : f.mediaType });
          return void res.end(f.data);
        }
        // The link of a new cell (E-681): /welcome#<anything>, "over" for one that ended. There is no identity here, so its sign-in is the setup
        // itself, and a new password or phone (E-933) is there at once.
        // Somebody who signs in once more (E-1142) gets a page of it to press, in the small window.
        const asked = new URL(req.url!, "http://x").searchParams;
        if (path === "/v0/identity" && asked.has("max_age")) {
          if (!asked.has("yes")) return void res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" }).end(`<!doctype html><title>Sign in</title><body style="font:16px system-ui;padding:48px"><h1>Sign in</h1><p>The cell's sign-in asks for the password here.</p><a href="${req.url!.replace(/&/g, "&amp;")}&amp;yes=1">Sign in</a>`);
          return void res.writeHead(302, { "Set-Cookie": "mock-who=; Path=/; Max-Age=0", Location: `/?code=mock&state=${encodeURIComponent(asked.get("state") ?? "")}` }).end();
        }
        if (path === "/v0/identity") return void res.writeHead(302, { Location: identity(new URL(req.url!, "http://x").searchParams) }).end();
        if (path === "/v0/identity/token") return send(200, { access_token: "mock", id_token: "mock", expires_in: 1e9 });
        if (path === "/v0/login") return send(200, { issuer: "", authorizationEndpoint: `http://${req.headers.host}/v0/identity`, tokenEndpoint: "/v0/identity/token", endSessionEndpoint: "", clientId: "cell-console", redirectUri: "", scope: "openid" });
        // An invitation (E-1132): /invite#<anything>, "again" for a new password, "over" for one a newer took the place of.
        if (path === "/v0/invitation") {
          const shown = req.headers.authorization?.replace(/^Bearer ?/, "");
          if (!shown || shown === "over") return send(404, { error: "This link does not work any more", code: "link-over", detail: "A newer invitation took its place, or a part of the link is missing.", next: [{ text: "Open the link in the newest mail. If there is none, ask whoever invited you for a new one." }] });
          return send(req.method === "POST" ? 201 : 200, req.method === "POST" ? { username: "lea", password: "MOCK" } : { name: "Lea Hoffmann", username: "lea", by: "Anna Weber", company: "Mueller Bau", expires: new Date(Date.now() + 7 * 86_400_000).toISOString(), again: shown === "again" });
        }
        if (path === "/v0/first-account") {
          if (/^Bearer (over)?$/.test(req.headers.authorization ?? "Bearer ")) return send(404, { error: "This link does not work any more", code: "link-over", detail: "Someone made their account with it.", next: [] });
          return send(req.method === "POST" ? 201 : 200, req.method === "POST" ? { username: "anna", password: "MOCK" } : { ...(req.headers.authorization === "Bearer back" ? { name: "Anna Mueller", email: "anna@mueller-bau.de" } : {}), expires: new Date(Date.now() + 7 * 86_400_000).toISOString() });
        }
        // An export as the browser fetches it, a little at a time (E-850); it holds only a word.
        const taken = /^\/v0\/exports\/([^/]+)\/download$/.exec(path)?.[1];
        if (taken && req.method === "POST") res.setHeader("Set-Cookie", `cell-download=${taken}; Path=${path}; Max-Age=60; HttpOnly; Secure; SameSite=Strict`);
        if (taken && req.method === "GET") {
          if (!req.headers.cookie?.includes(`cell-download=${taken}`)) return send(401, { error: "You are not signed in", detail: "The cell does not know who asks.", next: [{ text: "Sign in." }] });
          res.writeHead(200, { "Content-Type": "application/zip", "Content-Disposition": `attachment; filename="${taken}.zip"` });
          res.flushHeaders();
          return void setTimeout(() => res.end(evidenceZip(taken, "The mock keeps no files: in a cell this is everything it holds.")), 3000);
        }
        // What only the person reads, as a file (E-710).
        if (req.method === "POST" && path === "/v0/me/handoffs/evidence") {
          handoff("POST", "evidence", {});
          res.writeHead(200, { "Content-Type": "application/zip", "Content-Disposition": 'attachment; filename="evidence-2026-q3.zip"' });
          return void setTimeout(() => res.end(evidenceZip("evidence-2026-q3", "The audit evidence of July to September.")), 900);
        }
        // The emergency sheet (E-905), as the API draws it (internal/api/papers/emergency.html).
        if (path === "/v0/emergency-sheet" && req.method === "POST") {
          if (role !== "admin") return send(403, { error: "Only admins take the emergency sheet" });
          state.backupTarget.sheet = { at: new Date().toISOString(), by: "anna", current: true };
          if (url.searchParams.get("for") === "move") savedPage(state);
          res.writeHead(200, { "Content-Type": "text/html; charset=utf-8", "Content-Disposition": 'attachment; filename="emergency-sheet-acme.example.html"' });
          return void setTimeout(() => res.end("<!doctype html><title>Emergency sheet</title><p>The mock keeps no keys: in a cell this page restores everything."), 600);
        }
        // The evidence package (E-607): a zip with the summary, and the fingerprint as the API sends it.
        if (path === "/v0/evidence" && req.method === "POST") {
          if (role !== "admin") return send(403, { error: "Only admins make the audit evidence." });
          const { since, until } = (await json(req)) as { since?: string; until?: string };
          if (!since || Number.isNaN(Date.parse(since))) return send(400, { error: "The period has no start", detail: "It is the first day the evidence is about." });
          const sum = evidence(state, since, until ?? null, pendingUpdates(state, false));
          const folder = `evidence-${sum.since.slice(0, 10)}-to-${sum.until.slice(0, 10)}`;
          const zip = evidenceZip(folder, sum.sections.map((x) => `${x.title}: ${x.says}`).join("\n"));
          res.writeHead(200, { "Content-Type": "application/zip", "Content-Disposition": `attachment; filename="${folder}.zip"`, "X-Evidence-Fingerprint": mockDigest(folder) });
          return void setTimeout(() => res.end(zip), 900);
        }
        if (/^\/v0\/breaches\/(register|[^/]+\/report)$/.test(path) && req.method === "POST") {
          res.writeHead(200, { "Content-Type": "text/html; charset=utf-8", "Content-Disposition": 'attachment; filename="data-breach-report.html"' });
          return void setTimeout(() => res.end("<!doctype html><title>Report</title><p>In a cell this page holds the whole report."), 600);
        }
        if (path === "/v0/processing" && req.method === "POST") {
          res.writeHead(200, { "Content-Type": "text/html; charset=utf-8", "Content-Disposition": `attachment; filename="record-of-processing-${new Date().toISOString().slice(0, 10)}.html"` });
          return void setTimeout(() => res.end("<!doctype html><title>Record of processing</title><p>In a cell this page holds the whole record."), 600);
        }
        // What is kept about someone (E-1261).
        if ((path === "/v0/me/data" || /^\/v0\/users\/[^/]+\/data$/.test(path)) && req.method === "POST") {
          const file = `data-${path === "/v0/me/data" ? "anna" : path.split("/")[3]}-${new Date().toISOString().slice(0, 10)}`;
          res.writeHead(200, { "Content-Type": "application/zip", "Content-Disposition": `attachment; filename="${file}.zip"` });
          return void setTimeout(() => res.end(evidenceZip(file, "The mock keeps nothing about anyone.")), 900);
        }
        try {
          const method = req.method ?? "GET";
          // An upload's body is an archive, not JSON: the mock drops it.
          const upload = path === "/v0/deploys/upload";
          if (upload) await new Promise((done) => req.on("end", done).resume());
          // The design's states (mock/state.ts) shape what is read.
          const look = method === "GET" ? mockState(req.headers.cookie) : undefined;
          // The cookie mock-slow=1 answers as slowly as the test cell does, 5 five times slower.
          const slow = Number(/(?:^|; )mock-slow=([\d.]+)/.exec(req.headers.cookie ?? "")?.[1] ?? 0);
          if (method === "GET" && slow) await new Promise((done) => setTimeout(done, slowness(path) * slow));
          // A company's move from Microsoft or Google (E-960): the cookie mock-move opens it at one place.
          const [part, step] = path.slice("/v0/".length).split("/");
          if (part === "switchover" && role === "admin") {
            const moved = switchover(state, method, step, method === "GET" ? {} : await json(req), me.username, req.headers.cookie);
            return moved ? send(200, moved) : void res.writeHead(204).end();
          }
          const read = answer(look ? shaped(state, look) : state, method, path, url.searchParams, method === "GET" || upload ? {} : await json(req));
          const out = look ? after(path, read) : read;
          if (out === undefined) {
            res.writeHead(204).end();
            return;
          }
          const created = method === "POST" && /^\/v0\/(tasks|context$|users\/[^/]+\/mailbox|deploys(\/upload|\/[^/]+\/again)?$|models\/keys$)/.test(path);
          send(created ? 201 : method === "POST" && path.startsWith("/v0/deploys/") ? 202 : 200, out);
        } catch (e) {
          if (!(e instanceof Refused)) server.config.logger.error(String(e));
          send(e instanceof Refused ? e.status : 500, { error: e instanceof Error ? e.message : String(e), ...(e instanceof Refused ? e.parts : {}) });
        }
      });
    },
  };
}

// held is the cell's health as the operator keeps it with planned work
// (E-421): a machine's own failures, and the cell's while it is away, wait
// for the work and never count.
function held(c: Cell): Cell["health"] {
  const work = new Set(c.nodes.filter((n) => n.planned).map((n) => n.name));
  const away = c.nodes.find((n) => n.planned && !n.ready)?.name;
  const findings = c.health.findings.map((f) => {
    const own = f.layer === "machine" && work.has(f.component) && f.severity === "fail";
    const by = own ? f.component : away && f.severity === "fail" && (f.layer === "platform" || f.layer === "kubernetes") ? away : undefined;
    return by ? { ...f, planned: by, confirmed: false } : f;
  });
  const state = findings.some((f) => f.confirmed) ? "degraded" : findings.some((f) => f.planned) ? "planned" : "ok";
  return { ...c.health, state, since: state === "degraded" ? c.health.since : undefined, findings };
}
