// What opens over the page takes the keyboard, keeps it while it is open and
// gives it back to what opened it. The element needs tabindex="-1"; a field
// with data-first has the keyboard first. loose: the page behind stays in use.
const CAN = 'a[href], button:not([disabled]), input:not([disabled]), select, textarea, summary, [tabindex="0"]';

export function dialog(box: HTMLElement, loose = false) {
  const from = document.activeElement;
  (box.querySelector<HTMLElement>("[data-first]") ?? box).focus({ preventScroll: true });
  const tab = (e: KeyboardEvent) => {
    if (e.key !== "Tab") return;
    const all = [...box.querySelectorAll<HTMLElement>(CAN)].filter((x) => x.offsetParent !== null);
    const last = all.at(-1), at = document.activeElement;
    const to = e.shiftKey ? (at === all[0] || at === box ? last : undefined) : at === last ? all[0] : undefined;
    if (to) (e.preventDefault(), to.focus());
  };
  if (!loose) {
    box.setAttribute("aria-modal", "true");
    box.addEventListener("keydown", tab);
  }
  return {
    destroy() {
      // Someone who went on elsewhere meanwhile stays there.
      const at = document.activeElement;
      if ((!at || at === document.body || box.contains(at)) && from instanceof HTMLElement && from.isConnected) from.focus({ preventScroll: true });
    },
  };
}

/** What took the place of the button just pressed takes the keyboard too, so it is not thrown back to the top of the page. */
export function arrived(el: HTMLElement) {
  if (document.activeElement !== document.body) return;
  el.tabIndex = -1;
  el.focus({ preventScroll: true });
}
