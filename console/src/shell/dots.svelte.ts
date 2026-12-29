// Where something waits, on every level (E-552): a page marks its tab warn
// while the agent works there, wait when it needs the person and bad only
// when something is down or under attack; the tab shows the dot and the
// sidebar shows the worst of an area's tabs.
export type Dot = "warn" | "wait" | "bad" | undefined;
const marks = $state<Record<string, Dot>>({});

export const dots = {
  get(href: string): Dot {
    return marks[href];
  },
  set(href: string, d: Dot) {
    marks[href] = d;
  },
  /** The worst mark of the given places. */
  worst(hrefs: string[]): Dot {
    const ds = hrefs.map((h) => marks[h]);
    return ds.includes("bad") ? "bad" : ds.includes("wait") ? "wait" : ds.includes("warn") ? "warn" : undefined;
  },
};
