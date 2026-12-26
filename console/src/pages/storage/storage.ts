// Storage in plain words (E-552): how full, how long it lasts at the pace
// the platform measured, and what takes room. Pure.
import type { components } from "../../lib/api/schema";
import { daysLeft, lasts, roomOf, sizeOf as big } from "../../lib/room.ts";
import { machineName, plural } from "../../lib/text.ts";
import { diskSay, fitsFor } from "./machines.ts";

type S = components["schemas"];
type App = S["App"];

/** `images` of `used` go by themselves: old program versions, so the days leave them out. `growth` is NaN where only the machines' history tells. */
export type Fill = { pct: number; used: number; images: number; size: number; growth: number; days: number };

/** How full the cell's disks are: the platform's own sum where it has one, else the machines' history. */
export function fillOf(cap: S["Capacity"] | undefined, history: { used: number; size: number }[]): Fill | null {
  const d = cap?.disk ?? (history.length ? { ...history.at(-1)!, images: 0, growth: NaN } : undefined);
  if (!d || !d.size) return null;
  return { pct: Math.round((100 * d.used) / d.size), used: d.used, images: d.images, size: d.size, growth: d.growth, days: daysLeft(d.size, d.used - d.images, d.growth) };
}

/** Short of room: full within two weeks at this pace, or 85 % used. */
export const tight = (f: Fill | null) => !!f && (f.days < 14 || f.pct >= 85);

export type Head = { title: string; sub: string; dot: "" | "warn" | "bad"; acting: boolean };

/** What removed apps left and a backup still holds, where it is enough to end the shortage: the way that costs nothing comes first (E-1330). */
export type Clean = { apps: string[]; bytes: number; days: number; backup: string };
export function cleaning(f: Fill | null, use: S["Storage"] | undefined): Clean | null {
  const safe = (use?.leftovers ?? []).filter((l) => l.backup && l.size > 0), bytes = sum(safe, (l) => l.size);
  if (!f || !bytes || !tight(f)) return null;
  const used = f.used - bytes, after = { ...f, used, pct: Math.round((100 * used) / f.size), days: daysLeft(f.size, used - f.images, f.growth) };
  return tight(after) ? null : { apps: safe.map((l) => l.app), bytes, days: after.days, backup: safe.map((l) => l.backup!).sort()[0]! };
}

/** The page's one answer; `filling` is a machine whose disk the platform warns of, in the words its own page has for it. Where it is the
 * only one, its disk is the storage: one number says how long that lasts, and no second one beside it (E-1332). */
export function head(f: Fill | null, apps: App[], filling?: S["Node"], alone = false): Head {
  const copying = apps.filter((a) => a.data?.secondCopy === "Copying");
  if (copying.length) return { title: copying.length === 1 ? `${copying[0]!.title || copying[0]!.name} gets a second copy.` : `${plural(copying.length, "app")} get a second copy.`, sub: "I am copying the data to another machine, so a broken disk loses nothing.", dot: "warn", acting: true };
  if (!f) return { title: "Storage is not measured here.", sub: "The machines report no disk use yet.", dot: "", acting: false };
  const pace = Number.isFinite(f.days) ? `, full in ${lasts(f.days)} at this pace` : "";
  if (tight(f)) return { title: "Storage is running short.", sub: `${f.pct} % used${pace}.`, dot: "bad", acting: false };
  if (filling && alone && Number.isFinite(f.days)) return { title: `The room lasts ${lasts(f.days)}.`, sub: `${f.pct} % used. ${fitsFor(filling) < 1 ? "What runs goes on; only a new app no longer fits." : "You need not do anything now."}`, dot: "", acting: false };
  if (filling) return { title: `The disk of ${machineName(filling.name)} is filling up.`, sub: diskSay(filling), dot: "warn", acting: false };
  if (f.pct >= 65) return { title: "Storage is getting fuller.", sub: `${f.pct} % used${pace}.`, dot: "warn", acting: false };
  if (Number.isFinite(f.days)) return { title: f.days >= 730 ? "The room lasts for years." : `The room lasts ${lasts(f.days)}.`, sub: `${f.pct} % used.`, dot: "", acting: false };
  return { title: "There is plenty of room.", sub: Number.isNaN(f.growth) ? `${f.pct} % used.` : `${f.pct} % used, and it is not growing.`, dot: "", acting: false };
}

/** Less than this share of what is used, and an app goes with the small ones. */
export const SMALL = 0.004;

/** Room set aside for each app's files, largest first; a second copy takes it twice. */
export function rooms(apps: App[]): { app: App; room: number; twice: boolean }[] {
  return apps
    .filter((a) => a.data && a.data.volumes > 0)
    .map((a) => ({ app: a, twice: a.data!.secondCopy === "On", room: roomOf(a.data!.size) * (a.data!.secondCopy === "On" ? 2 : 1) }))
    .filter((r) => r.room > 0)
    .sort((x, y) => y.room - x.room);
}

/** Copies opened from a backup (E-318): room that comes back once they go. */
export const copies = (apps: App[]) => apps.filter((a) => a.copyOf && !a.copyOf.trial);

export type Part = { key: string; name: string; bytes: number; text: string; rest?: boolean };

const sum = <T>(xs: T[], f: (x: T) => number) => xs.reduce((s, x) => s + f(x), 0);

/** What fills the disks (E-564): the apps' files, their databases, what removed apps left, and the rest (the system, the programs' images, the cell's own data); empty where nobody measures. */
export function partsOf(use: S["Storage"] | undefined, f: Fill | null): Part[] {
  if (!use?.measured || !f) return [];
  const files = sum(use.apps, (a) => a.files);
  const db = sum(use.apps, (a) => a.database);
  const left = sum(use.leftovers, (l) => l.size);
  const out: Part[] = [
    { key: "files", name: "Apps' files", bytes: files, text: big(files) },
    { key: "db", name: "Databases", bytes: db, text: big(db) },
    { key: "left", name: "Left by removed apps", bytes: left, text: big(left) },
  ].filter((p) => p.bytes > 0);
  const rest = Math.max(0, f.used - files - db - left);
  return rest > 0 ? [...out, { key: "rest", name: "System and programs", bytes: rest, text: big(rest), rest: true }] : out;
}

/** Days the room lasts with `more` bytes more free, at the pace measured; NaN without them. */
export const lastsWith = (f: Fill, more: number | undefined) => (more ? daysLeft(f.size + more, f.used - f.images, f.growth) : NaN);

/** A bar's share for how long room lasts: years fill it. */
export const span = (days: number, longest: number) => (Number.isFinite(longest) && longest > 0 ? (100 * Math.min(days, 730)) / Math.min(longest, 730) : 100);

/** How full the room for files is (E-642), of what really fits: a disk that others filled leaves less than the limit. */
export function fileFill(r: Pick<S["FileRoom"], "limit" | "used" | "free">): { pct: number; warn: boolean; text: string } {
  const fits = r.used + r.free;
  const pct = fits > 0 ? Math.min(100, Math.round((100 * r.used) / fits)) : 100;
  const tightDisk = fits < r.limit * 0.98;
  if (r.free <= 0) return { pct: 100, warn: true, text: r.used < r.limit ? "The disk is too full for more. Your apps can read files, but save nothing new." : "It is full. Your apps can read files, but save nothing new." };
  if (tightDisk) return { pct, warn: true, text: `Only ${big(r.free)} more fit: the disk is filling up with other things.` };
  return { pct, warn: pct >= 90, text: pct >= 90 ? `Only ${big(r.free)} are left.` : `${big(r.free)} are free.` };
}

/** Sizes to choose from up to the most the disk takes: round numbers, then the most itself. */
export function fileSteps(max: number): number[] {
  const gb = 2 ** 30;
  const out: number[] = [];
  for (let unit = gb; unit < max; unit *= 1024) for (const n of [1, 2, 5, 10, 20, 35, 50, 75, 100, 150, 200, 300, 400, 500, 750]) if (n * unit < max && n * unit > (out.at(-1) ?? 0)) out.push(n * unit);
  return [...out, max];
}

/** The next size up or down from v. */
export const nextStep = (steps: number[], v: number, dir: 1 | -1) => (dir > 0 ? (steps.find((x) => x > v) ?? v) : (steps.findLast((x) => x < v) ?? v));
