// A row of suggestions that never leaves one alone in a second line: what
// does not fit is left out from the end, and the last one always stays.
export function oneRow(node: HTMLElement, on = true) {
  const look = () => {
    const all = [...node.children] as HTMLElement[];
    for (const el of all) el.style.display = "";
    if (!on) return;
    const over = () => all.at(-1)!.offsetTop > all[0]!.offsetTop;
    for (let i = all.length - 2; i > 0 && over(); i--) all[i]!.style.display = "none";
  };
  const size = new ResizeObserver(look);
  size.observe(node);
  const inside = new MutationObserver(look);
  inside.observe(node, { childList: true, characterData: true, subtree: true });
  look();
  return {
    update: (now: boolean) => ((on = now), look()),
    destroy: () => (size.disconnect(), inside.disconnect()),
  };
}
