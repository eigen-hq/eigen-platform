// Where something waits, on every level (E-552): a page marks its tab warn
// while the agent works there, wait when it needs the person and bad only
// when something is down or under attack; the tab shows the dot. The
// sidebar's own come from App.svelte, the same on every page.
export type Dot = "warn" | "wait" | "bad" | undefined;
const marks = $state<Record<string, Dot>>({});

export const dots = {
  get(href: string): Dot {
    return marks[href];
  },
  set(href: string, d: Dot) {
    marks[href] = d;
  },
};
