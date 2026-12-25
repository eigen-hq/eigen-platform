// Opening a page (E-584): it shows what it last knew at once and asks again
// behind it; what it will need is asked as soon as a person points at it.
import { api, recalled, type Api } from "./api/client";
import { changed, needs, opens, pages } from "./api/memory";
import { coalesce } from "@cell/ui/newest";

// The loads of what is open: the page, and a sheet over it.
const shown = new Set<() => unknown>();

/** Something was done that no click on the page did, such as by an agent asked there: it shows at once, not with the page's next look. */
export function lookAgain() {
  changed();
  for (const run of shown) void run();
}

/**
 * coalesce for a page's own load: the first run takes what is kept in
 * memory, and asks the API right after when any of it was old. load reads
 * with the client it is given.
 */
export function visit(load: (from: Api) => Promise<void>) {
  let first = true;
  const page = coalesce(async () => {
    if (!first) return load(api);
    first = false;
    opens(location.pathname);
    const known = recalled();
    await load(known.first);
    if (known.old()) await load(known.then);
  });
  shown.add(page.run);
  return {
    run: page.run,
    stop() {
      shown.delete(page.run);
      page.stop();
    },
  };
}

// One after another, so the cell does not answer ten pages at once.
let queue = Promise.resolve();
const ask = (url: string) => api.GET(url.slice(location.origin.length) as "/v0/apps").catch(() => {}); // the page itself says what fails
/** Reads what a page needs before it opens. */
export const ready = (path: string) => needs(path).forEach(ask);

/** While nothing else happens, reads what the pages this person uses will need. */
export function warm() {
  for (const p of pages()) queue = queue.then(async () => {
    // DNS asks name servers outside the cell: only when someone points at its page.
    for (const url of needs(p)) if (!url.endsWith("/v0/dns")) await ask(url);
  });
}
