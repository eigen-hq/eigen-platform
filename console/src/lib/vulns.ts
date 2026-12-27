// Known holes in the apps' images (E-606), in numbers and words: what the
// nightly scan found, and the one thing that removes them. A hole nobody can
// fix yet is a fact, not an alarm; only an update that waits for a person is
// something to do.
import type { components } from "./api/schema";
import { plural } from "./text.ts";

type S = components["schemas"];
export type Check = S["VulnCheck"];
export type Counts = S["VulnCounts"];
export type Vuln = S["Vulnerability"];
export type ScanApp = S["Vulnerabilities"]["apps"][number];

const SEVERITIES = ["critical", "high", "medium", "low", "unknown"] as const;
export type Sev = (typeof SEVERITIES)[number];

export const count = (c: Counts | undefined, s: Sev) => c?.[s] ?? 0;
export const total = (c: Counts | undefined) => SEVERITIES.reduce((t, s) => t + count(c, s), 0);
/** Critical and high: the ones that matter. */
export const serious = (c: Counts | undefined) => count(c, "critical") + count(c, "high");

/** What there is to do about an app's holes: update (it waits for a person), window (it comes by itself), wait (no version carries the fix yet) or none. */
export type Act = "update" | "window" | "wait" | "none";

export type Said = { act: Act; tone: "ok" | "warn"; title: string; text: string };

/** One app's holes in words, from its last scan. */
export function holesSaid(check: Check | undefined, takesUpdates: boolean, title: string): Said {
  if (!check) return { act: "none", tone: "ok", title: "Not scanned yet", text: `I scan what ${title} runs within minutes of it running.` };
  const fix = serious(check.fixable);
  const all = serious(check.counts);
  const unread = (check.images ?? []).filter((i) => i.unread).length;
  if (blind(check)) return { act: "none", tone: "ok", title: "Could not be scanned", text: "" };
  if (fix && check.update && !takesUpdates)
    return { act: "update", tone: "warn", title: `${plural(fix, "serious vulnerability", "serious vulnerabilities")} with a fix`, text: `Version ${check.update} waits for your approval. It may carry the fixes; it backs up first and goes back by itself if it fails.` };
  if (fix && check.update) return { act: "window", tone: "ok", title: `${plural(fix, "serious vulnerability", "serious vulnerabilities")} with a fix`, text: `Version ${check.update} comes in the update window by itself. The next scan shows whether they are gone.` };
  if (fix) return { act: "wait", tone: "ok", title: `${plural(fix, "serious vulnerability", "serious vulnerabilities")}, fix not shipped yet`, text: `A newer package fixes ${fix === 1 ? "it" : "them"}, but no version of ${title} carries it yet. I scan again every night.` };
  if (all) return { act: "none", tone: "ok", title: `${plural(all, "serious vulnerability", "serious vulnerabilities")}, no fix yet`, text: "Nobody has published a fix. I scan again every night." };
  if (unread) return { act: "none", tone: "ok", title: `${plural(unread, "image")} not scanned`, text: total(check.counts) ? `The others have ${plural(total(check.counts), "minor vulnerability", "minor vulnerabilities")}, none critical or high.` : "The others have no known vulnerability." };
  return { act: "none", tone: "ok", title: "No serious vulnerabilities known", text: total(check.counts) ? `${plural(total(check.counts), "minor one")} known, none critical or high.` : "Nothing known at all." };
}

/** Whether none of the app's images could be scanned. */
export const blind = (c: Check | undefined) => !!c?.images?.length && c.images.every((i) => i.unread);

/** The apps to act on first: an update that waits for a person, then the most serious. */
export const ACT_ORDER: Record<Act, number> = { update: 0, window: 1, wait: 2, none: 3 };

/** How serious a hole is, in words. */
export const SEVERITY: Record<Sev, string> = { critical: "critical", high: "high", medium: "medium", low: "low", unknown: "unknown" };

/** "2 critical, 70 high". */
export function countsSaid(c: Counts | undefined, from: Sev[] = ["critical", "high"]): string {
  const parts = from.filter((s) => count(c, s)).map((s) => `${count(c, s).toLocaleString("en")} ${SEVERITY[s]}`);
  return parts.length ? parts.join(", ") : "none";
}

/** An image's name without its registry and digest: "nextcloud:34.0.6-apache". */
export const imageName = (ref: string) => (ref.split("@")[0] ?? ref).replace(/^(docker\.io\/)?(library\/)?/, "").replace(/^[^/]+\.[^/]+\//, "");
