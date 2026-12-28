// Everything stands on the lines of the side bar: rows of one height with a small
// gap. What is higher than its row, because its text runs on or it holds a field,
// takes whole rows; what comes after it is on a line again.
const GAP = 4;

/** How much is missing below something until the next thing is on a line. */
export function missing(high: number, row: number): number {
  const line = row + GAP;
  return (line - ((high + GAP) % line)) % line;
}

export function grid(list: HTMLElement) {
  const touch = matchMedia("(pointer: coarse)");
  const lay = () => {
    const row = touch.matches ? 36 : 32;
    for (const e of list.children) {
      if (!(e instanceof HTMLElement)) continue;
      e.style.marginBottom = "";
      const high = e.offsetHeight;
      if (!high) continue;
      const below = parseFloat(getComputedStyle(e).marginBottom) || 0;
      const short = missing(high + below, row);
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
