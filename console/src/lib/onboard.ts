// The first hour with a cell (E-680), in words and rules: what a person said
// about their company read back to them, the people they paste, and which
// scene comes next. Pure, for the tests.
import type { components } from "./api/schema";
import { WORDS, type Step, type StepId } from "./setup.ts";
import { newPerson } from "./team.ts";

export type Plan = components["schemas"]["SetupPlan"];
export type PlanApp = Plan["apps"][number];
export type PlanService = Plan["services"][number];

export const SCENES = ["hello", "plan", "keys", "people", "ready"] as const;
export type Scene = (typeof SCENES)[number] | "move";
export const TITLES: Record<(typeof SCENES)[number], string> = { hello: "Your company", plan: "Your apps", keys: "Your logins", people: "Your people", ready: "Ready" };

/** What only the person can give the cell: a login somewhere else. Everything else it does or finds out by itself. */
export const KEYS = ["models", "backups", "mail"] as const satisfies StepId[];
export type Key = (typeof KEYS)[number];
export const isKey = (id: string): id is Key => (KEYS as readonly string[]).includes(id);
const is = (steps: Step[], id: StepId, state: Step["state"]) => steps.some((s) => s.id === id && s.state === state);

/** The logins that are still missing, in the order they are asked. */
export const missing = (steps: Step[]): Key[] => KEYS.filter((k) => is(steps, k, "open"));

/** Where someone goes on who comes back to a setup that began; named: people they typed are still without an invite. */
export function goesOn(steps: Step[], started: boolean, named = false): Scene {
  if (!started || is(steps, "apps", "open")) return "hello";
  if (missing(steps).length) return "keys";
  return named || is(steps, "people", "open") ? "people" : "ready";
}

/** The scene a link to one step opens (#backups). */
export function sceneOf(hash: string): Scene | undefined {
  if (hash === "company" || hash === "apps") return "hello";
  if (hash === "people" || hash === "move") return hash;
  return isKey(hash) ? "keys" : undefined;
}

/** A text in parts, those the cell understood marked: whole words only, as they stand there. */
export function understood(text: string, words: string[]): { text: string; hit: boolean }[] {
  const hit = new Uint8Array(text.length);
  const letter = (c: string | undefined) => !!c && /[\p{L}\p{Nd}]/u.test(c);
  for (const w of words)
    for (let i = w ? text.indexOf(w) : -1; i >= 0; i = text.indexOf(w, i + 1))
      if (!letter(text[i - 1]) && !letter(text[i + w.length])) hit.fill(1, i, i + w.length);
  const out: { text: string; hit: boolean }[] = [];
  for (let i = 0; i < text.length; i++) {
    const last = out.at(-1), h = !!hit[i];
    if (last?.hit === h) last.text += text[i];
    else out.push({ text: text[i]!, hit: h });
  }
  return out;
}

/** "Files, Tasks and Wiki". */
export const listed = (x: string[]) => (x.length < 2 ? (x[0] ?? "") : `${x.slice(0, -1).join(", ")} and ${x.at(-1)}`);

/** A company as people say it: "Mueller Bau GmbH & Co. KG" is Mueller Bau. */
export const spoken = (name: string) => name.trim().replace(/[\s,]+(gGmbH|GmbH|mbH|UG|AG|SE|KG|KGaA|OHG|GbR|PartG|e\.\s?K\.|e\.\s?V\.|eG|Ltd|Limited|LLC|LLP|PLC|Inc|Corp|S\.?A\.?S?|S\.?r\.?l|B\.?V|Oy|AB|ApS)\b.*$/i, "") || name.trim();

/** What an app is called here: what it is for, as people look for it. */
export const callOf = (a: { usedFor?: string; title: string; for?: { title: string }[] }) => a.usedFor || a.for?.[0]?.title || a.title;

/** Their own words, in quotes: three at most. */
export const quoted = (words: string[]) => listed([...new Set(words)].slice(0, 3).map((w) => `“${w}”`));

/** Why an app is in the plan, in their words where they have some. */
export function because(a: PlanApp): string {
  const said = quoted(a.for.filter((n) => n.because === "said").flatMap((n) => n.words));
  if (said) return `You said ${said}.`;
  if (a.for.some((n) => n.because === "picked")) return "You picked it.";
  const trade = a.for.find((n) => n.because === "trade");
  if (trade) return trade.words[0] ? `Because of “${trade.words[0]}”: most who do that need it.` : "It follows from what you do.";
  return "Nearly every company needs it.";
}

export type Guest = { name: string; email: string; username: string; /** The cell has them already. */ here: boolean };
/**
 * The people in a text: one per line, or with commas between them, names,
 * mail addresses or both, as they come out of a mail program or a list.
 * Each gets a sign-in name of their own.
 */
export function guests(text: string, users: { username: string; email?: string; name?: string }[]): Guest[] {
  const taken = new Set(users.map((u) => u.username));
  const out: Guest[] = [];
  const lines = text.split(/[\n;,\t]+/).flatMap((l) => (l.match(/@/g)?.length ?? 0) > 1 ? l.split(/\s+/) : [l]);
  for (const line of lines) {
    const p = newPerson(line.replace(/["']/g, ""));
    if (!p.name || !p.username) continue;
    const same = (u: { email?: string; name?: string }) => (p.email ? u.email?.toLowerCase() === p.email.toLowerCase() : !u.email && u.name?.toLowerCase() === p.name.toLowerCase());
    if (out.some(same)) continue;
    const known = users.find((u) => (p.email ? same(u) : u.name?.toLowerCase() === p.name.toLowerCase()));
    if (known) {
      // Named with their address and once more without it.
      if (!out.some((g) => g.username === known.username)) out.push({ ...p, name: known.name || p.name, username: known.username, here: true });
      continue;
    }
    const last = p.name.split(/\s+/).slice(1).at(-1)?.toLowerCase().normalize("NFKD").replace(/[^a-z0-9]/g, "");
    const names = [p.username.length > 2 ? p.username : `${p.username}${last ?? ""}`, ...(last ? [`${p.username}.${last}`] : []), ...Array.from({ length: 50 }, (_, i) => `${p.username}${i + 2}`)];
    const username = names.find((n) => n.length > 2 && !taken.has(n)) ?? p.username;
    taken.add(username);
    out.push({ ...p, username, here: false });
  }
  return out;
}

/** The text without those just asked in: who else was named in it stays, one per line. */
export const unasked = (text: string, users: Parameters<typeof guests>[1], asked: Guest[]) =>
  guests(text, users).filter((g) => !asked.some((a) => a.username === g.username)).map((g) => (g.email ? `${g.name} <${g.email}>` : g.name)).join("\n");

/** Who stands at the door: those asked in, then whom the text still names. Someone whose invite failed is both, and stands there once. */
export const atDoor = (asked: Guest[], coming: Guest[]) => [...asked, ...coming.filter((g) => !asked.some((a) => a.username === g.username))];

/** What someone writes to a colleague whose access no mail brings. */
export const note = (g: { name: string; username: string }, company: string, link: string, password: string) =>
  `Hello ${g.name.split(/\s+/)[0]},\n\nhere is your access to ${company ? `the apps of ${company}` : "our apps"}:\n\n${link}\nName: ${g.username}\nPassword for the first time: ${password}\n\nYou choose your own password when you sign in.`;

/** What is still open at the end, with what happens until then. */
export const open = (steps: Step[]) => steps.filter((s) => s.state !== "done" && s.id !== "company" && !(s.state === "skipped")).map((s) => ({ ...s, words: WORDS[s.id] }));
