// A moment the agent reacts to (E-577): something worked, something it was
// asked for is done, something went wrong. The face in the corner shows it
// for a few seconds and says it in a line; a tap opens what it is about.
import type { Mood } from "@cell/ui/mascot";

export type Moment = { mood: Mood; say: string; href?: string; /** The conversation it is about: a tap opens it right there. */ task?: string; n: number };
let now = $state<Moment | null>(null);
let n = 0;
let timer: ReturnType<typeof setTimeout> | undefined;

export const moment = {
  get now() {
    return now;
  },
  /** Shows it; a line with a way to follow stays a little longer. */
  show(mood: Mood, say = "", href?: string, task?: string) {
    clearTimeout(timer);
    now = { mood, say, href, task, n: ++n };
    timer = setTimeout(() => (now = null), href || task ? 8000 : say ? 4500 : 2200);
  },
  clear() {
    clearTimeout(timer);
    now = null;
  },
};
