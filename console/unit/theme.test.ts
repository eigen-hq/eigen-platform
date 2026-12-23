// The look engine against the design artifact (c56891c6): its own apply()
// on the Eigen knobs gave these variables, dumped from the page per mode and
// liveliness level. derive() must give the same, but for the color of the
// pictures at rest (--vrest, --vhov): it is on since E-587.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { derive } from "../src/lib/theme/derive.ts";
import { applyLevel, applyPreset, clean, DEFAULT_PRESET, levelOf, PRESETS, presetOf } from "../src/lib/theme/knobs.ts";

const dark1: Record<string, string> = {
  "--bg-page": "oklch(0.165 0.004 265)", "--surface": "oklch(0.215 0.004 265)", "--raised": "oklch(0.270 0.004 265)", "--ink": "oklch(0.958 0.002 265)",
  "--mute": "oklch(0.718 0.003 265)", "--line": "oklch(0.958 0.002 265 / 0.200)", "--accent": "oklch(0.632 0.140 262)", "--accent-hi": "oklch(0.752 0.112 262)",
  "--accent-lo": "oklch(0.512 0.140 262)", "--accent-soft": "oklch(0.300 0.050 252)", "--accent-ink": "oklch(0.800 0.115 252)", "--ok": "oklch(0.623 0.145 158)",
  "--warn": "oklch(0.784 0.170 70.1)", "--bad": "oklch(0.662 0.191 22.1)", "--chrome": "oklch(0.000 0.006 265)", "--viz": "oklch(0.958 0.002 265)",
  "--app-mono": "oklch(0.516 0.004 265)", "--primary": "oklch(0.958 0.002 265)", "--on-primary": "oklch(0.200 0.000 0)",
  "--s1": "4px", "--s2": "8px", "--s3": "12px", "--s4": "16px", "--s5": "20px", "--s8": "32px", "--r-sm": "8px", "--r-md": "12px", "--r-lg": "20px",
  "--r-screen": "32px", "--r-btn": "999px", "--r-pill": "999px", "--blur": "24px", "--nav-w": "248px", "--k": "1.0000",
  "--hl": "oklch(0.958 0.002 265 / 0.124)", "--hl3": "oklch(0.958 0.002 265 / 0.420)", "--link": "oklch(0.632 0.140 262)",
  "--fw-h": "700", "--lh": "1.45", "--pulse": "1.6s", "--dur": "300ms",
  "--shadow-sm": "0 1px 2px #0000004d,0 12px 32px #00000066", "--shadow-lg": "0 1px 2px #00000066,0 20px 44px #00000080", "--ease": "cubic-bezier(.22,.8,.26,1)",
  "--grad": "linear-gradient(90deg in oklch,oklch(0.700 0.152 158.0),oklch(0.700 0.137 259.6),oklch(0.700 0.179 76.9),oklch(0.700 0.201 22.1),oklch(0.700 0.152 158.0))",
  "--gradsoft": "linear-gradient(110deg in oklch,oklch(0.700 0.152 158.0 / 0.07),oklch(0.700 0.137 259.6 / 0.07),oklch(0.700 0.179 76.9 / 0.07),oklch(0.700 0.201 22.1 / 0.07),oklch(0.700 0.152 158.0 / 0.07))",
  "--g1": "oklch(0.700 0.152 158.0)", "--g2": "oklch(0.700 0.137 259.6)", "--g3": "oklch(0.700 0.179 76.9)", "--g4": "oklch(0.700 0.201 22.1)",
  "--gspd": "7s", "--gplay": "running", "--tint": "9%", "--appsat": "0.9",
  "--a1": "oklch(0.700 0.167 158.0)", "--a2": "oklch(0.700 0.150 259.6)", "--a3": "oklch(0.700 0.196 76.9)", "--a4": "oklch(0.700 0.200 22.1)",
  "--aur": "21.0%", "--aurn": "15.0%", "--glw": "18.0%", "--vrest": "80%", "--vhov": "80%", "--plw": "16.0%", "--icw": "46%",
  "--gradsoft2": "linear-gradient(110deg in oklch,oklch(0.700 0.152 158.0 / 0.039),oklch(0.700 0.137 259.6 / 0.039),oklch(0.700 0.179 76.9 / 0.039),oklch(0.700 0.201 22.1 / 0.039),oklch(0.700 0.152 158.0 / 0.039))",
  "--shade": "oklch(0.958 0.002 265 / 0.0491)", "--shade-h": "oklch(0.958 0.002 265 / 0.0891)", "--shade-l": "oklch(0.958 0.002 265 / 0.0766)",
};
const light1: Record<string, string> = {
  "--bg-page": "oklch(1.000 0.004 265)", "--surface": "oklch(0.965 0.004 265)", "--raised": "oklch(1.000 0.004 265)", "--ink": "oklch(0.170 0.006 265)",
  "--mute": "oklch(0.470 0.004 265)", "--line": "oklch(0.170 0.006 265 / 0.133)", "--accent": "oklch(0.520 0.165 252)", "--accent-hi": "oklch(0.640 0.132 252)",
  "--accent-lo": "oklch(0.400 0.165 252)", "--accent-soft": "oklch(0.955 0.030 252)", "--accent-ink": "oklch(0.430 0.165 252)", "--ok": "oklch(0.511 0.143 150.9)",
  "--warn": "oklch(0.644 0.140 72)", "--bad": "oklch(0.547 0.216 22.5)", "--chrome": "oklch(0.000 0.006 265)", "--viz": "oklch(0.170 0.006 265)",
  "--app-mono": "oklch(0.320 0.004 265)", "--primary": "oklch(0.170 0.006 265)", "--on-primary": "oklch(1.000 0.000 0)",
  "--hl": "oklch(0.170 0.006 265 / 0.082)", "--hl3": "oklch(0.170 0.006 265 / 0.278)", "--link": "oklch(0.520 0.165 252)",
  "--shadow-sm": "0 1px 2px #0000000f,0 12px 32px #00000014", "--shadow-lg": "0 1px 2px #00000014,0 20px 44px #00000024",
  "--grad": "linear-gradient(90deg in oklch,oklch(0.560 0.150 150.9),oklch(0.560 0.161 249.6),oklch(0.560 0.147 78.8),oklch(0.560 0.227 22.5),oklch(0.560 0.150 150.9))",
  "--g1": "oklch(0.560 0.150 150.9)", "--g2": "oklch(0.560 0.161 249.6)", "--g3": "oklch(0.560 0.147 78.8)", "--g4": "oklch(0.560 0.227 22.5)",
  "--a1": "oklch(0.800 0.165 150.9)", "--a2": "oklch(0.800 0.177 249.6)", "--a3": "oklch(0.800 0.162 78.8)", "--a4": "oklch(0.800 0.200 22.5)",
  "--aur": "22.0%", "--aurn": "15.0%", "--glw": "14.0%", "--vrest": "80%", "--vhov": "80%", "--plw": "20.0%", "--icw": "46%",
  "--shade": "oklch(0.170 0.006 265 / 0.0449)", "--shade-h": "oklch(0.170 0.006 265 / 0.0849)", "--shade-l": "oklch(0.170 0.006 265 / 0.0348)",
};
// What the other levels change.
const levels: Record<string, Record<string, string>> = {
  dark0: { "--aur": "0.0%", "--aurn": "0.0%", "--glw": "0.0%", "--vrest": "0%", "--vhov": "0%", "--plw": "0.0%", "--icw": "46%", "--shade-l": "oklch(0.958 0.002 265 / 0.0591)" },
  dark2: { "--aur": "42.0%", "--aurn": "30.0%", "--glw": "36.0%", "--vrest": "100%", "--vhov": "100%", "--plw": "32.0%", "--icw": "64%", "--shade-l": "oklch(0.958 0.002 265 / 0.0941)" },
  light0: { "--aur": "0.0%", "--aurn": "0.0%", "--glw": "0.0%", "--vrest": "0%", "--vhov": "0%", "--plw": "0.0%", "--icw": "46%", "--shade-l": "oklch(0.170 0.006 265 / 0.0449)" },
  light2: { "--aur": "44.0%", "--aurn": "30.0%", "--glw": "28.0%", "--vrest": "100%", "--vhov": "100%", "--plw": "40.0%", "--icw": "64%", "--shade-l": "oklch(0.170 0.006 265 / 0.0247)" },
};

const eigen = () => applyPreset(DEFAULT_PRESET, {});

test("the Eigen look gives the artifact's variables, dark and light", () => {
  for (const [dark, want] of [[true, dark1], [false, light1]] as const) {
    const { vars } = derive(eigen(), dark);
    for (const [k, v] of Object.entries(want)) assert.equal(vars[k], v, `${dark ? "dark" : "light"} ${k}`);
  }
});

test("the agent's words are read on light too: the gradient as text is deeper there (E-591)", () => {
  const [night, paper] = [derive(eigen(), true).vars, derive(eigen(), false).vars];
  assert.equal(night["--grad-ink"], night["--grad"]);
  assert.match(paper["--grad-ink"]!, /^linear-gradient\(90deg in oklch,oklch\(0\.490 0\.150 150\.9\)/);
});

test("each liveliness level gives the artifact's light and glow", () => {
  for (const [name, want] of Object.entries(levels)) {
    const { vars, flags } = derive(applyLevel(Number(name.at(-1)), eigen()), name.startsWith("dark"));
    for (const [k, v] of Object.entries(want)) assert.equal(vars[k], v, `${name} ${k}`);
    assert.equal(flags.live, name.at(-1));
  }
});

test("the artifact's switches come out as flags", () => {
  assert.deepEqual(derive(eigen(), true).flags, { tone: "night", live: "1", gtext: "1", agent: "all", gring: "1", gfill: "1", acc: "signal", wtxt: "dark" });
});

test("a preset keeps the liveliness and is recognized again", () => {
  const calm = applyLevel(0, eigen());
  const warm = applyPreset("Warm", calm);
  assert.equal(levelOf(warm), 0);
  assert.equal(warm.lAur, 0);
  assert.equal(presetOf(warm), "Warm");
  assert.equal(presetOf({ ...warm, aH: 10 }), undefined);
  for (const name of Object.keys(PRESETS)) assert.equal(presetOf(applyPreset(name, {})), name);
});

test("stored knobs are cleaned: unknown keys dropped, numbers clamped, options checked", () => {
  const k = clean({ aH: 999, nope: 1, acc: "rainbow", font: "Comic Sans", gEq: "0", live: 7 });
  assert.equal(k.aH, 360);
  assert.equal("nope" in k, false);
  assert.equal(k.acc, eigen().acc);
  assert.equal(k.font, "Plus Jakarta Sans");
  assert.equal(k.gEq, 0);
  assert.equal(k.live, 2);
  assert.deepEqual(clean("garbage"), eigen());
});

test("the default look passes its own contrast checks", () => {
  for (const dark of [true, false]) {
    const failing = derive(eigen(), dark).checks.filter((c) => c.ratio < c.needs && !c.what.startsWith("Yellow"));
    assert.deepEqual(failing, [], dark ? "dark" : "light");
  }
});

// The build rewrites light-dark() into two variables nothing here sets, so
// both colors come out side by side and none is drawn. The mock serves the
// source and does not show it. A color per tone is a rule of its own:
// :root[data-tone="paper"].
test("no style uses light-dark(), which the build breaks", () => {
  const src = new URL("../src/", import.meta.url);
  const used = (readdirSync(src, { recursive: true }) as string[]).filter((f) => /\.(svelte|css|ts)$/.test(f) && readFileSync(new URL(f, src), "utf8").includes("light-dark("));
  assert.deepEqual(used, []);
});
