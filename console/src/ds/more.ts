// A strip or a box that scrolls shows that it goes on (E-592): the edge
// behind which something waits fades. The CSS is .more-x and .more-y in global.css.
export function more(node: HTMLElement, axis: "x" | "y" = "x") {
  node.classList.add(`more-${axis}`);
  const look = () => {
    const [at, room] = axis === "x" ? [node.scrollLeft, node.scrollWidth - node.clientWidth] : [node.scrollTop, node.scrollHeight - node.clientHeight];
    node.classList.toggle("before", at > 2);
    node.classList.toggle("after", room - at > 2);
  };
  const size = new ResizeObserver(look);
  size.observe(node);
  const inside = new MutationObserver(look);
  inside.observe(node, { childList: true, subtree: true, characterData: true });
  node.addEventListener("scroll", look, { passive: true });
  // What moves into its place may stand out below until it is there.
  node.addEventListener("animationend", look);
  look();
  return {
    destroy() {
      size.disconnect();
      inside.disconnect();
      node.removeEventListener("scroll", look);
      node.removeEventListener("animationend", look);
    },
  };
}

/** The same strip of tabs: the tab one is on comes into sight by itself. */
export function strip(node: HTMLElement, on: string) {
  const m = more(node, "x");
  const show = () =>
    requestAnimationFrame(() => {
      const a = node.querySelector<HTMLElement>('[aria-current="page"]');
      if (a) node.scrollLeft += a.getBoundingClientRect().left - node.getBoundingClientRect().left - (node.clientWidth - a.offsetWidth) / 2;
    });
  if (on) show();
  return { update: show, destroy: m.destroy };
}

/** The name before a row of tabs stands whole or not at all: "S…" names nothing, and the room it leaves goes to the tabs. */
export function whole(node: HTMLElement, on: string) {
  const name = node.querySelector("b");
  const look = () => {
    node.classList.remove("bare");
    node.classList.toggle("bare", !!name && name.scrollWidth > name.clientWidth);
  };
  const size = new ResizeObserver(look);
  for (const el of [node.parentElement, node.querySelector("nav")]) if (el) size.observe(el);
  look();
  void on;
  return { update: look, destroy: () => size.disconnect() };
}
