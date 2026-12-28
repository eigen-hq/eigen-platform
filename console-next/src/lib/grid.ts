// Everything stands on the lines of the side bar: rows of one height with a small
// gap. What is higher than its row, because its text runs on or it holds a field,
// takes whole rows; what comes after it is on a line again.
const GAP = 4;

export function grid(list: HTMLElement) {
  const touch = matchMedia("(pointer: coarse)");
  const lay = () => {
    const line = (touch.matches ? 36 : 32) + GAP;
    for (const e of list.children) {
      if (!(e instanceof HTMLElement)) continue;
      e.style.marginBottom = "";
      const high = e.offsetHeight;
      if (!high) continue;
      const below = parseFloat(getComputedStyle(e).marginBottom) || 0;
      const short = (line - ((high + below + GAP) % line)) % line;
      if (short) e.style.marginBottom = `${below + short}px`;
    }
  };
  // Before it is painted, so nothing is seen to move.
  const sizes = new ResizeObserver(lay);
  const watch = () => {
    sizes.disconnect();
    for (const e of list.children) sizes.observe(e);
  };
  const come = new MutationObserver(watch);
  watch();
  come.observe(list, { childList: true });
  touch.addEventListener("change", lay);
  return () => {
    sizes.disconnect();
    come.disconnect();
    touch.removeEventListener("change", lay);
  };
}
