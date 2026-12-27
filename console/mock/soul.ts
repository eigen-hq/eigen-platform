// The agents' manner (E-554 to E-558), as the API answers it: the signed-in
// person's preferences, promises and the notes about them, what the agents
// learned, and a handover, all played in memory.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";
import { Refused } from "./server.ts";

type S = components["schemas"];
type Me = { username: string; role: string };
const MIN = 60_000;
const HOUR = 60 * MIN;
const iso = (t: number) => new Date(t).toISOString();

const prefs: S["Preferences"] = { length: "short", words: "plain", language: process.env.CELL_LANG === "de" ? "de" : "en", quietFrom: 18, quietUntil: 8, emergency: "mail", morning: "on" };
let promises: S["Promise"][] | undefined;
let offers: S["LearningOffer"][] | undefined;

// One open promise and one kept yesterday, made to whoever signs in.
function promisesOf(me: Me, now: number): S["Promise"][] {
  promises ??= [
    { id: "p-2", task: "diagnose-nextcloud-x4mq", agent: "ops", person: me.username, what: "Check whether Nextcloud runs calmly after today's restart", due: iso(now + 3 * HOUR), at: iso(now - 40 * MIN), state: "open" },
    { id: "p-1", task: "ask-wiki-edit-r2dn", agent: "ops", person: me.username, what: "Ask whether the on-call page reads right now", due: iso(now - 20 * HOUR), at: iso(now - 26 * HOUR), state: "kept", endedAt: iso(now - 20 * HOUR), endedBy: "cell-operator" },
  ];
  return promises;
}

function offersOf(c: Cell, now: number): S["LearningOffer"][] {
  const restarts = c.changes.filter((x) => x.action === "restart").map((x) => x.name);
  offers ??= [
    { agent: "backups", kind: "restart", offer: "alone", count: 5, changes: restarts, from: iso(now - 9 * 24 * HOUR), to: iso(now - 24 * HOUR), text: "backups asked 5 times whether to restart an app, and an admin approved it each time. It could do it alone where the platform can undo it." },
  ];
  return offers;
}

// The phones that sign the person in (E-933).
let phones: S["MySignIn"]["phones"] | undefined;
let passwordSet = Date.now() - 160 * 24 * HOUR;

/** What the identity does for a person who comes to change something, and where it sends them. */
export function identity(q: URLSearchParams): string {
  const does = q.get("kc_action");
  if (!does) return "/setup";
  if (does === "UPDATE_PASSWORD") passwordSet = Date.now();
  else (phones ??= first()).push({ id: `phone-${Date.now()}`, name: "New phone", added: iso(Date.now()) });
  return `/?code=mock&state=${encodeURIComponent(q.get("state") ?? "")}&kc_action_status=success`;
}
const first = () => [{ id: "phone-1", name: "iPhone", added: iso(Date.now() - 290 * 24 * HOUR) }];

const mine = (c: Cell, me: Me) => c.notes.filter((n) => n.scope.kind === "person" && n.scope.name === `id-${me.username}`);

// Where the person's mail goes (E-785). The code is always 123456.
let next: { address: string; code?: string; until: number } | undefined;
function mailAddress(c: Cell, me: Me, method: string, body: Record<string, unknown>, now: number, assistant: boolean): S["MyMailAddress"] {
  const u = c.users.find((x) => x.username === me.username);
  const mailbox = c.mailboxes.mailboxes.find((m) => m.name === me.username)?.address;
  if (next && next.until < now) next = undefined;
  if (method === "PUT" && u) {
    const to = String(body.address ?? "").trim();
    const set = (address?: string) => {
      next = u.email && u.email !== mailbox ? { address: u.email, until: now + HOUR } : undefined;
      u.email = address;
    };
    if (to === "" || to.toLowerCase() === mailbox) set(mailbox);
    else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(to)) throw new Refused(400, "That does not look like a mail address", { code: "no-mail-address", detail: "It needs a name, an @ and where the mail is, such as anna@example.com.", next: [{ text: "Check it for a typo and try again." }] });
    else if (to.endsWith(`@${c.mailboxes.domain}`)) throw new Refused(409, `${to} is not your mailbox`, { code: "not-your-mailbox", detail: "Mail to it would reach somebody else here, or nobody.", next: [{ text: mailbox ? `Take your own mailbox, ${mailbox}.` : "Take an address outside this cell." }] });
    else if (c.users.some((x) => x !== u && x.email === to)) throw new Refused(409, `${to} belongs to another account here`, { code: "address-in-use", detail: "Apps tell people apart by their address, so two accounts cannot share one.", next: [{ text: "Take another address." }] });
    else if (next?.address === to && !next.code) set(to);
    else if (body.code === undefined) next = { address: to, code: "123456", until: now + 30 * MIN };
    else if (next?.address === to && body.code === next.code) set(to);
    else throw new Refused(400, "That is not the code I sent", { code: "wrong-code", detail: `It has six digits and is in the newest mail to ${to}.`, next: [{ text: "Compare it with the mail and type it again." }] });
  }
  return { address: u?.email ?? "", mailbox, apps: u?.email || `${me.username}@${c.mailboxes.domain}`, ...(next?.code ? { waiting: { address: next.address, until: iso(next.until) } } : next ? { before: next.address } : {}), sendsMail: true, makesMailboxes: true, assistant: assistant || undefined };
}

/** The other companies they switch to (E-1420). */
let companies: S["MyCompany"][] | undefined;
const company = (name: string, domain: string): S["MyCompany"] => ({ name, domain, start: `https://start.${domain}/`, console: `https://console.${domain}/` });

/** Answers /v0/me/{preferences,mail-address,sign-in,promises,notes}, /v0/learning and a task's handover; undefined for any other path. */
export function soul(c: Cell, me: Me, hosted: boolean, method: string, a: string, b: string | undefined, d: string | undefined, e: string | undefined, body: Record<string, unknown>, assistant: boolean): { answer: unknown } | undefined {
  const now = Date.now();
  if (a === "me" && b === "preferences") {
    if (method === "PUT") {
      const p = body as S["Preferences"];
      const hour = (h: unknown) => Number.isInteger(h) && (h as number) >= 0 && (h as number) <= 23;
      if (!["short", "normal", "long"].includes(p.length) || !["plain", "technical"].includes(p.words) || !hour(p.quietFrom) || !hour(p.quietUntil) || !["mail", "channels"].includes(p.emergency)) throw new Refused(400, "length is short, normal or long; words plain or technical; quietFrom and quietUntil whole hours from 0 to 23");
      Object.assign(prefs, { length: p.length, words: p.words, language: p.language ?? prefs.language, quietFrom: p.quietFrom, quietUntil: p.quietUntil, emergency: p.emergency, morning: p.morning ?? prefs.morning });
    } else if (method !== "GET") throw new Refused(404, `No route ${method} /v0/me/preferences.`);
    const user = c.users.find((u) => u.username === me.username);
    return { answer: { ...prefs, morning: prefs.morning ?? "on", timeZone: "Europe/Berlin", warned: me.role === "admin", mail: me.role === "admin" ? (user?.email ?? "") : "" } };
  }
  if (a === "me" && b === "notices" && method === "GET" && !d) {
    let hour = 7;
    while (prefs.quietFrom < prefs.quietUntil ? hour >= prefs.quietFrom && hour < prefs.quietUntil : prefs.quietFrom !== prefs.quietUntil && (hour >= prefs.quietFrom || hour < prefs.quietUntil)) hour = (hour + 1) % 24;
    const email = c.users.find((u) => u.username === me.username)?.email;
    const v: S["MyNotices"] = { key: "mock", hour, morning: prefs.morning === "off" ? "off" : assistant ? "assistant" : email ? "mail" : "nothing", connectAt: "https://start.cell.example/phone", browsers: [] };
    return { answer: v };
  }
  if (a === "me" && b === "companies") {
    const list = (companies ??= [company("Kaffeerösterei Nord", "roesterei-nord.example")]);
    if (method === "POST") {
      const typed = String(body.address ?? "").trim().toLowerCase().replace(/^[a-z]+:\/\//, "").replace(/[/?#:].*$/, "").replace(/^.*@/, "");
      const at = typed.replace(/^(start|console|auth|api|mcp)\./, "");
      const check = [{ text: "Compare the address with the one in your invitation." }];
      if (!/^([a-z0-9-]+\.)+[a-z]{2,}$/.test(at)) throw new Refused(400, "That does not look like an address", { code: "no-company-address", detail: "It is what stands at the top of the browser when you work there, such as start.example.com.", next: [{ text: "Copy it from there and paste it here." }] });
      if (at === "cell.example") throw new Refused(409, "That is the company you are in", { code: "own-company", detail: "You are signed in here already.", next: [{ text: "Enter the address of the other one." }] });
      if (at.startsWith("shop")) throw new Refused(422, `There is no platform like this one at ${at}`, { code: "no-company-there", detail: "Something answers there, but it is no sign-in like the one here. Do not enter your password there.", next: check });
      if (at.startsWith("typo")) throw new Refused(422, `I do not reach ${at}`, { code: "company-away", detail: "Either there is a typo in it, or it is away right now, or it only opens inside that company's own network.", next: check });
      if (!list.some((x) => x.domain === at)) list.push(company(at.includes("backhaus") ? "Backhaus Krume" : at, at));
    } else if (method === "DELETE") companies = list.filter((x) => x.domain !== d);
    return { answer: { here: company(c.company.name || "cell.example", "cell.example"), items: companies } satisfies S["MyCompanies"] };
  }
  if (a === "me" && b === "mail-address") return { answer: mailAddress(c, me, method, body, now, assistant) };
  if (a === "me" && b === "sign-in") {
    phones ??= first();
    if (method === "DELETE") {
      if (phones.length === 1) throw new Refused(409, "This is your only phone", { code: "only-phone", detail: "Without it nobody would ask for a code when you sign in, or you could not get in at all.", next: [{ text: "Connect the new phone first, then take this one out", operation: "getMySignIn" }] });
      phones = phones.filter((p) => p.id !== e);
    }
    const u = c.users.find((x) => x.username === me.username);
    const v: S["MySignIn"] = { username: me.username, email: u?.email, passwordSet: iso(passwordSet), passwordLength: 12, phones, phoneRequired: true, changePassword: "/me?change=password", addPhone: "/me?change=phone", forgotten: u?.email && !u.email.endsWith(`@${c.mailboxes.domain}`) ? "mail" : "admin" };
    return { answer: v };
  }
  if (a === "me" && b === "promises") {
    const list = promisesOf(me, now);
    if (method === "GET" && !d) return { answer: list };
    const p = list.find((x) => x.id === d);
    if (method !== "POST" || !p || (e !== "release" && e !== "restore")) throw new Refused(404, `promise ${d ?? ""}: not found`);
    if (e === "release" ? p.state !== "open" : p.state !== "released") throw new Refused(409, `promise ${d} is ${p.state}`);
    Object.assign(p, e === "release" ? { state: "released", endedAt: iso(now), endedBy: me.username } : { state: "open", endedAt: undefined, endedBy: undefined });
    return { answer: p };
  }
  if (a === "me" && b === "notes") {
    if (method === "GET" && !d) return { answer: mine(c, me) };
    const n = mine(c, me).find((x) => x.id === d);
    if (!n) throw new Refused(404, `note ${d ?? ""}: not found`);
    if (method === "DELETE" && !e) {
      if (n.retiredAt) throw new Refused(409, `note ${d} is forgotten already`);
      return { answer: Object.assign(n, { retiredAt: iso(now), retiredBy: me.username }) };
    }
    if (method === "POST" && e === "restore") {
      if (!n.retiredAt) throw new Refused(409, `note ${d} is live`);
      return { answer: Object.assign(n, { retiredAt: undefined, retiredBy: undefined }) };
    }
    throw new Refused(404, `No route ${method} /v0/me/notes/${d}.`);
  }
  // The cell's notes for admins: another person's notes stay theirs (E-558).
  if (a === "notes") {
    if (me.role !== "admin") throw new Refused(403, "admins only");
    const seen = c.notes.filter((n) => n.scope.kind !== "person" || n.scope.name === `id-${me.username}`);
    if (method === "GET" && !b) return { answer: seen };
    if (method === "POST" && !b) {
      const r = body as S["NoteRequest"];
      const text = String(r.text ?? "").trim();
      if (!text || text.length > 500) throw new Refused(400, "text: one fact, 1 to 500 characters");
      if (r.person && r.app) throw new Refused(400, "a note is about a person or an app, not both");
      const n: S["Note"] = { id: `n-${c.notes.length + 1}`, scope: r.person ? { kind: "person", name: `id-${me.username}` } : r.app ? { kind: "app", name: r.app } : { kind: "cell", name: "" }, kind: r.kind ?? "fact", text, writerKind: "person", writer: me.username, createdAt: iso(now) };
      c.notes.push(n);
      return { answer: n };
    }
    const n = seen.find((x) => x.id === b);
    if (!n) throw new Refused(404, `note ${b}: not found`);
    if (method === "DELETE" && !d) {
      if (n.retiredAt) throw new Refused(409, `note ${b} is forgotten already`);
      Object.assign(n, { retiredAt: iso(now), retiredBy: me.username });
      return { answer: undefined }; // 204, as the API answers
    }
    if (method === "PUT" && !d) {
      if (n.retiredAt) throw new Refused(409, `note ${b} is forgotten`);
      Object.assign(n, { retiredAt: iso(now), retiredBy: me.username });
      const next: S["Note"] = { ...n, id: `n-${c.notes.length + 1}`, text: String((body as S["NoteText"]).text).trim(), writerKind: "person", writer: me.username, task: undefined, createdAt: iso(now), retiredAt: undefined, retiredBy: undefined, replaces: n.id };
      c.notes.push(next);
      return { answer: next };
    }
    if (method === "POST" && d === "restore") {
      if (!n.retiredAt) throw new Refused(409, `note ${b} is live`);
      return { answer: Object.assign(n, { retiredAt: undefined, retiredBy: undefined }) };
    }
    if (method === "POST" && d === "purge") {
      if (!n.retiredAt) throw new Refused(409, `note ${b} is live: forget it first`);
      c.notes.splice(c.notes.indexOf(n), 1);
      return { answer: undefined };
    }
    return undefined;
  }
  if (a === "learning") {
    if (me.role !== "admin") throw new Refused(403, "admins only");
    const list = offersOf(c, now);
    if (method === "GET") return { answer: list };
    const r = body as { agent: string; kind: string; askFirst: boolean };
    const agent = c.agents.find((x) => x.name === r.agent);
    if (!agent) throw new Refused(404, `agent ${r.agent}: not found`);
    agent.askFirst = r.askFirst ? [...new Set([...(agent.askFirst ?? []), r.kind as "restart"])] : (agent.askFirst ?? []).filter((k) => k !== r.kind);
    offers = list.filter((o) => o.agent !== r.agent || o.kind !== r.kind);
    return { answer: offers };
  }
  if (method === "POST" && a === "tasks" && d === "handover") {
    if (!c.tasks.some((t) => t.name === b)) throw new Refused(404, `task ${b}: not found`);
    const to = body.to;
    if (to === "support") {
      if (me.role !== "admin") throw new Refused(403, "Your own IT comes first | They know your company, and they bring in the support of the host where it takes that. | Pass it on to them.");
      if (!hosted)
        throw new Refused(409, "This cell has no support from a host", {
          code: "no-support",
          detail: "Nobody hosts this cell for you, so there is no support address to write to.",
          next: [{ text: "Let the person who supports you in for a while.", operation: "grantSupport" }, { text: "Hand it to another admin instead.", operation: "handOver" }],
        });
      return { answer: { to, names: ["Example Hosting support"], at: iso(now) } };
    }
    if (to !== "admins") throw new Refused(400, "to is admins or support");
    const names = c.users.filter((u) => u.active && u.email && !u.machine && u.groups.includes("cell-admins") && u.username !== me.username).map((u) => u.name || u.username);
    if (!names.length)
      throw new Refused(409, "No other admin can be reached by mail", {
        code: "no-admin",
        detail: "A handover goes to the cell's other admins, and none has a mail address.",
        next: [{ text: "Hand it to the support of your cell's host.", operation: "handOver" }, { text: "Give a second person admin rights under Team." }],
      });
    return { answer: { to, names, at: iso(now) } };
  }
  return undefined;
}
