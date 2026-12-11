// What the company's apps are for (E-464) in words: who says so, how many
// use them, what to do about two apps for one job.
import type { components } from "./api/schema";
import { andList } from "./deploy.ts";
import { plural } from "./text.ts";
import { ago } from "./time.ts";

type S = components["schemas"];
export type CapabilityMap = S["CapabilityMap"];
export type Capability = CapabilityMap["capabilities"][number];
export type Mapped = S["MappedApp"];
export type Overlap = S["CapabilityOverlap"];
export type Purpose = S["AppPurpose"];
export type Job = S["AppJob"];

/** Who says what an app is for. */
export function basis(p: Pick<Purpose, "basis" | "by" | "at" | "capabilities">): string {
  switch (p.basis) {
    case "catalog":
      return "From the catalog, set by us";
    case "source":
      return "Read in its source by the packer";
    case "docs":
      return "Judged by its docs and labels: an image shows no source";
    case "person":
      return `${p.by ?? "An admin"} said so${p.at ? ` ${ago(p.at)}` : ""}`;
    default:
      return "Nobody has said what it is for";
  }
}

/** How many of those who may open an app signed in to it, or why nobody knows. */
export function used(u: Mapped["use"]): string {
  if (u.signedIn === undefined) return `How many use it is not known: ${u.unknown ?? "the platform has no number"}.`;
  if (u.mayOpen === undefined) return `${plural(u.signedIn, "person", "people")} used it in 30 days`;
  return `${u.signedIn} of ${plural(u.mayOpen, "person", "people")} used it in 30 days`;
}

/** The dots of used(): one per person, or per a few of them in a large company. */
export function dots(u: Mapped["use"], most = 24): { on: number; all: number; each: number } {
  const all = Math.max(u.mayOpen ?? 0, u.signedIn ?? 0);
  const each = Math.max(1, Math.ceil(all / most));
  return { on: Math.ceil((u.signedIn ?? 0) / each), all: Math.ceil(all / each), each };
}

export const advice: Record<Overlap["others"][number]["advice"], { label: string; tone: "warn" | "neutral" }> = {
  remove: { label: "Can go", tone: "warn" },
  merge: { label: "Move it over, then remove", tone: "warn" },
  agree: { label: "Both stay, one for this job", tone: "neutral" },
};

/** What to ask Ops about the other app of an overlap, with the map's facts. */
export function question(o: Overlap, other: Overlap["others"][number], apps: Mapped[], title: (app: string) => string, jobTitle: (id: string) => string): string {
  const jobs = andList(o.capabilities.map(jobTitle));
  const [keep, it] = [title(o.keep), title(other.app)];
  const use = apps.find((a) => a.app === other.app)?.use;
  const facts = [...other.why, use ? `${used(use).replace(/\.$/, "")}.` : ""].join(" ").trim();
  if (other.advice === "agree") return `${it} and ${keep} are both here for ${jobs}. ${facts} Which of them should we use for that, and what would we set in ${it} so people do not do it there?`;
  return `${it} and ${keep} are both here for ${jobs}. ${facts} What is in ${it}, how would it move to ${keep}, and who must know before ${it} is removed? Change nothing yet.`;
}

/** Apps that already do one of these jobs, most shared jobs first. */
export function alreadyHere<A extends { name: string; purpose?: Purpose }>(apps: A[], ids: string[], except = ""): { app: A; jobs: Job[] }[] {
  return apps
    .filter((a) => a.name !== except)
    .map((app) => ({ app, jobs: (app.purpose?.capabilities ?? []).filter((j) => ids.includes(j.capability)) }))
    .filter((x) => x.jobs.length)
    .sort((x, y) => y.jobs.length - x.jobs.length);
}
