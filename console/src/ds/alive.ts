// What makes every page feel alive (E-577), in one place so all pages move
// the same: a card rises and plays its pictures once it is in sight, light
// follows the pointer over it, one page gives way to the next, and an
// app's icon travels from its card to its page. The person's liveliness
// (theme.level) and the system's reduced motion turn it down to nothing.
import { tick } from "svelte";
import { theme } from "@cell/ui/theme";
import { placeOf } from "./where";

const still = matchMedia("(prefers-reduced-motion: reduce)");
/** Whether things may move: the person's look and the system both allow it. */
export const moves = () => theme.level > 0 && !still.matches;

// What moves slowly and without end needs no sixty frames a second, and none
// where nobody sees it (E-1126). In so many steps a second the eye sees the
// same glide, and the computer rests in between; all that starts together
// steps together, so the screen is drawn once for all of it. Rounds shorter
// than the second number are quick, and stay as they are.
const GLIDES: Record<string, [perSecond: number, shortest: number]> = { drift: [12, 6], spin: [20, 6], ang: [20, 6], shim: [30, 6], ping: [30, 1.5], pulse: [30, 1.5], breathe: [30, 1.5] };
const paced = new WeakSet<Animation>(), resting = new WeakSet<Animation>();
const inView = new IntersectionObserver((seen) => {
  const play: Animation[] = [], pause: Animation[] = [];
  for (const { target, isIntersecting } of seen)
    for (const a of target.getAnimations({ subtree: true }))
      if (isIntersecting) resting.has(a) && play.push(a);
      else if (a.effect?.getTiming().iterations === Infinity && a.playState === "running") pause.push(a);
  for (const a of play) resting.delete(a), a.play();
  for (const a of pause) resting.add(a), a.pause();
});
// A moment after they began and all at once, so a page that opens does not
// work out its styles anew for each of them.
let soon = 0;
document.addEventListener("animationstart", () => {
  soon ||= window.setTimeout(() => {
    soon = 0;
    const all = document.getAnimations().flatMap((a) => {
      if (!(a instanceof CSSAnimation) || paced.has(a)) return [];
      const { duration, iterations } = a.effect!.getTiming(), el = (a.effect as KeyframeEffect).target;
      return iterations === Infinity && el ? [{ a, el, name: a.animationName, long: Number(duration) / 1000 }] : [];
    });
    for (const { a, el, name, long } of all) {
      const [per, shortest] = GLIDES[name] ?? [60, Infinity];
      paced.add(a);
      if (long >= shortest) a.effect!.updateTiming({ easing: `steps(${Math.round(long * per)})` });
      inView.observe((el as SVGElement).ownerSVGElement ?? el);
    }
  }, 400);
});

const CARD = ".dsec, .play";

/** On the page's main element: cards wait until they are in sight, and light follows the pointer. */
export function alive(root: HTMLElement) {
  const sight = new IntersectionObserver((seen) => {
    for (const e of seen) {
      if (!e.isIntersecting) continue;
      (e.target as HTMLElement).dataset.seen = "";
      sight.unobserve(e.target);
    }
  });
  const find = (n: Element) => {
    if (n.matches(CARD)) sight.observe(n);
    for (const c of n.querySelectorAll(CARD)) sight.observe(c);
  };
  find(root);
  const grown = new MutationObserver((ms) => ms.forEach((m) => m.addedNodes.forEach((n) => n instanceof Element && find(n))));
  grown.observe(root, { childList: true, subtree: true });

  const light = (e: PointerEvent) => {
    if (e.pointerType === "touch" || theme.level === 0) return;
    const card = (e.target as Element).closest<HTMLElement>(".dsec");
    if (!card) return;
    const r = placeOf(card), g = placeOf(root);
    card.style.setProperty("--mx", `${Math.round(e.clientX - r.left)}px`);
    card.style.setProperty("--my", `${Math.round(e.clientY - r.top)}px`);
    card.style.setProperty("--gp", theme.cool((e.clientX - g.left) / (g.width || 1)).soft);
  };
  root.addEventListener("pointermove", light, { passive: true });
  return {
    destroy() {
      sight.disconnect();
      grown.disconnect();
      root.removeEventListener("pointermove", light);
    },
  };
}

// The place an app's icon lands on its page (data-hero there); it may need
// a moment, since the page reads the app first.
async function landing(): Promise<HTMLElement | null> {
  const until = performance.now() + 240;
  for (;;) {
    const el = document.querySelector<HTMLElement>("main [data-hero]");
    if (el || performance.now() > until) return el;
    await new Promise((r) => setTimeout(r, 16));
  }
}

// A page that knows itself from before is there in a moment: the old one
// stays until then, so nothing blinks in between.
async function there() {
  const until = performance.now() + 140;
  while (document.querySelector("main [data-waiting]") && performance.now() < until) await new Promise((r) => setTimeout(r, 8));
  await tick();
}

/** Shows another page: the old one gives way, and the icon of the app that was pressed travels along. */
export function turn(show: () => void, from?: Element | null) {
  const icon = from?.querySelector<HTMLElement>("[data-icon]") ?? null;
  if (!document.startViewTransition || !moves()) return show();
  const root = document.documentElement;
  root.classList.add("turning");
  if (icon) icon.style.viewTransitionName = "app";
  let hero: HTMLElement | null = null;
  const t = document.startViewTransition(async () => {
    if (icon) icon.style.viewTransitionName = "";
    show();
    await tick();
    await there();
    if (icon && (hero = await landing())) hero.style.viewTransitionName = "app";
  });
  const over = () => {
    root.classList.remove("turning");
    if (hero) hero.style.viewTransitionName = "";
  };
  // A turn the next one interrupts ends early; the page shows all the same.
  t.ready.catch(() => {});
  t.finished.then(over, over);
}
