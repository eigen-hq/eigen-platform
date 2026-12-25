// What an app is for, in German (src/lib/apps.ts): a job keeps its capital
// letter in the middle of a line, as in "Kalender, Kontakte und mehr".
import type { components } from "../../../src/lib/api/schema";
export * from "../../../src/lib/apps.ts";

export function purposeName(jobs: components["schemas"]["AppJob"][] | undefined, usedFor?: string): string {
  if (usedFor) return usedFor;
  const [first = "", next, ...more] = (jobs ?? []).map((j) => j.title);
  return next ? `${first}, ${next}${more.length ? " und mehr" : ""}` : first;
}
