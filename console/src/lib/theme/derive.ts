// Knobs to CSS custom properties (E-552). Pure: the same knobs and mode give
// the same variables, so the settings screen, the first paint and the tests
// all go through here. Colors are computed in OKLCH; contrast in sRGB.
import { levelOf, type Knobs } from "./knobs.ts";

export type L3 = [number, number, number];

const cl = (x: number) => Math.min(1, Math.max(0, x));

// OKLCH to linear sRGB, clipped to the gamut.
function ok2rgb(L: number, C: number, H: number): L3 {
  const h = (H * Math.PI) / 180, a = C * Math.cos(h), b = C * Math.sin(h);
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  return [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ].map(cl) as L3;
}
const gam = (x: number) => (x <= 0.0031308 ? 12.92 * x : 1.055 * Math.pow(x, 1 / 2.4) - 0.055);
const lum = (c: L3) => {
  const [r, g, b] = ok2rgb(...c);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
/** WCAG contrast ratio of two OKLCH colors. */
export const contrast = (a: L3, b: L3) => {
  const x = lum(a), y = lum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
};

const oklch = (v: L3) => `oklch(${v[0].toFixed(3)} ${v[1].toFixed(3)} ${v[2]})`;
const grad = (v: L3, al = 1) => `oklch(${v[0].toFixed(3)} ${v[1].toFixed(3)} ${v[2].toFixed(1)}${al < 1 ? " / " + al : ""})`;

export type Check = { what: string; ratio: number; needs: number };
export type Look = {
  /** CSS custom properties, without the leading dashes' meaning changed: keys start with "--". */
  vars: Record<string, string>;
  /** Switches the CSS reads as data attributes on the root (data-live, data-acc, ...). */
  flags: Record<string, string>;
  /** The contrast pairs people read, with their WCAG ratio. */
  checks: Check[];
  /** The gradient's stops in OKLCH: the light under the pointer blends the first two. */
  stops: L3[];
};

export function derive(T: Knobs, dark: boolean): Look {
  const n = (k: string) => Number(T[k]) || 0;
  const s = (k: string) => String(T[k]);
  const d = dark;
  const aH = n("aH"), aC = n("aC"), nH = n("nH"), nC = n("nC");
  const N = (L: number, k = 1): L3 => [cl(L), nC * k, nH];
  const a: L3 = d ? [n("aL") + 0.112, aC * 0.85, aH + 10] : [n("aL"), aC, aH];
  const sb = d
    ? { ok: [0.653, 0.145, 158], warn: [0.814, 0.17, n("wH") - 1.9], bad: [0.692, 0.191, 22.1] }
    : { ok: [0.541, 0.143, 150.9], warn: [0.674, 0.14, n("wH")], bad: [0.577, 0.216, 22.5] };
  const S = (v: number[]): L3 => [cl(v[0]! + n("sLk")), v[1]! * n("sCk"), v[2]!];
  const pg = d ? n("dBg") : n("bgL"), sf = d ? n("dBg") + n("dSurf") : n("bgL") - n("surfK");
  const c: Record<string, L3> = {
    "bg-page": N(pg),
    surface: N(sf),
    raised: d ? N(sf + 0.055) : N(Math.max(pg, sf) + 0.03),
    chrome: N(d ? n("dCh") : n("chL"), 1.4),
    ink: d ? N(1 - n("inkL") * 0.25, 0.5) : N(n("inkL"), 1.5),
    mute: d ? N(1 - n("muteL") * 0.6, 0.8) : N(n("muteL")),
    accent: a,
    "accent-hi": [a[0] + 0.12, a[1] * 0.8, a[2]],
    "accent-lo": [a[0] - 0.12, a[1], a[2]],
    "accent-soft": d ? [0.3, aC * 0.3, aH] : [0.955, aC * 0.18, aH],
    "accent-ink": d ? [0.8, aC * 0.7, aH] : [cl(n("aL") - 0.09), aC, aH],
    ok: S(sb.ok),
    warn: S(sb.warn),
    // As text: on light the yellow itself is too pale to read.
    "warn-ink": d ? S(sb.warn) : S([0.52, 0.12, n("wH") - 8]),
    bad: S(sb.bad),
    logo: d ? [1, 0, 0] : [0, 0, 0],
  };
  const acc = s("acc");
  c.viz = acc === "ink" || acc === "signal" ? c.ink! : c.accent!;
  c["app-mono"] = d ? N(0.42 + n("appL") * 0.3) : N(n("appL"));
  const prim = s("primary") === "accent" ? c.accent! : c.ink!;
  c.primary = prim;
  c["on-primary"] = contrast(prim, [1, 0, 0]) >= contrast(prim, [0, 0, 0]) ? [1, 0, 0] : [0.2, 0, 0];

  const v: Record<string, string> = {};
  for (const [k, x] of Object.entries(c)) v[`--${k}`] = oklch(x);

  const u = n("u"), k = n("fs") / 14, px = (x: number) => `${x}px`;
  Object.assign(v, {
    "--s1": px(u), "--s2": px(u * 2), "--s3": px(u * 3), "--s4": px(u * 4), "--s5": px(u * 5), "--s6": px(u * 6), "--s8": px(u * 8),
    "--r-sm": "8px", "--r-md": "12px", "--r-lg": px(n("rL")), "--r-screen": "32px", "--r-btn": n("rB") >= 30 ? "999px" : px(n("rB")), "--r-pill": "999px",
    "--blur": px(n("blur")), "--nav-w": "248px", "--k": k.toFixed(4),
  });

  // Lines are the text color, thinned: they sit right on any surface.
  const la = d ? 0.2 : Math.max(0.06, (1 - (n("lineL") || 0.89)) / (1 - (n("inkL") || 0.17)));
  const ink = c.ink!, inkA = (x: number) => `oklch(${ink[0].toFixed(3)} ${ink[1].toFixed(3)} ${ink[2]} / ${x.toFixed(3)})`;
  v["--line"] = inkA(la);
  v["--hl"] = inkA(la * 0.62);
  v["--hl3"] = inkA(la * 2.1);
  v["--link"] = acc === "ink" || acc === "mix" ? "var(--ink)" : oklch(c.accent!);
  v["--font"] = `'${s("font")} Variable', '${s("font")}', system-ui, sans-serif`;
  v["--fw-h"] = String(n("fw"));
  v["--lh"] = String(n("lh"));
  v["--pulse"] = `${n("pulse")}s`;
  v["--dur"] = `${n("dur")}ms`;
  v["--shadow-sm"] = d ? "0 1px 2px #0000004d,0 12px 32px #00000066" : "0 1px 2px #0000000f,0 12px 32px #00000014";
  v["--shadow-lg"] = d ? "0 1px 2px #00000066,0 20px 44px #00000080" : "0 1px 2px #00000014,0 20px 44px #00000024";
  v["--ease"] = "cubic-bezier(.22,.8,.26,1)";

  // The gradient: the agent's color. Equal lightness keeps the same contrast along it.
  const gl = d ? 0.7 : 0.56, gc = 0.15, src = s("gSrc");
  let gs: L3[] =
    src === "acc" ? [[gl, gc, aH - 45], [gl, gc, aH], [gl, gc, aH + 45]]
    : src === "two" ? [[gl, gc, n("gH1")], [gl, gc, n("gH2")]]
    : src === "mono" ? [[gl - 0.18, aC, aH], [gl + 0.14, aC * 0.7, aH]]
    : d ? [[0.653, 0.145, 158], [0.671, 0.13, 259.6], [0.814, 0.17, 76.9], [0.692, 0.191, 22.1]]
    : [[0.541, 0.143, 150.9], [0.559, 0.153, 249.6], [0.674, 0.14, 78.8], [0.577, 0.216, 22.5]];
  if (n("gEq")) gs = gs.map((x) => [src === "mono" ? x[0] : gl, x[1], x[2]]);
  gs = gs.map((x) => [cl(x[0] + n("gLk")), x[1] * n("gCk"), x[2]]);
  const ip = s("gIp") === "oklch" ? " in oklch" : "";
  const ring = (al = 1) => [...gs, gs[0]!].map((x) => grad(x, al)).join(",");
  const at = (i: number) => gs[i % gs.length]!;
  v["--grad"] = `linear-gradient(90deg${ip},${ring()})`;
  // As text: on light the gradient itself is too pale to read.
  v["--grad-ink"] = d ? v["--grad"]! : `linear-gradient(90deg${ip},${[...gs, gs[0]!].map((x) => grad([Math.min(x[0], 0.49), x[1], x[2]])).join(",")})`;
  v["--gradsoft"] = `linear-gradient(110deg${ip},${ring(n("gFill"))})`;
  v["--gradsoft2"] = `linear-gradient(110deg${ip},${ring(+(n("gFill") * 0.55).toFixed(3))})`;
  for (let i = 0; i < 4; i++) {
    v[`--g${i + 1}`] = grad(at(i));
    v[`--a${i + 1}`] = grad([d ? 0.7 : 0.8, Math.min(0.2, at(i)[1] * 1.1), at(i)[2]]);
  }
  v["--gspd"] = `${n("gSpd")}s`;
  v["--gplay"] = n("gSpd") > 0 ? "running" : "paused";
  v["--tint"] = `${n("tint")}%`;
  v["--appsat"] = String(n("appSat"));

  // Liveliness: how much light and color the page carries at rest.
  const lv = levelOf(T), on = lv > 0;
  const lA = on ? n("lAur") : 0, lV = on ? n("lViz") : 0, lG = on ? n("lGlow") : 0, lP = on ? (T.lPtr == null ? 0.5 : n("lPtr")) : 0;
  v["--aur"] = `${(lA * (d ? 42 : 44)).toFixed(1)}%`;
  v["--aurn"] = `${(lA * 30).toFixed(1)}%`;
  v["--glw"] = `${(lG * (d ? 36 : 28)).toFixed(1)}%`;
  v["--vrest"] = `${Math.round(lV * 100)}%`;
  v["--vhov"] = `${on ? Math.round(Math.max(lV, 0.72) * 100) : 0}%`;
  v["--plw"] = `${(lP * (d ? 32 : 40)).toFixed(1)}%`;
  v["--icw"] = `${lv === 2 ? 64 : 46}%`;

  // Cards as a shade of the text color: light shines through them.
  const sr = (x: L3) => ok2rgb(...x).map(gam);
  const P = sr(c["bg-page"]!), F = sr(c.surface!), I = sr(ink);
  const al = Math.max(0, [0, 1, 2].reduce((q, i) => q + (P[i]! - F[i]!) / (P[i]! - I[i]! || 1), 0) / 3);
  const shade = (x: number) => `oklch(${ink[0].toFixed(3)} ${ink[1].toFixed(3)} ${ink[2]} / ${x.toFixed(4)})`;
  v["--shade"] = shade(al);
  v["--shade-h"] = shade(al + 0.04);
  v["--shade-l"] = shade(d ? al + 0.035 * lP + 0.01 : al * (1 - 0.45 * lP));

  const flags: Record<string, string> = {
    tone: d ? "night" : "paper",
    live: String(lv),
    gtext: String(n("gText")),
    agent: s("agent") || "text",
    gring: String(n("gRing")),
    gfill: n("gFill") > 0 ? "1" : "0",
    acc,
    wtxt: s("wTxt"),
  };

  const checks: Check[] = [
    { what: "Text on cards", ratio: contrast(ink, c.surface!), needs: 4.5 },
    { what: "Gray text on cards", ratio: contrast(c.mute!, c.surface!), needs: 4.5 },
    { what: "Gray text on the page", ratio: contrast(c.mute!, c["bg-page"]!), needs: 4.5 },
    { what: "Sidebar text", ratio: contrast([1, 0, 0], c.chrome!), needs: 4.5 },
    { what: "Main button text", ratio: contrast(c["on-primary"]!, prim), needs: 4.5 },
    { what: "Accent on cards", ratio: contrast(c.accent!, c.surface!), needs: 3 },
    { what: "Green on cards", ratio: contrast(c.ok!, c.surface!), needs: 3 },
    { what: "Yellow on cards", ratio: contrast(c.warn!, c.surface!), needs: 3 },
    { what: "Red on cards", ratio: contrast(c.bad!, c.surface!), needs: 3 },
  ];
  return { vars: v, flags, checks, stops: gs };
}
