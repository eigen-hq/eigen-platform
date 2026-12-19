// The person's look of the console (E-552): knobs and mode, kept in this
// browser, applied to the root element before the first paint and on every
// change. The default is the Eigen look, lively, dark.
import { derive, type Look } from "./derive.ts";
import { loadFont } from "./fonts.ts";
import { applyLevel, applyPreset, clean, DEFAULT_PRESET, levelOf, presetOf, type Knobs } from "./knobs.ts";

export type Mode = "dark" | "light" | "system";
const KEY = "cell.look";
const MODES: Mode[] = ["dark", "light", "system"];

function stored(): { knobs: Knobs; mode: Mode } {
  try {
    const raw = JSON.parse(localStorage.getItem(KEY) ?? "null");
    return { knobs: clean(raw?.knobs), mode: MODES.includes(raw?.mode) ? raw.mode : "dark" };
  } catch {
    return { knobs: clean(null), mode: "dark" }; // a broken entry starts over with the default
  }
}

const system = matchMedia("(prefers-color-scheme: dark)");
const start = stored();
let knobs = $state<Knobs>(start.knobs);
let mode = $state<Mode>(start.mode);
let systemDark = $state(system.matches);
system.addEventListener("change", () => {
  systemDark = system.matches;
  paint();
});

const dark = () => (mode === "system" ? systemDark : mode === "dark");
let look = $state<Look>(derive(knobs, dark()));

function paint() {
  look = derive(knobs, dark());
  const root = document.documentElement;
  for (const [k, v] of Object.entries(look.vars)) root.style.setProperty(k, v);
  for (const [k, v] of Object.entries(look.flags)) root.dataset[k] = v;
  root.toggleAttribute("data-lv", look.flags.live !== "0");
  root.style.colorScheme = dark() ? "dark" : "light";
  loadFont(String(knobs.font));
  // The sign-in pages next door (auth.<domain>) come in the same tone.
  const up = location.hostname.split(".").slice(1).join(".");
  document.cookie = `cell_tone=${mode}; path=/; max-age=31536000; samesite=lax${up.includes(".") ? `; domain=${up}; secure` : ""}`;
}

function save() {
  try {
    localStorage.setItem(KEY, JSON.stringify({ knobs, mode }));
  } catch (e) {
    console.error("the look could not be kept in this browser", e);
  }
  paint();
}

paint();

export const theme = {
  get knobs() {
    return knobs;
  },
  get mode() {
    return mode;
  },
  get dark() {
    return dark();
  },
  get level() {
    return levelOf(knobs);
  },
  /** The preset the look matches, or undefined once a knob was changed. */
  get preset() {
    return presetOf(knobs);
  },
  get checks() {
    return look.checks;
  },
  /** A color along the whole gradient (0 to 1), around the color wheel, so no two stops meet in grey. */
  ramp(t: number) {
    const s = look.stops, x = Math.max(0, Math.min(0.9999, t)) * (s.length - 1), i = Math.floor(x), [a, b = a] = [s[i], s[i + 1]];
    if (!a) return "transparent";
    const k = x - i, dh = ((b![2] - a[2] + 540) % 360) - 180;
    return `oklch(${(a[0] + (b![0] - a[0]) * k).toFixed(3)} ${(a[1] + (b![1] - a[1]) * k).toFixed(3)} ${(a[2] + dh * k).toFixed(1)})`;
  },
  /** The color of the light under the pointer at a place across the page (0 left, 1 right). */
  cool(t: number) {
    const [a, b = a] = look.stops;
    if (!a) return { soft: "transparent", sharp: "transparent" };
    const k = Math.min(1, Math.max(0, t));
    let dh = b![2] - a[2];
    if (dh > 180) dh -= 360;
    if (dh < -180) dh += 360;
    const h = (a[2] + dh * k).toFixed(1), d = dark();
    return {
      soft: `oklch(${d ? 0.55 : 0.9} ${d ? 0.13 : 0.075} ${h})`,
      sharp: `oklch(${(a[0] + (b![0] - a[0]) * k).toFixed(3)} ${(a[1] + (b![1] - a[1]) * k).toFixed(3)} ${h})`,
    };
  },
  set(key: string, value: number | string) {
    knobs = clean({ ...knobs, [key]: value });
    save();
  },
  pick(preset: string) {
    knobs = applyPreset(preset, knobs);
    save();
  },
  setLevel(level: number) {
    knobs = applyLevel(level, knobs);
    save();
  },
  setMode(m: Mode) {
    mode = m;
    save();
  },
  reset() {
    knobs = applyLevel(1, applyPreset(DEFAULT_PRESET, {}));
    mode = "dark";
    save();
  },
  /** The look as a file to share: the knobs, readable and importable. */
  export: () => JSON.stringify({ look: "cell.console", knobs }, null, 2),
  /** Takes a shared look; says what was wrong with it instead of half applying it. */
  import(text: string) {
    let raw: unknown;
    try {
      raw = JSON.parse(text);
    } catch {
      throw new Error("This is not a look: it is not JSON. Paste the text you copied with Copy look.");
    }
    const k = (raw as { knobs?: unknown })?.knobs;
    if (!k || typeof k !== "object") throw new Error("This is not a look: it has no knobs. Paste the text you copied with Copy look.");
    knobs = clean(k);
    save();
  },
};
