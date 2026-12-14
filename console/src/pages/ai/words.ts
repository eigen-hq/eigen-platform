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
