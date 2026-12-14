// What both pages of the AI area share: numbers as words, who did the
// latest change here, an agent's name as people read it, and a sheet that
// keeps the Escape of a form inside it.
import type { components } from "../../lib/api/schema";
import { ago } from "../../lib/time";

type Action = components["schemas"]["Action"];

const WORDS = ["No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"];
/** A count as a word at the start of a sentence: "Three". */
export const Word = (n: number) => WORDS[n] ?? String(n);

/** An agent's name with a capital: ops is Ops. */
export const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** Who acted, as a person reads it. */
const actor = (a: Action) => {
  if (a.actorKind === "agent") return `The ${cap(/^cell-agent-([^.]+)/.exec(a.actor)?.[1] ?? a.actor)} agent`;
  return a.actorKind === "operator" ? "The platform" : a.actor;
};

/** The latest change of the given operations that went through, in words. */
export function lastLine(actions: Action[] | undefined, did: Record<string, string>): string | undefined {
  const a = actions?.find((x) => did[x.action] && (x.outcome === "succeeded" || x.outcome === "accepted"));
  return a && `${actor(a)} ${did[a.action]}, ${ago(a.startedAt)}`;
}

/**
 * Keeps an Escape meant for a form in a sheet from closing the sheet: one
 * in a drawer over it, or in a field with text in it.
 */
export function keepEscape(el: HTMLElement) {
  const stop = (e: KeyboardEvent) => {
    const t = e.target;
    const typed = (t instanceof HTMLInputElement || t instanceof HTMLTextAreaElement) && t.value !== "";
    if (e.key === "Escape" && t instanceof Element && (typed || t.closest("dialog"))) e.stopPropagation();
  };
  el.addEventListener("keydown", stop);
  return () => el.removeEventListener("keydown", stop);
}

const UPPER = new Set(["gpt", "ai", "llm", "tts"]);
/**
 * A model's name as people read it: claude-opus-5-5 is Claude Opus 5.5,
 * openai/gpt-6-sol is GPT 6 Sol, cell-qwen is Qwen. The provider's prefix
 * and a date at the end go; numbers in a row join with a point.
 */
export function pretty(model: string): string {
  const parts = model
    .slice(model.lastIndexOf("/") + 1)
    .replace(/^cell-/, "")
    .replace(/-(\d{8}|\d{4}-\d{2}-\d{2})$/, "")
    .split(/[-_\s]+/)
    .filter(Boolean);
  const out: string[] = [];
  for (const p of parts) {
    const prev = out.at(-1);
    if (/^\d+$/.test(p) && prev && /^\d+(\.\d+)*$/.test(prev)) out[out.length - 1] = `${prev}.${p}`;
    else out.push(UPPER.has(p.toLowerCase()) ? p.toUpperCase() : cap(p));
  }
  return out.join(" ") || model;
}
