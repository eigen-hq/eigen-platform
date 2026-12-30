// What to do at another company's site (E-1880), opened from wherever it comes
// up: a missing record, a closed port, a failure. It stands over the page.
import type { StepName } from "../lib/elsewhere";

let now = $state<{ step: StepName; name?: string; server?: string } | null>(null);

export const provider = {
  get now() {
    return now;
  },
  /** server: another one than this, such as the new one of a move. */
  open(step: StepName, name?: string, server?: string) {
    now = { step, name, server };
  },
  close() {
    now = null;
  },
};
