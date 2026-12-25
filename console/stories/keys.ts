// The stories told without a mouse and without looking (make stories KEYS=1,
// and D4): every click is a way there with Tab and the arrows, and a press.
// A story fails where that way does not lead, where the keyboard falls back
// to the top of the page after a press, and where a press says nothing to
// who only listens. So each story proves it for its own way; there are no
// tests of their own for it.
import { expect, type Browser, type Locator } from "@playwright/test";

/** Stops from one end of a page to the other; more is no way. */
const FAR = 250;

type Ears = { goal?: HTMLElement; said: number; mark: (el: Element) => void; at: () => string; reads: () => string; here?: true };

/** What the page keeps for it: what is to be pressed, and how much was said. */
function listen() {
  if ((window as { ears?: Ears }).ears) return;
  const LIVE = "[role=status], [role=alert], [role=log], [aria-live=polite], [aria-live=assertive]";
  const ears: Ears = {
    said: 0,
    mark: (el) => (ears.goal = (el.closest<HTMLElement>("a[href], button, input, select, textarea, summary, [tabindex]:not([tabindex='-1']), [role=option], [role^=menuitem]") ?? el.closest("label")?.control ?? el) as HTMLElement),
    /** Where the keyboard is, as seen from what it looks for. */
    at() {
      const goal = ears.goal!, on = document.activeElement as HTMLInputElement | null;
      if (on === goal || (on && document.getElementById(on.getAttribute("aria-activedescendant") ?? "") === goal)) return "there";
      const group = "[role=radiogroup], [role=tablist], [role=menu], [role=listbox]", its = goal.closest(group);
      if (!on || on === document.body) return "nowhere";
      // One stop for Tab; the arrows lead on.
      if ((goal as HTMLInputElement).type === "radio" && on.type === "radio" && on.name === (goal as HTMLInputElement).name) return "beside";
      if (its && (its.contains(on) || its.id === on.getAttribute("aria-controls"))) return "beside";
      return goal.compareDocumentPosition(on) & Node.DOCUMENT_POSITION_FOLLOWING ? "behind" : "before";
    },
    /** What a screen reader has to say about the place where the keyboard is. */
    reads() {
      const on = document.activeElement;
      if (!on || on === document.body) return "";
      const states = ["aria-label", "aria-expanded", "aria-pressed", "aria-checked", "aria-selected", "aria-current", "aria-invalid"].map((a) => on.getAttribute(a) ?? "");
      return [on.tagName, ...states, (on as HTMLInputElement).value ?? "", (on as HTMLInputElement).checked ?? "", on.matches("summary") && (on.parentElement as HTMLDetailsElement).open, on.textContent!.trim().slice(0, 200)].join("|");
    },
  };
  (window as unknown as { ears: Ears }).ears = ears;
  new MutationObserver((all) => {
    for (const { target, addedNodes, type } of all) {
      const at = target instanceof Element ? target : target.parentElement;
      if ((type === "characterData" || addedNodes.length) && at?.closest(LIVE)?.textContent?.trim()) ears.said++;
    }
  }).observe(document, { subtree: true, childList: true, characterData: true });
}
declare const ears: Ears;

/** With Tab and the arrows to what is to be pressed or filled in. */
async function go(target: Locator) {
  const page = target.page();
  // What is switched off is no stop.
  await expect(target).toBeEnabled();
  await page.evaluate(listen);
  await target.evaluate((el) => ears.mark(el));
  for (let step = 0; step < FAR; step++) {
    const at = await page.evaluate(() => ears.at());
    if (at === "there") return;
    await page.keyboard.press(at === "beside" ? "ArrowDown" : at === "behind" ? "Shift+Tab" : "Tab");
  }
  throw new Error(`the keyboard does not get to ${target}`);
}

/** A press there, and what comes of it for someone who only listens. */
async function press(target: Locator) {
  const page = target.page();
  await go(target);
  const kind = await page.evaluate(() => ((ears.here = true), document.activeElement!.getAttribute("type") ?? ""));
  const before = await page.evaluate(() => [ears.said, ears.reads()] as const), pages = page.context().pages().length;
  // The arrows have picked it already.
  if (kind !== "radio") await page.keyboard.press(kind === "checkbox" ? "Space" : "Enter");
  await expect
    .poll(
      async () => {
        const now = await page.evaluate(() => ears.here && ([ears.said, ears.reads()] as const)).catch(() => undefined);
        // Another page is read out by the browser itself.
        if (!now || page.context().pages().length > pages || kind === "radio") return "heard";
        return !now[1] ? "the keyboard is lost" : now[0] > before[0] || now[1] !== before[1] ? "heard" : "nothing is said";
      },
      { message: `after a press on ${target}`, timeout: 8000 },
    )
    .toBe("heard");
}

let shut = false;
/** From here on every page of these tests is used without a mouse. */
export async function byKeys(browser: Browser) {
  if (shut) return;
  shut = true;
  const page = await browser.newPage();
  const hands = Object.getPrototypeOf(page.locator("body")) as Locator;
  await page.close();
  const { fill, pressSequentially } = hands;
  hands.click = function () {
    return press(this);
  };
  hands.fill = async function (text, how) {
    await go(this);
    await fill.call(this, text, how);
  };
  hands.pressSequentially = async function (text, how) {
    await go(this);
    await pressSequentially.call(this, text, how);
  };
}

/** Slides a lock to its other end. Without a mouse it is pressed, and pressed again. */
export async function slide(lock: Locator) {
  const page = lock.page();
  if (shut) {
    await lock.click();
    await page.locator(":focus").click();
    return;
  }
  await lock.hover();
  await page.mouse.down();
  await page.mouse.move(page.viewportSize()!.width, (await lock.boundingBox())!.y, { steps: 5 });
  await page.mouse.up();
}
