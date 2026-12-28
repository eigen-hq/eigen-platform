// The page's address, and links that change it without loading the page anew.
// Whether there is a page of ours before and after it; a browser that cannot tell: maybe.
const steps = () => (window as { navigation?: { canGoBack: boolean; canGoForward: boolean } }).navigation;
const here = () => ({
  path: location.pathname,
  open: new URLSearchParams(location.search).get("open"),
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

/** The address of this page with one thing of its list open, or none. */
export const opened = (id?: string) => (id ? `${at.path}?open=${encodeURIComponent(id)}` : at.path);

/** The address of this page with the settings beside it, in the place of what was open. */
export const settingsAt = (tab: string) => `${at.path}?settings=${tab}`;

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
