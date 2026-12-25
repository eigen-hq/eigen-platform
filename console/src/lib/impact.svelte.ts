// What an action did to the figures of an app or a machine (E-311), without
// a look: the means over 1 hour, 1 day and 1 week before it started and
// after it ended, as the API computed them.
import { api, must } from "./api/client";
import type { components } from "./api/schema";
import { cores, mb } from "./container";
import { percent, rate, seconds } from "./usage";
import { decimal } from "./text";

type Answer = components["schemas"]["ActionImpact"];
type Figures = components["schemas"]["ImpactFigures"];
type Key = keyof Figures;

const rows: { key: Key; label: string; format: (v: number) => string }[] = [
  { key: "cpu", label: "Processor", format: (v) => `${cores(v)} cores` },
  { key: "memory", label: "Memory", format: mb },
  { key: "available", label: "Reached", format: percent },
  { key: "responseTime", label: "Response time", format: seconds },
  { key: "errors", label: "Errors", format: (v) => `${rate(v * 60)}/min` },
];
export const SPAN = {
  "1h": { name: "1 hour", length: 3600 },
  "1d": { name: "1 day", length: 86400 },
  "1w": { name: "1 week", length: 604800 },
} as const;

/** The change from before to after, as people compare: availability in
 * points, the rest relative; "" when it stayed the same or one is missing. */
export function moved(key: Key, before?: number, after?: number): string {
  if (before === undefined || after === undefined) return "";
  const signed = (d: number, least: number, digits: number, unit: string) => (Math.abs(d) < least ? "" : `${d > 0 ? "+" : "−"}${decimal(Math.abs(d), digits, true)}${unit}`);
  if (key === "available") {
    const by = signed((after - before) * 100, 0.05, 1, "");
    return by && `${by} pt`;
  }
  if (before === 0) return after === 0 ? "" : "new";
  return signed(((after - before) / before) * 100, 0.5, 0, "%");
}

/** A length of time in its largest unit. */
export const lasting = (s: number) => (s >= 86400 ? `${Math.round(s / 86400)} d` : s >= 3600 ? `${Math.round(s / 3600)} h` : `${Math.round(s / 60)} min`);

/** One action's impact on one target, read again every minute while its
 * windows after still fill: an action that runs, or one that ended less than
 * a week ago. */
export class Impact {
  #got = $state<{ answer?: Answer; failed?: unknown } | null>(null);
  #tries = $state(0);
  #target: () => string;

  constructor(id: () => string, target: () => string) {
    this.#target = target;
    $effect(() => {
      const want = id();
      void this.#tries;
      let gone = false;
      this.#got = null;
      const read = () =>
        api
          .GET("/v0/actions/{id}/impact", { params: { path: { id: want } } })
          .then((r) => must(r))
          .then(
            (answer) => !gone && (this.#got = { answer }),
            (e: unknown) => !gone && (this.#got = { failed: e }),
          );
      read();
      const filling = (a: Answer) => !a.action.endedAt || a.targets.some((t) => t.windows.some((w) => w.measured < SPAN["1w"].length));
      const t = setInterval(() => this.#got?.answer && filling(this.#got.answer) && read(), 60000);
      return () => {
        gone = true;
        clearInterval(t);
      };
    });
  }

  failed = $derived.by(() => this.#got?.failed);
  /** The answer is there, whether or not it has figures of the target. */
  read = $derived.by(() => !!this.#got?.answer);
  action = $derived.by(() => this.#got?.answer?.action);
  windows = $derived.by(() => this.#got?.answer?.targets.find((t) => t.target === this.#target())?.windows);
  /** The figures at least one window has. */
  rows = $derived.by(() => rows.filter((r) => this.windows?.some((w) => w.before[r.key] !== undefined || w.after[r.key] !== undefined)));
  /** The other actions on the target in the week before and after. */
  others = $derived.by(() => this.windows?.at(-1)?.others ?? []);
  again = () => this.#tries++;
  /** Where another action falls against this one. */
  offset = (iso: string) => {
    if (!this.action) return "";
    const d = (Date.parse(iso) - Date.parse(this.action.startedAt)) / 1000;
    return `${lasting(Math.abs(d))} ${d < 0 ? "before" : "after"}`;
  };
}
