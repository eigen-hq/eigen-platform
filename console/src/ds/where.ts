// Where something is on the screen. Asking the browser right after something
// changed makes it work out the whole page on the spot, and the pointer asks a
// hundred times a second (E-1910): so what was read once holds until somebody
// scrolls or the window changes, and at most for a moment.
const KEEPS = 250;
type Place = { left: number; top: number; width: number };
const known = new WeakMap<Element, { at: number; turn: number; is: Place }>();
let turn = 0;
for (const e of ["scroll", "resize"]) addEventListener(e, () => turn++, { passive: true, capture: true });

export function placeOf(el: Element): Place {
  const now = performance.now(), k = known.get(el);
  if (k && k.turn === turn && now - k.at < KEEPS) return k.is;
  const is = el.getBoundingClientRect();
  known.set(el, { at: now, turn, is });
  return is;
}
