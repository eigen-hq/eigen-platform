// The code of each page, loaded when it is needed (E-593): the console opens
// with its frame and the one page a person is on. The others follow while
// nothing else happens, so a click finds them here.
import type { Component } from "svelte";

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- pages differ in what they take
type Any = Component<any>;

export class Code<C = Any> {
  /** The page, once it is here. */
  page = $state.raw<C>();
  /** Why it did not load, "" while it may still. */
  why = $state("");
  #load: () => Promise<{ default: C }>;
  #going?: Promise<void>;

  constructor(load: () => Promise<{ default: C }>) {
    this.#load = load;
  }

  /** Loads the code once; a failure is in why and the next call tries again. */
  bring(): Promise<void> {
    // What failed ahead of time says nothing about the try that starts now.
    if (!this.#going) this.why = "";
    return (this.#going ??= this.#load().then(
      (m) => {
        this.page = m.default;
        this.why = "";
      },
      (e: unknown) => {
        this.why = e instanceof Error ? e.message : String(e);
        this.#going = undefined;
      },
    ));
  }
}

/**
 * Brings what a page opens one click deeper, once the page itself stands:
 * the page does not wait for it, and a click finds it here (E-1460).
 */
export function soon(stands: () => unknown, ...parts: { bring(): Promise<void> }[]): void {
  $effect(() => {
    if (!stands()) return;
    const t = setTimeout(() => parts.forEach((p) => void p.bring()), 300);
    return () => clearTimeout(t);
  });
}

const RENEWED = "cell.renewed";
/**
 * Opens the console anew where the person is. A release replaces the files,
 * so a tab from before it finds no code for a page it never opened. Once a
 * minute at most, and only when the cell answers; false leaves it to them.
 */
export async function renew(): Promise<boolean> {
  if (Date.now() - Number(sessionStorage.getItem(RENEWED)) < 60_000) return false;
  if (!(await fetch("/", { cache: "no-store" }).catch(() => null))?.ok) return false;
  sessionStorage.setItem(RENEWED, String(Date.now()));
  location.reload();
  return true;
}

/** What draws a conversation, beside every box to ask in. */
export const TALK = new Code(() => import("../ds/talk/drawn"));

/** The form that connects the cell's first AI, wherever one is needed (E-1870). */
export const CONNECT = new Code(() => import("../pages/ai/Connect.svelte"));
