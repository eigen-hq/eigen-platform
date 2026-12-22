// What was tried again a moment ago: a view drops its failure before a new
// try, so the next one asks here whether it is the same as before.
const at = new Map<string, number>();
const LATELY = 2 * 60_000;

export const lately = {
  tried(key: string) {
    at.set(key, Date.now());
  },
  stuck: (key: string) => Date.now() - (at.get(key) ?? 0) < LATELY,
};
