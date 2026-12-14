// Storage in plain words (E-552): how full, how long it lasts at the pace
// the platform measured, and what takes room. Pure.
import type { components } from "../../lib/api/schema";
import { daysLeft, lasts, roomOf, sizeOf as big } from "../../lib/room.ts";
import { plural } from "../../lib/text.ts";

type S = components["schemas"];
type App = S["App"];

export type Fill = { pct: number; used: number; size: number; growth: number; days: number };

/** How full the cell's disks are: the platform's own sum where it has one, else the machines' history. */
export function fillOf(cap: S["Capacity"] | undefined, history: { used: number; size: number }[]): Fill | null {
  const d = cap?.disk ?? (history.length ? { ...history.at(-1)!, growth: 0 } : undefined);
  if (!d || !d.size) return null;
  return { pct: Math.round((100 * d.used) / d.size), used: d.used, size: d.size, growth: d.growth, days: daysLeft(d.size, d.used, d.growth) };
}

/** Short of room: full within two weeks at this pace, or 85 % used. */
export const tight = (f: Fill | null) => !!f && (f.days < 14 || f.pct >= 85);

export type Head = { title: string; sub: string; dot: "" | "warn" | "bad"; acting: boolean };

export function head(f: Fill | null, apps: App[]): Head {
  const copying = apps.filter((a) => a.data?.secondCopy === "Copying");
  if (copying.length) return { title: copying.length === 1 ? `${copying[0]!.title || copying[0]!.name} gets a second copy.` : `${plural(copying.length, "app")} get a second copy.`, sub: "I am copying the data to another machine, so a broken disk loses nothing. You need not do anything.", dot: "warn", acting: true };
  if (!f) return { title: "Storage is not measured here.", sub: "The machines report no disk use yet.", dot: "", acting: false };
  const pace = Number.isFinite(f.days) ? `, full in ${lasts(f.days)} at this pace` : "";
  if (tight(f)) return { title: "Storage is running short.", sub: `${f.pct} % used${pace}. Two ways to more room are below.`, dot: "bad", acting: false };
  if (f.pct >= 65) return { title: "Storage is getting fuller.", sub: `${f.pct} % used${pace}. Nothing is urgent; the ways to more room are below.`, dot: "warn", acting: false };
  if (Number.isFinite(f.days)) return { title: f.days >= 730 ? "The room lasts for years." : `The room lasts ${lasts(f.days)}.`, sub: `${f.pct} % used, growing ${big(f.growth)} a day. If it gets tight, it shows here in time.`, dot: "", acting: false };
  return { title: "There is plenty of room.", sub: `${f.pct} % used, and it is not growing.`, dot: "", acting: false };
}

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

const PHRASE: Record<string, string> = { files: "the apps' files", db: "databases", left: "data removed apps left", rest: "the system and programs" };

/** The sentence under "Where the room goes": the largest part and the rest, from the parts. */
export function goes(parts: Part[]): string {
  const used = sum(parts, (p) => p.bytes);
  if (!used) return "";
  const [first, ...others] = [...parts].sort((x, y) => y.bytes - x.bytes);
  const rest = others.map((p) => PHRASE[p.key]!);
  const tail = rest.length ? ` The rest is ${rest.length > 1 ? `${rest.slice(0, -1).join(", ")} and ${rest.at(-1)}` : rest[0]}.` : "";
  return `${Math.round((100 * first!.bytes) / used)} % of what is used is ${PHRASE[first!.key]}.${tail} Backups lie outside the cell.`;
}

/** Days the room lasts with `more` bytes more free, at the pace measured; NaN without them. */
export const lastsWith = (f: Fill, more: number | undefined) => (more ? daysLeft(f.size + more, f.used, f.growth) : NaN);

/** A bar's share for how long room lasts: years fill it. */
export const span = (days: number, longest: number) => (Number.isFinite(longest) && longest > 0 ? (100 * Math.min(days, 730)) / Math.min(longest, 730) : 100);
