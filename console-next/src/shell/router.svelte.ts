// The page's address, and links that change it without loading the page anew.
let path = $state(location.pathname);
addEventListener("popstate", () => (path = location.pathname));

export const router = {
  get path() {
    return path;
  },
};

/** For a link's click: a plain press stays in the page, any other (a new tab) is the browser's. */
export function follow(e: MouseEvent & { currentTarget: EventTarget & HTMLAnchorElement }) {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  const to = e.currentTarget.pathname;
  if (to !== path) history.pushState(null, "", to);
  path = to;
}
