// What the accessibility tests look for on a page (E-591). An automatic
// checker (axe) does the bulk; what it cannot see is checked here by looking
// at the page as a person meets it: its pixels, its width, the Tab key.
import AxeBuilder from "@axe-core/playwright";
import type { Page, TestInfo } from "@playwright/test";
import { FRAME, type Finding, type Serious } from "./judge";
import type { Place } from "./places";

// axe's problems in plain words; one that is missing here is said in axe's own.
const AXE: Record<string, string> = {
  "aria-allowed-attr": "Says something to a screen reader that does not fit what it is",
  "aria-input-field-name": "A field has no name",
  "aria-prohibited-attr": "Has a name a screen reader ignores",
  "aria-required-children": "A list or menu without the parts a screen reader expects",
  "aria-required-parent": "A part of a list or menu stands outside of it",
  "aria-toggle-field-name": "A switch has no name",
  "button-name": "A button has no name",
  "color-contrast": "Text is too pale to read",
  "definition-list": "A list of terms is put together wrong",
  "image-alt": "A picture has no words",
  label: "A field has no name",
  "label-content-name-mismatch": "Voice control may not find it by the words one sees",
  "link-in-text-block": "A link looks like the text around it",
  "link-name": "A link has no name",
  list: "A list is put together wrong",
  listitem: "A line of a list stands outside of it",
  "nested-interactive": "A button inside a button: screen readers skip the inner one",
  "role-img-alt": "A picture has no words",
  "scrollable-region-focusable": "Cannot be scrolled with the keyboard",
  "select-name": "A choice has no name",
  "summary-name": "Something to unfold has no name",
  "svg-img-alt": "A picture has no words",
  "target-size": "Too small to hit with a finger (under 24 pixels)",
};
// What axe cannot see. The WCAG criterion is in brackets.
const OWN = {
  "picture-words": ["serious", "A drawn picture has no words", "Give the box around the canvas role=img and an aria-label that says what the picture says (1.1.1)."],
  "mouse-only": ["serious", "Looks like something to press, but no key reaches it", "Make it a button or a link, so Tab reaches it and Enter presses it; if it does nothing, take the pointer cursor away (2.1.1)."],
  "hover-only": ["serious", "Shows only under a mouse pointer", "Show it on touch screens and when the keyboard reaches it: @media (hover: none) and :focus-within (2.1.1)."],
  "cut-off-narrow": ["serious", "Cut off on a narrow screen (320 pixels, or 400 % zoom)", "Let it wrap or shrink: min-width: 0, flex-wrap, overflow-wrap: anywhere (1.4.10)."],
  "cut-off-large": ["serious", "Cut off with text at 200 %", "Let it wrap or grow instead of a fixed width (1.4.4)."],
  "focus-unseen": ["serious", "One does not see that the keyboard is here", "Show :focus-visible, such as outline: 2px solid var(--focus) (2.4.7)."],
  "focus-hidden": ["serious", "The keyboard lands on something that is not on the screen", "Take it out of the way while it is hidden (inert, or visibility: hidden), or show it on focus (2.4.7)."],
  "focus-covered": ["serious", "The keyboard lands under something that covers it", "Keep room for what is fixed: scroll-padding (2.4.11)."],
  trapped: ["critical", "The keyboard gets stuck", "Let Tab go on to the next element (2.1.2)."],
  moves: ["moderate", "Moves although the person asked for no motion", "Stand still with prefers-reduced-motion (2.2.2, 2.3.3)."],
  "same-title": ["serious", "The browser tab says the same on every page", "Set document.title with the page's name (2.4.2)."],
  "not-by-keyboard": ["critical", "The keyboard does not get there", "Make it reachable with Tab and pressable with Enter (2.1.1)."],
  "focus-lost": ["serious", "The keyboard is thrown back to the top of the page", "Put the focus on what took its place (2.4.3)."],
  "focus-stays-behind": ["serious", "It opens, but the keyboard stays behind it", "Put the focus into it when it opens (2.4.3)."],
  "leaves-dialog": ["moderate", "Tab leaves it for the page behind it", "Keep Tab inside while it is open, as ds/Sheet.svelte does, and say aria-modal (2.4.3)."],
  "no-escape": ["serious", "Escape does not close it", "Close it on Escape (2.1.2)."],
} satisfies Record<string, [Serious, string, string]>;
export type Rule = keyof typeof OWN;

declare global {
  interface Window {
    /** Helpers inside the page, put there before it loads. */
    a11y: {
      name(el: Element): string;
      example(el: Element): string;
      inFrame(el: Element): boolean;
      seen(el: Element): boolean;
      walk: { on?: Element; look?: string; been: Set<Element>; same: Element[] };
    };
  }
}

/** Where a place in the page is, and how it looks in the source. */
type At = { name: string; example: string; frame: boolean };
// axe wants the very words one sees in the name; "Meet: 17 people" for a
// logo and 17 is what voice control needs, so this is no more than a hint.
const MILD: Record<string, Serious> = { "label-content-name-mismatch": "moderate" };
// The letter in an app's icon stands for its logo, which has no contrast to keep (1.4.3).
const LOGO = "[data-icon]";

// Runs in the page. Names leave out what a build makes up (svelte-x1y2), so
// the list of known problems survives a change of styles.
function helpers() {
  const own = (e: Element) => [...e.classList].filter((c) => !c.startsWith("svelte-"));
  const FOCUS = 'a[href],button:not([disabled]),input:not([disabled]):not([type=hidden]),select,textarea,summary,[tabindex]:not([tabindex="-1"])';
  window.a11y = {
    name(el) {
      const parts: string[] = [];
      for (let e: Element | null = el, classed = 0; e && e !== document.body && classed < 2 && parts.length < 5; e = e.parentElement) {
        parts.unshift(e.tagName.toLowerCase() + own(e).map((c) => `.${c}`).join(""));
        if (own(e).length) classed++;
      }
      return parts.join(" > ");
    },
    example: (el) => `<${el.tagName.toLowerCase()}${[...el.attributes].filter((a) => /^(aria-|role|title|href|type|name|placeholder)/.test(a.name)).map((a) => ` ${a.name}="${a.value.slice(0, 60)}"`).join("")}> ${(el.textContent ?? "").trim().replace(/\s+/g, " ").slice(0, 60)}`.trim(),
    inFrame: (el) => !el.closest("main, [role=dialog]"),
    seen(el) {
      const r = el.getBoundingClientRect();
      return r.width > 1 && r.height > 1 && el.checkVisibility({ opacityProperty: true, visibilityProperty: true });
    },
    walk: { been: new Set(), same: [] },
  };
  Object.assign(window.a11y, { FOCUS });
}

/** What a test found on one place; the report reads it from the test's attachment. */
export class Found {
  private found: Finding[] = [];
  /** Texts whose contrast nobody could measure. */
  unsure: string[] = [];
  private readonly place: string;
  constructor(place: string) {
    this.place = place;
  }
  add(rule: string, at: At, words?: { serious: Serious; problem: string; fix: string }) {
    const [serious, problem, fix] = words ? [words.serious, words.problem, words.fix] : OWN[rule as Rule];
    this.found.push({ page: at.frame ? FRAME : this.place, rule, problem, serious, element: at.name, example: at.example, fix });
  }
  lost(at: At) {
    this.unsure.push(`${at.frame ? FRAME : this.place}: ${at.name}`);
  }
  /** A problem of the page as a whole, or of one thing that is named here. */
  say(rule: Rule, name: string, frame = false) {
    this.add(rule, { name, example: "", frame });
  }
  save = (info: TestInfo) => info.attach("a11y", { contentType: "application/json", body: JSON.stringify({ found: this.found, unsure: this.unsure }) });
}

/** Until nothing came or went in the page for a moment; a page that writes all the time is taken as it is. */
export const calm = (page: Page) =>
  page.evaluate(
    () =>
      new Promise<void>((done) => {
        const end = () => (watch.disconnect(), clearTimeout(soon), clearTimeout(late), done());
        let soon = setTimeout(end, 300);
        const late = setTimeout(end, 3000);
        const watch = new MutationObserver(() => (clearTimeout(soon), (soon = setTimeout(end, 300))));
        watch.observe(document, { childList: true, subtree: true, characterData: true });
      }),
  );

// The agent's face blinks now and then, with reduced motion too: that has a
// test of its own, and here no two pictures would be the same.
const EYES = "[data-p=el], [data-p=er] { visibility: hidden }";

/** Opens a page and waits until it says what it has to say. An empty page or the wrong one has no problems, so it is an error. */
export async function visit(page: Page, place: Place) {
  await page.addInitScript(helpers);
  // The tone follows the device, so a test can change it in place.
  await page.addInitScript(() => localStorage.setItem("cell.look", JSON.stringify({ mode: "system" })));
  await page.emulateMedia({ colorScheme: "dark" });
  if (place.html) await page.route("**" + place.path, (r) => r.fulfill({ contentType: "text/html", body: place.html }));
  await page.goto(place.path);
  await page.waitForFunction(() => document.querySelector("main h1:not([aria-busy=true])") && !document.querySelector("main [data-waiting]"), null, { timeout: 30_000 });
  const says = await page.locator("main h1").first().innerText();
  if (/^(Nothing lives here|This page is for|I could not open)/.test(says)) throw new Error(`${place.path} says "${says}": the place moved, see a11y/places.ts`);
  await page.addStyleTag({ content: EYES });
  await calm(page);
}

/** axe on the whole page or on what opened over it, in the tone the page has now. */
export async function checker(page: Page, found: Found, scope: string | undefined, tone: string, onlyColors: boolean) {
  const axe = new AxeBuilder({ page });
  if (scope) axe.include(scope);
  // What differs between the tones is color alone.
  if (onlyColors) axe.withRules(["color-contrast", "link-in-text-block"]);
  else axe.withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22a", "wcag22aa"]);
  const { violations, incomplete } = await axe.analyze();
  for (const v of violations)
    for (const n of v.nodes) {
      const selector = String(n.target[0]), color = v.id === "color-contrast";
      if (color && (await page.locator(selector).first().evaluate((e, logo) => !!e.closest(logo), LOGO))) continue;
      const at = await where(page, selector);
      found.add(v.id, color ? { ...at, name: `${tone}: ${at.name}` } : at, { serious: MILD[v.id] ?? v.impact ?? "serious", problem: AXE[v.id] ?? v.help, fix: color ? pale(n.any[0]?.data?.contrastRatio, n.any[0]?.data?.expectedContrastRatio) : `${n.any[0]?.message ?? n.all[0]?.message ?? n.none[0]?.message ?? v.help}. ${v.helpUrl.split("?")[0]}` });
    }
  await contrast(page, found, tone, incomplete.filter((v) => v.id === "color-contrast").flatMap((v) => v.nodes.map((n) => String(n.target[0]))));
}
const pale = (is?: number, needs?: number | string) => `Contrast is ${is ?? "too low"}, ${String(needs ?? 4.5).replace(":1", "")} is needed: a stronger ink (1.4.3).`;
const where = (page: Page, selector: string) =>
  page.evaluate((s): At => {
    const el = document.querySelector(s);
    return el ? { name: window.a11y.name(el), example: window.a11y.example(el), frame: window.a11y.inFrame(el) } : { name: s.replace(/\.svelte-\w+/g, ""), example: "", frame: false };
  }, selector);

const INK = "*, *::before, *::after, *::placeholder { color: transparent !important; -webkit-text-fill-color: transparent !important; text-shadow: none !important } svg text, svg tspan { fill: transparent !important; stroke: none !important } [data-painted] { background: none !important }";
/** The ink of words painted with a gradient, as a box where the words are. */
const PAINT = "[data-painted] { background-clip: border-box !important; -webkit-background-clip: border-box !important }";
/** Pictures of the page without its words. */
async function wordless<T>(page: Page, then: () => Promise<T>) {
  const style = await page.addStyleTag({ content: INK });
  try {
    return await then();
  } finally {
    await style.evaluate((e) => (e as Element).remove());
  }
}

/**
 * Light lies behind nearly every text of the console, and there axe gives up
 * on contrast. So those are measured: the text's ink against the pixels
 * behind it, half of them at least.
 */
async function contrast(page: Page, found: Found, tone: string, selectors: string[]) {
  const texts = await page.evaluate(({ selectors, LOGO }) => {
    const rects = (el: Element) => {
      const ranges = [...el.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.trim()).flatMap((n) => {
        const r = document.createRange();
        r.selectNodeContents(n);
        return [...r.getClientRects()];
      });
      if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) ranges.push(el.getBoundingClientRect());
      return ranges
        .filter((q) => q.width > 2 && q.height > 2 && q.top >= 0 && q.bottom <= innerHeight && q.left >= 0 && q.right <= innerWidth)
        .filter((q) => {
          const hit = document.elementFromPoint(q.left + q.width / 2, q.top + q.height / 2);
          return hit && (el.contains(hit) || hit.contains(el));
        })
        .map((q) => [q.left, q.top, q.width, q.height] as const);
    };
    return selectors.flatMap((s) => {
      const el = document.querySelector(s);
      if (!el || el.closest(LOGO)) return [];
      const empty = (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) && !el.value;
      const cs = getComputedStyle(el, empty ? "::placeholder" : undefined), size = parseFloat(cs.fontSize);
      let opacity = 1;
      for (let e: Element | null = el; e; e = e.parentElement) opacity *= Number(getComputedStyle(e).opacity);
      const painted = getComputedStyle(el).backgroundClip === "text"; // its ink is a gradient
      el.toggleAttribute("data-painted", painted);
      return [{ painted, ink: el instanceof SVGElement ? cs.fill : cs.webkitTextFillColor, opacity, needs: size >= 24 || (size >= 18.66 && Number(cs.fontWeight) >= 700) ? 3 : 4.5, rects: rects(el), at: { name: window.a11y.name(el), example: window.a11y.example(el), frame: window.a11y.inFrame(el) } }];
    });
  }, { selectors, LOGO });
  for (const t of texts) if (!t.rects.length) found.lost(t.at);
  const seen = texts.filter((t) => t.rects.length);
  if (!seen.length) return;
  const shoot = async () => (await page.screenshot({ scale: "css" })).toString("base64");
  const png = await wordless(page, shoot);
  let paint = "";
  if (seen.some((t) => t.painted)) {
    const style = await page.addStyleTag({ content: PAINT });
    paint = await shoot();
    await style.evaluate((e) => (e as Element).remove());
  }
  await page.evaluate(() => document.querySelectorAll("[data-painted]").forEach((e) => e.removeAttribute("data-painted")));
  const ratios = await page.evaluate(
    async ({ png, paint, seen }) => {
      const open = (b: string) => createImageBitmap(new Blob([Uint8Array.from(atob(b), (c) => c.charCodeAt(0))], { type: "image/png" }));
      const img = await open(png);
      const draw = (w: number, h: number) => new OffscreenCanvas(w, h).getContext("2d", { willReadFrequently: true })!;
      const shot = draw(img.width, img.height), inks = draw(img.width, img.height), drop = draw(1, 1);
      shot.drawImage(img, 0, 0);
      if (paint) inks.drawImage(await open(paint), 0, 0);
      const part = (v: number) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
      const light = (c: number[]) => 0.2126 * part(c[0]!) + 0.7152 * part(c[1]!) + 0.0722 * part(c[2]!);
      return seen.map((t) => {
        drop.clearRect(0, 0, 1, 1);
        drop.fillStyle = t.ink;
        drop.fillRect(0, 0, 1, 1);
        const ink = [...drop.getImageData(0, 0, 1, 1).data], alpha = t.painted ? 1 : (ink[3]! / 255) * t.opacity;
        const all = t.rects.flatMap(([x, y, w, h]) => {
          const cut = (of: typeof shot) => of.getImageData(Math.round(x), Math.round(y), Math.max(1, Math.round(w)), Math.max(1, Math.round(h))).data;
          const d = cut(shot), p = t.painted ? cut(inks) : undefined;
          return Array.from({ length: Math.ceil(d.length / 28) }, (_, i) => {
            const under = [d[i * 28]!, d[i * 28 + 1]!, d[i * 28 + 2]!];
            const a = light(under), b = light(under.map((u, j) => (p ? p[i * 28 + j]! : ink[j]!) * alpha + u * (1 - alpha)));
            return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
          });
        });
        return all.sort((a, b) => a - b)[all.length >> 1]!;
      });
    },
    { png, paint, seen },
  );
  // A pixel has 256 steps: what is this close to enough is enough.
  for (const [i, t] of seen.entries()) if (ratios[i]! < t.needs - 0.1) found.add("color-contrast", { ...t.at, name: `${tone}: ${t.at.name}` }, { serious: "serious", problem: AXE["color-contrast"]!, fix: pale(Number(ratios[i]!.toFixed(1)), t.needs) });
}

/** What looks like something to press but no key reaches, what only a mouse brings up, and pictures without words. */
export async function parts(page: Page, found: Found, scope: string | undefined, touch: boolean) {
  const all = await page.evaluate(
    ({ scope, touch }) => {
      const { name, example, inFrame, seen, FOCUS } = window.a11y as Window["a11y"] & { FOCUS: string };
      const root = document.querySelector(scope ?? "body")!, out: { rule: "mouse-only" | "hover-only" | "picture-words"; at: At }[] = [];
      const say = (rule: (typeof out)[number]["rule"], el: Element) => out.push({ rule, at: { name: name(el), example: example(el), frame: inFrame(el) } });
      const pointer = (e: Element | null) => !!e && getComputedStyle(e).cursor === "pointer";
      // Named by itself or by what it belongs to; the name of the sheet or the section around it says nothing of the picture.
      const NAMED = [":is([role=img], [role=group], [role=button], a, button, input, figure, canvas)"].flatMap((of) => [`${of}[aria-label]:not([aria-label=""])`, `${of}[aria-labelledby]`]).join();
      for (const el of root.querySelectorAll("*")) {
        if (pointer(el) && !pointer(el.parentElement) && seen(el) && !el.closest(`${FOCUS}, label, [disabled]`) && !el.querySelector(FOCUS)) say("mouse-only", el);
        if (touch && el.matches("a[href], button") && !inFrame(el) && !el.closest("[inert], [aria-hidden=true]") && el.getBoundingClientRect().width > 1 && el.checkVisibility({ visibilityProperty: true }) && !el.checkVisibility({ opacityProperty: true })) say("hover-only", el);
        if (el instanceof HTMLCanvasElement && seen(el) && !el.matches(NAMED)) {
          const box = el.parentElement!;
          const beside = [box, box.closest<HTMLElement>("a, button, [role=button]")];
          // A box that is marked as decoration whole, such as a line that joins two things (ds/viz/Thread), leaves the words to what it joins.
          if (box.matches("[aria-hidden=true]")) for (let e = box.parentElement, n = 0; e && n < 3; e = e.parentElement, n++) beside.push(e);
          if (!box.closest(NAMED) && !beside.some((e) => e && (e.innerText?.trim() || e.querySelector(NAMED)))) say("picture-words", el);
        }
      }
      return out;
    },
    { scope, touch },
  );
  for (const x of all) found.add(x.rule, x.at);
}

/**
 * Everything fits the width. The console clips what does not, so a scroll bar
 * never tells: each word and button is held against the boxes around it. Fine
 * is what is shortened with "..." on purpose, a row that scrolls such as tabs,
 * and what needs both directions (tables, code, drawings).
 */
export async function fits(page: Page, found: Found, scope: string | undefined, rule: "cut-off-narrow" | "cut-off-large") {
  await calm(page);
  const out = await page.evaluate((scope) => {
    const { name, example, inFrame, seen } = window.a11y, out = new Map<string, At>();
    const cut = (el: Element, r: DOMRect) => {
      for (let e: Element | null = el; e && e !== document.body && e.id !== "app"; e = e.parentElement) {
        const s = getComputedStyle(e), box = e.getBoundingClientRect();
        if (s.overflowX === "visible" || (r.right <= box.right + 2 && r.left >= box.left - 2)) continue;
        if (s.textOverflow === "ellipsis") return false;
        return !(/auto|scroll/.test(s.overflowX) && e.clientHeight <= 120);
      }
      return r.right > innerWidth + 2 || r.left < -2;
    };
    for (const el of document.querySelector(scope ?? "body")!.querySelectorAll("*")) {
      if (el.closest("[aria-hidden=true], [inert], .vh, table, pre, svg, [role=img]") || !seen(el)) continue;
      const words = [...el.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.trim()).flatMap((n) => {
        const r = document.createRange();
        r.selectNodeContents(n);
        return [...r.getClientRects()];
      });
      if (el.matches("button, a[href], input, select, textarea")) words.push(el.getBoundingClientRect());
      if (words.some((r) => r.width > 2 && cut(el, r))) out.set(name(el), { name: name(el), example: example(el), frame: inFrame(el) });
    }
    return [...out.values()];
  }, scope);
  for (const at of out) found.add(rule, at);
}

/** Two pictures of the page a moment apart are the same one. */
export async function still(page: Page, found: Found) {
  const boxes = await moving(page);
  // Data that came in between is no motion; what moves does it again.
  if (boxes.length && (await moving(page)).length) for (const at of await moving(page)) found.add("moves", at);
}
/** What changes by itself within a moment, words aside: an agent's words may go on. */
export const moving = (page: Page) =>
  wordless(page, async () => {
    const before = await page.screenshot({ scale: "css" });
    await page.waitForTimeout(600);
    const spots = await changed(page, before, await page.screenshot({ scale: "css" }), 8);
    return page.evaluate((spots) => {
      const { name, example, inFrame } = window.a11y, out = new Map<string, At>();
      for (const [x, y] of spots) {
        const el = document.elementFromPoint(x, y);
        if (el) out.set(name(el), { name: name(el), example: example(el), frame: inFrame(el) });
      }
      return [...out.values()];
    }, spots);
  });

/**
 * Where two pictures of the same size differ, looking at every step-th pixel.
 * The browser draws an edge a shade differently now and then: that is none.
 */
async function changed(page: Page, a: Buffer, b: Buffer, step = 1): Promise<[number, number][]> {
  if (a.equals(b)) return [];
  return page.evaluate(
    async ({ shots, step }) => {
      const [a, b] = await Promise.all(
        shots.map(async (png) => {
          const img = await createImageBitmap(new Blob([Uint8Array.from(atob(png), (c) => c.charCodeAt(0))], { type: "image/png" }));
          const g = new OffscreenCanvas(img.width, img.height).getContext("2d", { willReadFrequently: true })!;
          g.drawImage(img, 0, 0);
          return g.getImageData(0, 0, img.width, img.height);
        }),
      );
      const out: [number, number][] = [];
      for (let y = step >> 1; y < a!.height; y += step)
        for (let x = step >> 1; x < a!.width; x += step) {
          const i = (y * a!.width + x) * 4;
          if ([0, 1, 2].some((k) => Math.abs(a!.data[i + k]! - b!.data[i + k]!) >= 24)) out.push([x, y]);
        }
      return out;
    },
    { shots: [a.toString("base64"), b.toString("base64")], step },
  );
}

/** Goes through the whole page with Tab: each stop is on the screen and shows that it has the keyboard, and none keeps it. */
export async function walk(page: Page, found: Found) {
  const MOST = 800;
  for (let i = 0; ; i++) {
    await page.keyboard.press("Tab");
    const stop = await page.evaluate(() => {
      const { walk: w, name, example, inFrame, seen } = window.a11y;
      const say = (el: Element): At => ({ name: name(el), example: example(el), frame: inFrame(el) });
      // How it looks, with what lies around and inside it: some show the focus on their frame.
      const look = (el: Element) => {
        const near = [el, ...[...el.querySelectorAll("*")].slice(0, 12)];
        for (let e = el.parentElement, n = 0; e && n < 3; e = e.parentElement, n++) near.push(e, ...(n ? [] : [...e.children].slice(0, 8)));
        return near
          .flatMap((e) => [undefined, "::before", "::after"].map((p) => getComputedStyle(e, p)))
          .map((s) => [s.outlineStyle, s.outlineWidth, s.outlineColor, s.boxShadow, s.borderColor, s.backgroundColor, s.backgroundImage, s.color, s.textDecorationLine, s.opacity, s.transform, s.scale, s.translate, s.filter, s.stroke, s.strokeWidth, s.fill, s.content].join())
          .join();
      };
      const on = document.activeElement;
      // In a field the caret shows where the keyboard is.
      if (w.on?.isConnected && w.on !== on && !w.on.matches("textarea, input:not([type=range], [type=checkbox], [type=radio], [type=file], [type=color])") && look(w.on) === w.look) w.same.push(w.on);
      if (!on || on === document.body) return { end: true };
      if (w.on === on) return { end: true, trapped: say(on) };
      if (w.been.has(on)) return { end: true, ...(on === [...w.been][0] ? {} : { trapped: say(on) }) };
      w.been.add(on);
      w.on = on;
      w.look = look(on);
      const r = on.getBoundingClientRect();
      // An input one does not see is drawn by something else beside it, which the comparison above looks at.
      if ((!seen(on) && !(on instanceof HTMLInputElement)) || r.right <= 0 || r.left >= innerWidth) return { hidden: say(on) };
      const hits = [[0.5, 0.5], [0.1, 0.2], [0.9, 0.2], [0.1, 0.8], [0.9, 0.8]].map(([x, y]) => document.elementFromPoint(r.left + r.width * x!, r.top + r.height * y!)).filter((h) => h !== null);
      const drawn = seen(on) ? on : on.parentElement!;
      if (hits.length && hits.every((h) => !drawn.contains(h) && !h.contains(on))) return { covered: say(on), box: { x: Math.max(0, r.left), y: Math.max(0, r.top), width: r.width, height: r.height } };
      return {};
    });
    if (stop.trapped) found.add("trapped", stop.trapped);
    if (stop.hidden) found.add("focus-hidden", stop.hidden);
    if (stop.covered) {
      // Something lies over it, but maybe nothing one sees: then painting it shows.
      const bare = await page.screenshot({ clip: stop.box });
      const paint = await page.addStyleTag({ content: ":focus { background: red !important; outline: 4px solid red !important; outline-offset: -4px !important }" });
      const painted = await page.screenshot({ clip: stop.box });
      await paint.evaluate((e) => (e as Element).remove());
      if (!(await changed(page, bare, painted)).length) found.add("focus-covered", stop.covered);
    }
    if (stop.end) break;
    if (i > MOST) throw new Error(`the page has more than ${MOST} stops for the Tab key`);
  }
  // Styles say it looks the same with and without the keyboard; the pixels decide.
  const same = await page.evaluateHandle(() => window.a11y.walk.same);
  for (const handle of (await same.getProperties()).values()) {
    const el = handle.asElement();
    if (!el) continue;
    const at = await el.evaluate((e, focus): At & { box?: { x: number; y: number; width: number; height: number } } => {
      (e as HTMLElement).focus({ focusVisible: focus } as FocusOptions);
      const r = e.getBoundingClientRect(), x = Math.max(0, r.left - 8), y = Math.max(0, r.top - 8);
      const box = { x, y, width: Math.min(innerWidth, r.right + 8) - x, height: Math.min(innerHeight, r.bottom + 8) - y };
      return { name: window.a11y.name(e), example: window.a11y.example(e), frame: window.a11y.inFrame(e), box: box.width > 1 && box.height > 1 ? box : undefined };
    }, true);
    if (!at.box) continue;
    const on = await page.screenshot({ clip: at.box });
    await el.evaluate((e) => (e as HTMLElement).blur());
    if (!(await changed(page, on, await page.screenshot({ clip: at.box }))).length) found.add("focus-unseen", at);
  }
}
