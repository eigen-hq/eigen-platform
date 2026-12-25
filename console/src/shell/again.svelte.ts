// The question whether it is really them (E-1142): somebody stays signed in
// for weeks, and before what does lasting harm they sign in once more. One
// question for all that waits for it.
import type { Problem } from "../lib/api/client";

type Asked = { why: Problem; /** How old a sign-in may be, in seconds. */ within: number; answer: (yes: boolean) => void };
let asked = $state.raw<Asked | null>(null);
let waits: Promise<boolean> | null = null;

export const again = {
  get asked() {
    return asked;
  },
  /** Asks them; true once they signed in, false when they leave it. from is what they pressed. */
  ask(why: Problem, within: number, from: Element | null): Promise<boolean> {
    return (waits ??= new Promise<boolean>((answer) => (asked = { why, within, answer })).finally(() => ((asked = waits = null), giveBack(from))));
  },
};

/** The keyboard goes back to what they pressed. That is off while it waits for its answer, so the question alone does not find it. */
function giveBack(from: Element | null) {
  const till = Date.now() + 1000;
  const t = setInterval(() => {
    const at = document.activeElement;
    const moved = at !== from && at !== document.body && !/^H\d$/.test(at?.tagName ?? "");
    if (moved || !from?.isConnected || Date.now() > till) return clearInterval(t);
    if (from.matches(":disabled")) return;
    clearInterval(t);
    (from as HTMLElement).focus({ preventScroll: true });
  }, 50);
}
