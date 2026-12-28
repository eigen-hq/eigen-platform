// How the console looks for the person at this device, as they set it under
// Settings, Appearance. Kept in the browser: the platform has no place for it yet.
class Choice<T extends string> {
  #now = $state.raw() as T;
  constructor(
    readonly key: string,
    readonly all: readonly T[],
    /** As it comes. */
    readonly standard: T,
    private apply: (v: T) => void = () => {},
  ) {
    const kept = localStorage.getItem(key) as T | null;
    this.#now = kept && all.includes(kept) ? kept : standard;
    apply(this.#now);
    // Set in another tab of the browser.
    addEventListener("storage", (e) => {
      if (e.key !== key) return;
      this.#now = all.includes(e.newValue as T) ? (e.newValue as T) : standard;
      apply(this.#now);
    });
  }
  get value() {
    return this.#now;
  }
  set value(v: T) {
    this.#now = v;
    if (v === this.standard) localStorage.removeItem(this.key);
    else localStorage.setItem(this.key, v);
    this.apply(v);
  }
  reset() {
    this.value = this.standard;
  }
}

const root = document.documentElement;
const TIMES = ["150", "300", "500", "750", "1000"] as const;

/** Light or dark is painted by theme.js, which runs before the first paint. */
export const theme = new Choice("theme", ["light", "system", "dark"] as const, "system", () => dispatchEvent(new Event("theme")));
/** One's own: around one's initials, the caret, what one marks. */
export const color = new Choice("color", ["green", "blue", "yellow", "red", "violet"] as const, "blue", (v) => (root.dataset.color = v));
/** How long movements take, in ms. The side bar folds one step faster. */
export const motion = new Choice("motion-ms", TIMES, "300", (v) => {
  root.style.setProperty("--motion-ms", `${v}ms`);
  root.style.setProperty("--fold-ms", `${TIMES[Math.max(0, TIMES.indexOf(v) - 1)]}ms`);
});
export const tiles = new Choice("tile-size", ["small", "normal", "large"] as const, "normal", (v) => (root.dataset.tiles = v));
/** How a page that has both opens: as one had it last, or always the same. */
export const lists = new Choice("open-lists-as", ["last", "tiles", "rows"] as const, "last");

export type View = "tiles" | "rows";
/** Tiles or rows on a page: picked there, it stays so until one leaves it. */
export function view() {
  let now = $derived<View>(lists.value === "last" ? (localStorage.getItem("apps-view") === "rows" ? "rows" : "tiles") : lists.value);
  return {
    get as() {
      return now;
    },
    set as(v: View) {
      now = v;
      localStorage.setItem("apps-view", v);
    },
  };
}
