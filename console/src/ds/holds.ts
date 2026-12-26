// The place of what is still read (E-1360): a part keeps as much room as it
// took when this person last saw it, so what stands under it does not move
// when it comes. Where nobody was before, a guess stands in.
import type { Attachment } from "svelte/attachments";

type Seen = Record<string, [width: number, height: number]>;
const KEY = "cell.room";
/** The oldest go first: every app and task somebody opens has parts of its own. */
const MANY = 300;

let kept: Seen | undefined;
function seen(): Seen {
  if (kept) return kept;
  try {
    kept = JSON.parse(localStorage.getItem(KEY) ?? "{}") as Seen;
  } catch {
    kept = {}; // what is stored is no list: start a new one
  }
  return kept;
}
let soon: ReturnType<typeof setTimeout> | undefined;
/** Parts written again go to the end, so the first ones are those nobody opened for long. */
export function put(all: Seen, key: string, width: number, height: number, many = MANY) {
  delete all[key];
  all[key] = [width, height];
  for (const old of Object.keys(all).slice(0, -many)) delete all[old];
}
function note(key: string, width: number, height: number) {
  put(seen(), key, width, height);
  clearTimeout(soon);
  soon = setTimeout(write, 300);
}
function write() {
  clearTimeout(soon);
  soon = undefined;
  try {
    localStorage.setItem(KEY, JSON.stringify(kept));
  } catch {
    // The browser keeps nothing here: next time the guess stands in.
  }
}
// Who leaves right after a part came finds its place next time too.
if (typeof addEventListener === "function") addEventListener("pagehide", () => soon && write());

/** What a part took at about this width: in a wider or narrower window it lays itself out anew. */
export function tookAt(was: Seen[string] | undefined, width: number) {
  return was && Math.abs(was[0] - width) <= Math.max(24, was[0] * 0.04) ? was[1] : undefined;
}
/** How high a part was last time, on this screen. */
export const roomOf = (key: string, guess: number, width?: number) => tookAt(seen()[key], width ?? seen()[key]?.[0] ?? 0) ?? guess;

/** A part that turned out to have nothing to show takes no place next time. */
export function gives(key: string) {
  if (seen()[key]?.[1]) note(key, 0, 0);
}

/**
 * {@attach holds("apps/week", !!week)}: until ready the part is as high as
 * last time, else guess; then it is as high as it is, and that is noted.
 */
export function holds(key: string, ready: boolean, guess = 0): Attachment<HTMLElement> {
  return (node) => {
    const width = () => Math.round(node.getBoundingClientRect().width);
    if (!ready) {
      node.style.minHeight = `${roomOf(key, guess, width())}px`;
      return () => (node.style.minHeight = "");
    }
    const look = new ResizeObserver(() => {
      const w = width(), h = Math.round(node.getBoundingClientRect().height);
      if (w) note(key, w, h);
    });
    look.observe(node);
    return () => look.disconnect();
  };
}

/** The same for every part of a grid at once, each by its heading: for a page whose parts fill up together. */
export function holdsAll(key: string, ready: boolean): Attachment<HTMLElement> {
  return (grid) => {
    const n = new Map<string, number>();
    const off = [...grid.children].map((part) => {
      const name = part.querySelector("h2")?.textContent?.trim() || part.classList[0] || part.localName, i = n.get(name) ?? 0;
      n.set(name, i + 1);
      return holds(`${key}/${name}${i || ""}`, ready)(part as HTMLElement);
    });
    return () => off.forEach((end) => end?.());
  };
}
