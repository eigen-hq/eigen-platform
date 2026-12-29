// What an action was, as a person would tell it: "restarted Nextcloud",
// "gave Jonas Keller admin rights". The record keeps the operation's name;
// this is only how it is read. The words are in told.ts; an operation nobody
// wrote words for is told from its name, so a new one reads right from its
// first day.
import type { components } from "./api/schema";
import { list } from "./text.ts";
import { bent, called, done, doneAlone, fromName, more, times, TOLD, TOOK_BACK, tried, whole } from "./told.ts";

type Action = components["schemas"]["Action"];
type Part = components["schemas"]["ActionPart"];
type Deed = Pick<Action, "action" | "targets" | "outcome" | "parts">;

// A path calls some things otherwise than people do.
const KIND: Record<string, string> = { "app-key": "app", cell: "model", leftover: "app", people: "user", "shared-mailboxe": "mailbox", update: "app" };
// What only has a number, or a name nobody knows: the words say what it is.
const NAMELESS = new Set("action alert assistant attachment backup change client command-rule context database-client device device-app export extra git handoff key link model-key name note operation part password phone promise quarantine rating request right session task todo tool".split(" "));
// What the pages know a name for; everything else is called by its own.
const KNOWN = new Set(["agent", "app", "deploy", "group", "node", "user"]);
// What a target's own name already says: "restarted Nextcloud", not "restarted the app of Nextcloud".
const SELF: Record<string, string[]> = { app: ["app"], user: ["user"], group: ["group"], agent: ["agent"], node: ["machine"], deploy: ["deploy"] };

const kindOf = (t: string) => t.slice(0, t.indexOf("/"));
/** A target as deed() reads it, "" for one without a name. */
function target(t: string): string {
  const kind = kindOf(t);
  if (!kind || NAMELESS.has(kind)) return "";
  return `${KIND[kind] ?? kind}/${t.slice(kind.length + 1)}`;
}

/** An operation's phrase with its names in it: "restart Nextcloud". */
export function phrase(action: string, on: string[], word: (target: string) => string): string {
  const targets = [...new Set(on.map(target).filter(Boolean))];
  const names = (keep: (kind: string) => boolean) => list(targets.filter((t) => keep(kindOf(t))).map((t) => (KNOWN.has(kindOf(t)) ? word(t) : t.slice(t.indexOf("/") + 1))));
  const of = (what: string) => names((k) => what === "on" || (what === "others" ? k !== "group" : k === what));
  const said = TOLD[action] ?? fromName(action, (noun) => targets.some((t) => SELF[kindOf(t)]?.includes(noun)));
  let out = "";
  for (const piece of said.split(/(\[[^\]]*\]|\{[^}]*\})/)) {
    const m = /\{(\w+)(?:\|([^}]*))?\}/.exec(piece);
    if (!m) {
      out += piece;
      continue;
    }
    const name = of(m[1]!);
    const lead = piece.slice(1, m.index), tail = piece.slice(m.index + m[0].length, -1);
    if (piece[0] === "[") out += name && `${lead}${bent(name, out + lead)}${tail}`;
    else out += name ? bent(name, out) : (m[2] ?? whole(out));
  }
  return out;
}

// What an agent did for one answer is one go, however many calls it took (E-1040). What is taken back already is apart from what is not.
const goOf = (a: Action) => (a.run ? `${a.task} ${a.run} ${a.undoneBy ?? ""}` : a.id);

/** Actions as what was done in one go each. */
export function goes(actions: readonly Action[]): Action[][] {
  const by = new Map<string, Action[]>();
  for (const a of actions) by.set(goOf(a), [...(by.get(goOf(a)) ?? []), a]);
  return [...by.values()];
}

/** Whether an action is told by the things it did. */
export const byParts = (a: Deed) => !!a.parts?.length && a.outcome !== "failed";
/** What a day tells in one breath: all of one go, or the same thing done several times. */
export const breath = (a: Action) => (byParts(a) ? goOf(a) : `${meant(a).action}|${a.outcome}|${!!a.security}`);

/** A call of any operation is what that operation does. */
function meant<T extends Deed>(a: T): T {
  const of = a.action === "callOperation" ? a.targets.find((t) => t.startsWith("operation/")) : undefined;
  return of ? { ...a, action: of.slice("operation/".length), targets: a.targets.filter((t) => t !== of) } : a;
}

/** What was done in one go (E-1033), each thing once: people added one by one are one, on all of them. */
export function things(parts: readonly Part[]): Deed[][] {
  const by = new Map<string, Deed[]>();
  for (const p of parts) {
    // Who came into which group and who left it is told group by group.
    const key = p.action === "joinGroup" || p.action === "leaveGroup" ? `${p.action} ${p.targets[0]}` : p.action;
    by.set(key, [...(by.get(key) ?? []), { action: p.action, targets: p.targets }]);
  }
  return [...by.values()];
}

/**
 * What someone did, small at its start and without who: "restarted Nextcloud".
 * The same thing done several times is one, on all it was on. word names a
 * target; alone leaves out what only stands after a name, for a line of its
 * own or for the next thing in a row.
 */
export function deed(a: Deed | Deed[], word: (target: string) => string, alone = false): string {
  const same = (Array.isArray(a) ? a : [a]).map(meant), { action, outcome } = same[0]!;
  // A plan is told by what it did: the new colleague first, then how much more.
  if (same.every(byParts)) {
    const all = things(same.flatMap((x) => x.parts!)), first = all.find(([x]) => x!.action === "createUser") ?? all[0]!;
    return deed(first, word, alone) + (all.length > 1 ? more(all.length - 1) : "");
  }
  if (!/^[a-z][A-Za-z]*$/.test(action)) return called(action, outcome === "failed");
  const targets = same.flatMap((x) => x.targets);
  const said = phrase(action, targets, word);
  const often = same.length > 1 && new Set(targets.map(target).filter(Boolean)).size < 2 ? times(same.length) : "";
  if (outcome === "failed") return `${tried(said)}${often}`;
  return `${(alone ? doneAlone : done)(said)}${often}${outcome === "rolledBack" ? TOOK_BACK : ""}`;
}

const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
/** The same as a line of its own: "Restarted Nextcloud". */
export const deedLine = (a: Deed | Deed[], word: (target: string) => string) => upper(deed(a, word, true));
/** What is to be done, as a line: "Restart Nextcloud". */
export const toDo = (action: string, targets: string[], word: (target: string) => string) => upper(phrase(action, targets, word));
