// Back closes what lies over the page before it leaves the page: the browser's
// button, the swipe from the edge of a phone, the key. What opens without an
// address of its own puts one entry into the history under the page's address
// and takes it out again when it closes another way. What has an address
// (/team/anna) has its entry already.
import { route } from "../lib/route";

type Over = { id: number; close: () => void; /** It has an address: the way to it is in the history. */ named: boolean };
/** Pages whose items open over them, each at its own address. */
export const OVER = ["/malware", "/machines", "/databases", "/storage", "/backups", "/team", "/access"];

const open: Over[] = [];
let last = Date.now(); // ids of an earlier load are never met again
let own = 0; // steps back this file took
let moving = 0; // the way to another page has begun

const at = () => (history.state as { over?: number } | null)?.over;
const closed = (id?: number) => id !== undefined && !open.some((o) => o.id === id);
/** The entry of something that closed goes. */
function settle() {
  if (moving || own || !closed(at())) return;
  own++;
  history.back();
}

/** The one on top gets an entry of its own, unless it has one. A step back on its way comes first. */
function enter() {
  const me = open.at(-1);
  if (me && !me.named && !own && at() !== me.id) history[closed(at()) ? "replaceState" : "pushState"]({ over: me.id }, "");
}

/** For an effect of what lies over the page; gives what to do once it is gone. */
export function backCloses(close: () => void): () => void {
  const { section, rest } = route(location.pathname);
  const me: Over = { id: ++last, close, named: !open.length && !!rest && OVER.includes(section) };
  open.push(me);
  // The first over the page has its entry before anyone can press Back. One that takes the place
  // of another takes its entry too: that is known once both are done.
  if (open.length === 1 && !closed(at())) enter();
  else setTimeout(enter);
  return () => {
    open.splice(open.indexOf(me), 1);
    setTimeout(settle);
  };
}

/** A step in the history: true where it only closed something, and the page stays. */
export function stepped(path: string): boolean {
  if (own) return (own--, setTimeout(() => (settle(), enter())), true);
  const top = open.at(-1);
  if (top && top.id !== at() && location.pathname === path) return (top.close(), setTimeout(settle), true);
  if (closed(at())) return (settle(), true);
  return false;
}

/** Another page is on its way: its address takes the place of an entry of ours. */
export const leaves = () => void moving++;
export const arrived = () => void moving--;
/** Goes to an address; over names the page it opens over. */
export function went(to: string, over?: string) {
  history[at() === undefined ? "pushState" : "replaceState"](over ? { from: over } : null, "", to);
}
/** Closes what an address opened over its page: a step back where one came from there, so Back does not open it again. */
export function returned(to: string): boolean {
  if ((history.state as { from?: string } | null)?.from !== to) return false;
  own++;
  history.back();
  return true;
}
