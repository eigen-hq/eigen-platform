// From one tab to the next as Eigen Office does it: the last list goes out to one
// side and fades as the next one comes in from the other, by where the tabs stand,
// and the picked tab's line glides along. What goes is a picture of the list, a
// copy of its nodes. Until the next list is there, the last one stands.
import { motion } from "./look.svelte";
import { placeOf } from "./places";

export const EASE = "cubic-bezier(0.4, 0, 0.2, 1)";
/** How long a movement takes: none for who wants none. */
export const time = () => (matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : Number(motion.value));
/** How far to the side, in px. */
const WAY = 64;
/** So long at most the last list stands while the next one is fetched. */
const WAITS = 2000;

type Left = { path: string; list: HTMLElement; top: number; line?: { left: string; width: string }; scrolled: number; focused: boolean };
let left: Left | undefined;
/** What stands over the next list until that is there. */
let held: Left | undefined;

/** A picture of it, before it changes. */
export const copy = (e: HTMLElement) => {
  const c = e.cloneNode(true) as HTMLElement;
  c.inert = true;
  c.removeAttribute("data-list");
  // Else its radios would take the pick from those it is a picture of.
  for (const r of c.querySelectorAll("[name]")) r.removeAttribute("name");
  return c;
};

/** Lays the picture over what is there now, `top` px down. */
function hang(list: HTMLElement, picture: HTMLElement, top = 0) {
  Object.assign(picture.style, { position: "absolute", inset: "0", pointerEvents: "none", translate: `0 ${top}px` });
  list.after(picture);
}
/** The picture goes out to one side, what is there now comes in from the other (1: from the right). */
function play(list: HTMLElement, picture: HTMLElement, side: number) {
  const timing = { duration: time(), easing: EASE };
  const way = side * WAY;
  list.animate([{ transform: `translateX(${way}px)`, opacity: 0 }, { opacity: 0, offset: 0.2 }, { transform: "none", opacity: 1 }], timing);
  const gone = picture.animate([{ transform: "none", opacity: 1 }, { opacity: 0, offset: 0.6 }, { transform: `translateX(${-way}px)`, opacity: 0 }], { ...timing, fill: "forwards" });
  void gone.finished.then(() => picture.remove());
}
/** Both at once, for what is there without a wait. */
export function swap(list: HTMLElement, picture: HTMLElement, side: number, top = 0) {
  if (!time()) return;
  hang(list, picture, top);
  play(list, picture, side);
}

/** Before the page of a path goes. */
export function leave(path: string) {
  const list = document.querySelector<HTMLElement>("[data-list]");
  const panel = document.querySelector<HTMLElement>(".page > [data-panel]:not([inert])");
  const ms = time();
  if (panel && ms) {
    const going = copy(panel);
    document.body.append(going);
    void slideOut(going).finished.then(() => going.remove());
  }
  if (!list) return;
  const tabs = document.querySelector<HTMLElement>("[data-tabs]");
  const { left: at, width } = tabs ? getComputedStyle(tabs, "::after") : { left: "", width: "" };
  const now = { line: tabs ? { left: at, width } : undefined, scrolled: tabs?.scrollLeft ?? 0, focused: !!tabs?.contains(document.activeElement) };
  // On to a third one before the second was seen: the first still stands there, and goes.
  left = held ? { ...held, ...now } : { path, list: copy(list), top: list.scrollTop, ...now };
  held = undefined;
}

/** The tab one is on, where the row is too narrow for all of them. */
export function showPicked(tabs: HTMLElement | undefined) {
  tabs?.querySelector("[data-picked]")?.scrollIntoView({ block: "nearest", inline: "nearest", behavior: time() ? "smooth" : "instant" });
}

/** Once the next page is drawn; what it returns says that its list is there. */
export function arrive(path: string, list: HTMLElement, tabs: HTMLElement | undefined): () => void {
  const from = left;
  left = held = undefined;
  const all = placeOf(path)?.tabs?.map((t) => t.href) ?? [];
  if (!from || !all.includes(from.path) || from.path === path) return () => {};
  const ms = time();
  if (tabs) {
    const here = tabs.querySelector<HTMLElement>("[data-picked]");
    tabs.scrollLeft = from.scrolled;
    if (from.focused) here?.focus({ preventScroll: true });
    showPicked(tabs);
    if (from.line && ms) tabs.animate([from.line, {}], { pseudoElement: "::after", duration: 200, easing: "ease-out" });
  }
  if (!ms) return () => {};

  const picture = from.list;
  hang(list, picture);
  picture.scrollTop = from.top;
  list.style.opacity = "0";
  held = from;
  const start = () => {
    clearTimeout(late);
    if (held !== from) return;
    held = undefined;
    list.style.opacity = "";
    play(list, picture, Math.sign(all.indexOf(path) - all.indexOf(from.path)));
  };
  const late = setTimeout(start, WAITS);
  return start;
}

/** Out there: at the right edge, on a phone under the lower one. */
const out = () => (matchMedia("(width >= 48rem)").matches ? "100% 0" : "0 100%");
const slideOut = (e: HTMLElement) => e.animate([{ translate: "0 0" }, { translate: out() }], { duration: time(), easing: EASE, fill: "forwards" });

/** Those that move now: one that comes as another goes takes its place on the spot. */
let coming: { e: HTMLElement; way: Animation } | undefined, going: HTMLElement | undefined;
/** The way out of one that is wanted again before it was gone: else it holds it out there. */
const outs = new WeakMap<HTMLElement, Animation>();
function inPlace() {
  if (!coming || !going || coming.e === going) return;
  coming.way.finish();
  going.style.display = "none";
}
/** A side panel comes in from its edge, and goes back out there. Each hands Svelte a
 * function: what a transition returns is kept while it runs, so only that is asked
 * again when one opens, closes and opens quickly. */
export const panelIn = (e: HTMLElement) => () => {
  outs.get(e)?.cancel();
  e.style.display = "";
  const it = { e, way: e.animate([{ translate: out() }, { translate: "0 0" }], { duration: time(), easing: EASE }) };
  coming = it;
  inPlace();
  // Only what happens in the same moment belongs together.
  setTimeout(() => coming === it && (coming = undefined));
  return { duration: time() };
};
export const panelOut = (e: HTMLElement) => () => {
  outs.set(e, slideOut(e));
  going = e;
  inPlace();
  setTimeout(() => going === e && (going = undefined));
  return { duration: time() };
};
