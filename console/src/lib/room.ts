// Room on the disks in plain words (E-552): a Kubernetes quantity in
// bytes, the machines' disk history together, and how long the room lasts
// at the pace the platform measured. Pure.
import { decimal } from "./text.ts";

const UNITS: Record<string, number> = { "": 1, k: 1e3, K: 1e3, M: 1e6, G: 1e9, T: 1e12, P: 1e15, Ki: 2 ** 10, Mi: 2 ** 20, Gi: 2 ** 30, Ti: 2 ** 40, Pi: 2 ** 50 };

/** Bytes of a quantity such as 10Gi or 512Mi; 0 when it does not parse. */
export function roomOf(q: string | undefined): number {
  const m = /^([\d.]+)\s*([kKMGTP]i?)?$/.exec(q?.trim() ?? "");
  return m ? Number(m[1]) * (UNITS[m[2] ?? ""] ?? 0) : 0;
}

/** The machines' disk history as one: per step the used bytes and the size, summed; series of different length line up at their newest point. */
export function together(series: { at: string; disk?: number; diskSize?: number }[][]): { at: number; used: number; size: number }[] {
  const full = series.map((s) => s.filter((p) => p.disk !== undefined && p.diskSize));
  const n = Math.min(...full.map((s) => s.length));
  if (!full.length || !Number.isFinite(n) || n < 1) return [];
  return Array.from({ length: n }, (_, i) => {
    const pts = full.map((s) => s[s.length - n + i]!);
    return { at: Date.parse(pts[0]!.at), used: pts.reduce((q, p) => q + p.disk!, 0), size: pts.reduce((q, p) => q + p.diskSize!, 0) };
  });
}

/** Days until full at the growth per day; Infinity while it does not grow. */
export const daysLeft = (size: number, used: number, growth: number) => (growth > 0 ? Math.max(0, size - used) / growth : Infinity);

/** How long room lasts, as a person says it: "about 6 days", "about 4 months". */
export function lasts(days: number): string {
  if (!Number.isFinite(days)) return "";
  if (days < 1) return "less than a day";
  if (days < 14) return `about ${Math.round(days)} ${Math.round(days) === 1 ? "day" : "days"}`;
  if (days < 60) return `about ${Math.round(days / 7)} weeks`;
  if (days < 730) return `about ${Math.round(days / 30)} months`;
  return "years";
}

/** Bytes as people read a disk: "1.2 TB", "80 GB", "512 MB". */
export function sizeOf(b: number): string {
  const [tb, gb, mb] = [2 ** 40, 2 ** 30, 2 ** 20];
  if (b >= tb) return `${decimal(b / tb)} TB`;
  if (b >= gb) return `${decimal(b / gb, b >= 10 * gb ? 0 : 1)} GB`;
  return `${Math.max(b > 0 ? 1 : 0, Math.round(b / mb))} MB`;
}
