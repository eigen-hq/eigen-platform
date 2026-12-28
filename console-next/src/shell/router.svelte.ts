// The page's address, and links that change it without loading the page anew.
import { placeOf, START } from "./places";

// Whether there is a page of ours before and after it; a browser that cannot tell: maybe.
const steps = () => (window as { navigation?: { canGoBack: boolean; canGoForward: boolean } }).navigation;
const here = () => ({
  // The root is the first place, so whoever opens the console is there at once.
  path: location.pathname === "/" ? START : location.pathname,
  open: new URLSearchParams(location.search).get("open"),
  view: new URLSearchParams(location.search).get("view"),
  settings: new URLSearchParams(location.search).get("settings"),
  back: steps()?.canGoBack ?? true,
  forward: steps()?.canGoForward ?? true,
});
let at = $state.raw(here());
addEventListener("popstate", () => (at = here()));

export const router = {
  get path() {
    return at.path;
  },
  /** What of the page's list stands open beside it. */
  get open() {
    return at.open;
  },
  /** Which side of it one looks at, by its tab. */
  get view() {
    return at.view;
  },
  /** Which of the settings stand open beside the page. */
  get settings() {
    return at.settings;
  },
  get back() {
    return at.back;
  },
  get forward() {
    return at.forward;
  },
};

/** What stands open, as an address says it. */
const asked = (id: string, view?: string | null) => `open=${encodeURIComponent(id)}${view ? `&view=${view}` : ""}`;
/** The address of this page with one thing of its list open, from one of its sides. */
export const opened = (id: string, view?: string | null) => `${at.path}?${asked(id, view)}`;
/** What stays when what lies over the page goes: a thing with a page of its own beside the list. */
const stays = () => (at.open && placeOf(at.path)?.column ? asked(at.open, at.view) : "");
/** The address of this page with nothing over it. */
export const closed = () => [at.path, stays()].filter(Boolean).join("?");

/** The address of this page with the settings over it. */
export const settingsAt = (tab: string) => `${at.path}?${[stays(), `settings=${tab}`].filter(Boolean).join("&")}`;

export function go(to: string) {
  if (to !== location.pathname + location.search) history.pushState(null, "", to);
  at = here();
}

/** For a link's click: a plain press stays in the page, any other (a new tab) is the browser's. */
export function follow(e: MouseEvent & { currentTarget: EventTarget & HTMLAnchorElement }) {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  go(e.currentTarget.pathname + e.currentTarget.search);
}
