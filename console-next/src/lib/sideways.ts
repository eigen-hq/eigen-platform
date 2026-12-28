// A row that is wider than its place goes sideways however one tries: a mouse's
// wheel, two fingers on a trackpad in whichever direction they began, or the row
// itself pulled along. A finger on glass does it without help.
const LINE = 16;
/** How far a press may stray and still be a click. */
const STRAY = 4;

/** How far a turn of the wheel goes along the row, whichever way it was turned. */
export function along(e: Pick<WheelEvent, "deltaX" | "deltaY" | "deltaMode">, wide: number): number {
  const far = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
  return far * (e.deltaMode === 1 ? LINE : e.deltaMode === 2 ? wide : 1);
}

export function sideways(row: HTMLElement) {
  let from: { x: number; left: number } | undefined, pulled = false;

  const turn = (e: WheelEvent) => {
    const room = row.scrollWidth - row.clientWidth;
    if (e.ctrlKey || room <= 0) return;
    // All of it is done here: a browser that saw the start of a gesture refused scrolls none of the rest.
    e.preventDefault();
    row.scrollLeft += along(e, row.clientWidth);
  };
  const press = (e: PointerEvent) => {
    pulled = false;
    if (e.pointerType === "mouse" && e.button === 0 && row.scrollWidth > row.clientWidth) from = { x: e.clientX, left: row.scrollLeft };
  };
  const pull = (e: PointerEvent) => {
    if (!from) return;
    const far = e.clientX - from.x;
    if (!pulled && Math.abs(far) <= STRAY) return;
    if (!pulled) row.setPointerCapture(e.pointerId);
    pulled = true;
    row.scrollLeft = from.left - far;
  };
  const letGo = () => (from = undefined);
  // What was pulled was not picked.
  const click = (e: MouseEvent) => {
    if (!pulled) return;
    pulled = false;
    e.preventDefault();
    e.stopPropagation();
  };
  // A link would be carried off itself.
  const carry = (e: Event) => e.preventDefault();

  row.addEventListener("wheel", turn, { passive: false });
  row.addEventListener("pointerdown", press);
  row.addEventListener("pointermove", pull);
  row.addEventListener("pointerup", letGo);
  row.addEventListener("pointercancel", letGo);
  row.addEventListener("pointerleave", letGo);
  row.addEventListener("click", click, true);
  row.addEventListener("dragstart", carry);
  return () => {
    row.removeEventListener("wheel", turn);
    row.removeEventListener("pointerdown", press);
    row.removeEventListener("pointermove", pull);
    row.removeEventListener("pointerup", letGo);
    row.removeEventListener("pointercancel", letGo);
    row.removeEventListener("pointerleave", letGo);
    row.removeEventListener("click", click, true);
    row.removeEventListener("dragstart", carry);
  };
}
