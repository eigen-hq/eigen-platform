// What the agent does, step by step, in the words of someone who watches a
// colleague work (E-790): "Looking at the backups of Nextcloud", never the
// name of a tool. A read is named by what it looks at; what changes
// something says what it does and what it did (steps.ts, and told.ts for
// everything the platform can do). A tool neither knows reads from its own
// name, so a new one is never silent.
import { toDo } from "./deed.ts";
import { DOES, type Look, looks, READS, readsUp, SEES, THINKS } from "./steps.ts";
import { humanize, type Step } from "./thread.ts";
import { TOLD } from "./told.ts";

type Args = Record<string, unknown>;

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
  if (name === "openTopic") return readsUp(Array.isArray(v.topics) ? v.topics.filter((x): x is string => typeof x === "string") : []);
  const does = DOES[name]?.(a);
  if (does) return { now: does[0], did: does[1] };
  const known = SEES[name];
  const saw = typeof known === "function" ? known(a) : known;
  if (saw) return looks(saw);
  const rest = /^(?:get|list|read|search|check|find)([A-Z].*)$/.exec(name)?.[1];
  if (rest && !(name in TOLD)) return looks(humanize(rest).toLowerCase());
  const w = name in TOLD ? toDo(name, a() ? [`app/${a()}`] : [], (t) => t.slice(4)) : humanize(name);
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
  return { done, now: now || (calls.length ? THINKS : READS) };
}

/** What it looked at and did, for the line under an answer: "Your apps", "Prepared a restart of Wiki". */
export function looked(steps: Step[], title?: (app: string) => string): string[] {
  const all = steps.flatMap((s) => (s.kind === "call" && s.output !== null && !s.failed ? [look(s.name, s.args, title)] : []));
  return [...new Set(all.map((l) => upper(l.saw ?? l.did)))];
}
