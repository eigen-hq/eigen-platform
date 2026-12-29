// Cards side by side on a phone, one at a time (E-1613): the row is as tall as
// the one in front, so a short one has no hole in it and nothing under it.
import { phone } from "./phone.svelte";

export function abreast(row: HTMLElement) {
  if (!phone.current) return;
  const fit = () => {
    const at = row.getBoundingClientRect().left;
    const near = (e: Element) => Math.abs(e.getBoundingClientRect().left - at);
    const front = [...row.children].sort((a, b) => near(a) - near(b))[0];
    row.style.height = front ? `${(front as HTMLElement).offsetHeight}px` : "";
  };
  const sizes = new ResizeObserver(fit);
  const all = () => {
    sizes.disconnect();
    for (const c of row.children) sizes.observe(c);
  };
  const cards = new MutationObserver(all);
  cards.observe(row, { childList: true });
  all();
  fit(); // before it is seen: the observer comes a picture later
  row.addEventListener("scroll", fit, { passive: true });
  return () => (sizes.disconnect(), cards.disconnect(), row.removeEventListener("scroll", fit), (row.style.height = ""));
}
