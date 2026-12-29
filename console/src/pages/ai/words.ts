// What both pages of the AI area share: numbers as words, who did the
// latest change here, an agent's name as people read it, and a sheet that
// keeps the Escape of a form inside it.
import { Whom } from "../../lib/who";
import type { components } from "../../lib/api/schema";
import { ago } from "../../lib/time";

type Action = components["schemas"]["Action"];

export { Word } from "../../lib/soul";

/** An agent's name with a capital: ops is Ops. */
export const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** Who acted, as a person reads it. */
const actor = (a: Action) => Whom(a.actor, a.actorKind);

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
/** The cell's own model for dictation or for reading aloud (E-1732). */
export const ofCell = (model: string) => model === "speech-to-text" || model === "text-to-speech";

/**
 * A model's name as people read it: claude-opus-5-5 is Claude Opus 5.5,
 * openai/gpt-6-sol is GPT 6 Sol, cell-qwen is Qwen,
 * gemma-4-26b-a4b is Gemma 4 26B A4B. The provider's prefix
 * and a date at the end go; numbers in a row join with a point.
 */
export function pretty(model: string): string {
  if (ofCell(model)) return "Your own cell";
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
    else out.push(UPPER.has(p.toLowerCase()) || /^[ae]?\d+b$/i.test(p) ? p.toUpperCase() : cap(p));
  }
  return out.join(" ") || model;
}
