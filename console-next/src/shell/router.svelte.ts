// The page's address, and links that change it without loading the page anew.
const here = () => ({ path: location.pathname, open: new URLSearchParams(location.search).get("open") });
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
};

/** The address of this page with one thing of its list open, or none. */
export const opened = (id?: string) => (id ? `${at.path}?open=${encodeURIComponent(id)}` : at.path);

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
