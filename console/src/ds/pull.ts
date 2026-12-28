// What came up from the bottom goes back down by a pull (E-1613), as in every
// app of a phone: at its head, or anywhere in it while it stands at its top.
import { phone } from "./phone.svelte";

/** On the head of a sheet: a pull down takes the sheet along, and lets it go past a third of a thumb's way. */
export function pull(sheet: () => HTMLElement | undefined, close: () => void) {
  return (head: HTMLElement) => {
    let from = 0, at = 0, since = 0, on = false;
    const box = () => sheet();
    const down = (e: PointerEvent) => {
      if (!phone.current || e.pointerType === "mouse" || (e.target as Element).closest("button, a, input, textarea")) return;
      ((on = true), (from = e.clientY), (at = 0), (since = e.timeStamp));
      head.setPointerCapture(e.pointerId);
    };
    const move = (e: PointerEvent) => {
      if (!on) return;
      at = Math.max(0, e.clientY - from);
      const el = box();
      if (el) ((el.style.transition = "none"), (el.style.transform = at ? `translateY(${at}px)` : ""));
    };
    const up = (e: PointerEvent) => {
      if (!on) return;
      on = false;
      if (at > 110 || (at > 24 && at / (e.timeStamp - since) > 0.6)) return close();
      const el = box();
      if (el) ((el.style.transition = "transform 0.25s var(--ease)"), (el.style.transform = ""));
    };
    head.addEventListener("pointerdown", down);
    head.addEventListener("pointermove", move);
    head.addEventListener("pointerup", up);
    head.addEventListener("pointercancel", up);
    return () => {
      head.removeEventListener("pointerdown", down);
      head.removeEventListener("pointermove", move);
      head.removeEventListener("pointerup", up);
      head.removeEventListener("pointercancel", up);
    };
  };
}
