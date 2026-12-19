// The look of the console as a set of knobs (E-552). One table drives the
// settings screen, the presets and what comes back from storage: a knob not
// in it is dropped, a value out of range is clamped. derive.ts turns knobs
// into CSS custom properties; components only ever read those.

export type Option = readonly [value: string | number, label: string];
export type Knob =
  | { key: string; label: string; min: number; max: number; step: number; unit?: string; hue?: boolean }
  | { key: string; label: string; options: readonly Option[] }
  | { key: string; label: string; fonts: true };
export type Group = { name: string; knobs: readonly Knob[] };

export const FONTS = ["Plus Jakarta Sans", "Inter", "Red Hat Display", "Nunito", "Figtree", "DM Sans", "Manrope", "Outfit", "Quicksand", "Lexend", "Rubik"] as const;

const onOff: readonly Option[] = [[1, "On"], [0, "Off"]];

/** Every knob a person can set, in the order the settings screen shows them. */
export const GROUPS: readonly Group[] = [
  {
    name: "Grays",
    knobs: [
      { key: "nH", label: "Hue of the grays", min: 0, max: 360, step: 1, unit: "°", hue: true },
      { key: "nC", label: "Warmth of the grays", min: 0, max: 0.03, step: 0.001 },
      { key: "bgL", label: "Page lightness", min: 0.94, max: 1, step: 0.002 },
      { key: "surfK", label: "Cards: step from the page", min: 0, max: 0.08, step: 0.002 },
      { key: "chL", label: "Sidebar lightness", min: 0, max: 0.3, step: 0.005 },
      { key: "inkL", label: "Text lightness", min: 0, max: 0.3, step: 0.005 },
      { key: "muteL", label: "Gray text lightness", min: 0.3, max: 0.6, step: 0.005 },
      { key: "lineL", label: "Line lightness", min: 0.7, max: 0.93, step: 0.005 },
    ],
  },
  {
    name: "Accent",
    knobs: [
      { key: "aH", label: "Hue", min: 0, max: 360, step: 1, unit: "°", hue: true },
      { key: "aC", label: "Colorfulness", min: 0, max: 0.26, step: 0.005 },
      { key: "aL", label: "Lightness", min: 0.4, max: 0.7, step: 0.005 },
      { key: "acc", label: "Where the accent goes", options: [["signal", "Links only"], ["accent", "Links and charts"], ["mix", "Charts only"], ["ink", "Nowhere"]] },
    ],
  },
  {
    name: "States",
    knobs: [
      { key: "sCk", label: "Colorfulness", min: 0.4, max: 1.4, step: 0.02, unit: "×" },
      { key: "sLk", label: "Lightness", min: -0.12, max: 0.12, step: 0.005 },
      { key: "wH", label: "Yellow: hue", min: 50, max: 100, step: 1, unit: "°" },
      { key: "tint", label: "Tinted surfaces", min: 0, max: 30, step: 1, unit: "%" },
      { key: "wTxt", label: "Yellow text", options: [["plain", "As yellow"], ["dark", "Darkened"]] },
    ],
  },
  {
    name: "Liveliness",
    knobs: [
      { key: "lAur", label: "Light behind the headline", min: 0, max: 1, step: 0.05 },
      { key: "lViz", label: "Color in pictures at rest", min: 0, max: 1, step: 0.05 },
      { key: "lGlow", label: "Glow around the agent", min: 0, max: 1, step: 0.05 },
      { key: "lPtr", label: "Light under the pointer", min: 0, max: 1, step: 0.05 },
    ],
  },
  {
    name: "Gradient",
    knobs: [
      { key: "gSrc", label: "Colors", options: [["site", "Website"], ["acc", "Around the accent"], ["two", "Two hues"], ["mono", "Accent, light to dark"]] },
      { key: "gEq", label: "Equal lightness (same contrast)", options: onOff },
      { key: "gIp", label: "Blend in", options: [["oklch", "OKLCH (clean)"], ["srgb", "sRGB"]] },
      { key: "gH1", label: "Hue 1", min: 0, max: 360, step: 1, unit: "°", hue: true },
      { key: "gH2", label: "Hue 2", min: 0, max: 360, step: 1, unit: "°", hue: true },
      { key: "gCk", label: "Colorfulness", min: 0, max: 1.5, step: 0.05, unit: "×" },
      { key: "gLk", label: "Lightness", min: -0.15, max: 0.15, step: 0.005 },
      { key: "gSpd", label: "Speed (0 stands still)", min: 0, max: 12, step: 0.5, unit: "s" },
      { key: "gText", label: "Agent text shimmers", options: onOff },
      { key: "gFill", label: "Agent notes: tinted surface", min: 0, max: 0.3, step: 0.01 },
      { key: "gRing", label: "Agent in the corner: ring", options: [[0, "Off"], [1, "On"]] },
      { key: "agent", label: "Gradient means the agent", options: [["all", "Wherever it acts"], ["text", "Its notes only"]] },
    ],
  },
  {
    name: "App icons",
    knobs: [
      { key: "appSat", label: "Brand color of the icons", min: 0, max: 1, step: 0.05 },
      { key: "appL", label: "Gray icons: lightness", min: 0.15, max: 0.6, step: 0.01 },
    ],
  },
  {
    name: "Dark",
    knobs: [
      { key: "dBg", label: "Page lightness", min: 0.08, max: 0.26, step: 0.005 },
      { key: "dSurf", label: "Cards: step from the page", min: 0.02, max: 0.1, step: 0.002 },
      { key: "dCh", label: "Sidebar lightness", min: 0, max: 0.2, step: 0.005 },
    ],
  },
  {
    name: "Type and shape",
    knobs: [
      { key: "font", label: "Typeface", fonts: true },
      { key: "fs", label: "Base size", min: 12, max: 18, step: 0.5, unit: "px" },
      { key: "fw", label: "Heading weight", min: 400, max: 800, step: 100 },
      { key: "lh", label: "Line height", min: 1.25, max: 1.75, step: 0.05 },
      { key: "rL", label: "Card corners", min: 0, max: 40, step: 1, unit: "px" },
      { key: "u", label: "Spacing unit", min: 3, max: 8, step: 0.5, unit: "px" },
    ],
  },
  {
    name: "Buttons",
    knobs: [{ key: "primary", label: "Main button", options: [["accent", "Accent"], ["ink", "Black"]] }],
  },
];

/** The liveliness levels: each sets the four liveliness knobs. */
export const LEVELS = [
  { level: 0, name: "Calm", says: "Still. Only the agent's work moves.", knobs: { lAur: 0, lViz: 0, lGlow: 0, lPtr: 0 } },
  { level: 1, name: "Lively", says: "Soft light behind the headline, color in the pictures, light under the pointer.", knobs: { lAur: 0.5, lViz: 0.8, lGlow: 0.5, lPtr: 0.5 } },
  { level: 2, name: "Vivid", says: "Light under the whole page, and all of it stronger.", knobs: { lAur: 1, lViz: 1, lGlow: 1, lPtr: 1 } },
] as const;
const LIVELY = ["live", "lAur", "lViz", "lGlow", "lPtr"] as const;

export type Knobs = Record<string, number | string>;

// The brand defaults; every other look changes some of them.
const brand: Knobs = {
  aH: 249.6, aC: 0.153, aL: 0.559, acc: "accent", nH: 0, nC: 0, bgL: 1, surfK: 0.039, chL: 0, inkL: 0, muteL: 0.45, lineL: 0.82,
  sCk: 1, sLk: 0, wH: 78.8, tint: 10, wTxt: "dark", gSrc: "site", gH1: 160, gH2: 300, gCk: 1, gLk: 0, gSpd: 5, gText: 1, gFill: 0, gRing: 0,
  gEq: 0, gIp: "srgb", agent: "text", appSat: 1, appL: 0.32, dBg: 0.16, dSurf: 0.055, dCh: 0, rL: 20, rB: 30, u: 4,
  font: "Plus Jakarta Sans", fs: 14, fw: 700, lh: 1.45, blur: 24, pulse: 1.6, dur: 300, primary: "ink",
};

/** The looks to start from; the first is the default. */
export const PRESETS: Record<string, { says: string; knobs: Knobs }> = {
  Eigen: {
    says: "Black and white carry everything; color is a signal.",
    knobs: {
      ...brand, live: 1, lAur: 0.5, lViz: 0.8, lGlow: 0.5, lPtr: 0.5, aH: 252, aC: 0.165, aL: 0.52, acc: "signal", nH: 265, nC: 0.004, surfK: 0.035,
      inkL: 0.17, muteL: 0.47, lineL: 0.89, sLk: -0.03, wH: 72, tint: 9, gEq: 1, gIp: "oklch", gCk: 1.05, gSpd: 7, gFill: 0.07, gRing: 1, agent: "all",
      appSat: 0.9, dBg: 0.165, dSurf: 0.05,
    },
  },
  Website: { says: "The colors of the website, as they are.", knobs: { ...brand } },
  Quieter: { says: "Softer icons and states.", knobs: { ...brand, appSat: 0.35, acc: "mix", tint: 8, sCk: 0.85, gSpd: 9, gFill: 0.1, muteL: 0.42 } },
  Warm: {
    says: "Warm grays, a two-tone gradient.",
    knobs: { ...brand, nH: 75, nC: 0.008, bgL: 0.995, surfK: 0.035, chL: 0.12, inkL: 0.16, muteL: 0.44, aH: 255, gSrc: "two", gH1: 40, gH2: 260, dBg: 0.17, dCh: 0.06 },
  },
  Cool: { says: "Blue grays, the gradient around the accent.", knobs: { ...brand, nH: 250, nC: 0.01, surfK: 0.03, chL: 0.16, inkL: 0.18, muteL: 0.46, lineL: 0.85, gSrc: "acc", appSat: 0.6, dBg: 0.17 } },
  Contrast: { says: "Darker gray text, clearer lines.", knobs: { ...brand, muteL: 0.38, lineL: 0.75, surfK: 0.05, sLk: -0.04, wH: 70, tint: 14, gText: 0, gRing: 1, dSurf: 0.07 } },
  Monochrome: { says: "No color but the states.", knobs: { ...brand, appSat: 0, acc: "ink", gSrc: "mono", sCk: 0.9, gRing: 1, gFill: 0.06 } },
};
export const DEFAULT_PRESET = "Eigen";

const knobs = GROUPS.flatMap((g) => g.knobs);
const byKey = new Map(knobs.map((k) => [k.key, k]));

/** A preset's knobs with the person's liveliness kept: a look changes paint, not motion. */
export function applyPreset(name: string, current: Knobs): Knobs {
  const p = PRESETS[name] ?? PRESETS[DEFAULT_PRESET]!;
  const keep = Object.fromEntries(LIVELY.filter((k) => current[k] !== undefined).map((k) => [k, current[k]!]));
  return { ...PRESETS[DEFAULT_PRESET]!.knobs, ...p.knobs, ...keep };
}

/** The knobs of a liveliness level. */
export function applyLevel(level: number, current: Knobs): Knobs {
  const l = LEVELS.find((x) => x.level === level) ?? LEVELS[1];
  return { ...current, live: l.level, ...l.knobs };
}

/** Which liveliness level the knobs are on. */
export const levelOf = (k: Knobs) => Math.max(0, Math.min(2, Math.round(Number(k.live) || 0)));

/** Knobs from storage or an import, made safe: unknown keys dropped, numbers clamped, options checked. */
export function clean(raw: unknown): Knobs {
  const base = { ...PRESETS[DEFAULT_PRESET]!.knobs };
  if (!raw || typeof raw !== "object") return base;
  for (const [key, value] of Object.entries(raw as Record<string, unknown>)) {
    if (key === "live") {
      base.live = levelOf({ live: value as number });
      continue;
    }
    const k = byKey.get(key);
    if (!k) continue;
    if ("fonts" in k) {
      if (FONTS.includes(value as (typeof FONTS)[number])) base[key] = value as string;
    } else if ("options" in k) {
      const hit = k.options.find(([v]) => String(v) === String(value));
      if (hit) base[key] = hit[0];
    } else if (typeof value === "number" && Number.isFinite(value)) {
      base[key] = Math.min(k.max, Math.max(k.min, value));
    }
  }
  return base;
}

/** The preset the knobs match exactly, if any. */
export function presetOf(k: Knobs): string | undefined {
  return Object.keys(PRESETS).find((name) => {
    const p = applyPreset(name, k);
    return knobs.every((x) => LIVELY.includes(x.key as (typeof LIVELY)[number]) || String(p[x.key]) === String(k[x.key]));
  });
}
