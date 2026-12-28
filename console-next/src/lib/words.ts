// How times, sizes and sums read.
const minute = 60_000, hour = 60 * minute, aDay = 24 * hour;
const relative = new Intl.RelativeTimeFormat("en", { numeric: "auto", style: "short" });
const date = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short" });
const dated = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric" });
const exact = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });

/** "5 min. ago", "yesterday", "in 3 days"; further away the date. */
export function when(at: string | null | undefined): string {
  if (!at) return "";
  const t = new Date(at), off = t.getTime() - Date.now(), far = Math.abs(off);
  if (far < minute) return "now";
  if (far < hour) return relative.format(Math.round(off / minute), "minute");
  if (far < aDay) return relative.format(Math.round(off / hour), "hour");
  if (far < 7 * aDay) return relative.format(Math.round(off / aDay), "day");
  return (t.getFullYear() === new Date().getFullYear() ? date : dated).format(t);
}

/** The date and time in full, for a row of facts. */
export const stamp = (at: string | null | undefined) => (at ? exact.format(new Date(at)) : "");

const weekday = new Intl.DateTimeFormat("en-GB", { weekday: "long", day: "numeric", month: "long" });
/** The day it was, as a list is parted by: "Friday 25 December". */
export const day = (at: string) => weekday.format(new Date(at));

/** The evening of a date as a field gives it, "2026-12-31", as the platform writes times. */
export const evening = (date: string) => new Date(`${date}T18:00:00`).toISOString();
/** The ends people mean, still ahead: of this week, of this month and of the next two. */
export function closings(now = new Date()): string[] {
  const at = (month: number, day: number) => new Date(now.getFullYear(), month, day, 18);
  const m = now.getMonth(), friday = now.getDate() + ((5 - now.getDay() + 7) % 7);
  const ends = [at(m, friday), at(m + 1, 0), at(m + 2, 0), at(m + 3, 0)].filter((d) => d > now);
  return [...new Set(ends.map((d) => d.toISOString()))].sort();
}

export function size(bytes: number): string {
  let n = bytes, u = 0;
  while (n >= 1000 && u < 5) [n, u] = [n / 1000, u + 1];
  const places = n < 10 && u > 1 ? 1 : 0;
  return `${n.toLocaleString("en", { minimumFractionDigits: places, maximumFractionDigits: places, useGrouping: false })} ${["B", "KB", "MB", "GB", "TB", "PB"][u]}`;
}

/** Memory, as it is sold: 16 GB are 16 times 1024 MB of 1024 KB each. */
export const ram = (bytes: number) => `${Math.round(bytes / 2 ** 30).toLocaleString("en")} GB`;

/** "8Gi", as the cell writes a size, for people. */
export const room = (s: string | undefined) => s?.replace(/^(\d+)([KMGT])i$/, "$1 $2B");

/** "3 apps". A language that builds more than one in its own way says both: "App|Apps". */
export function many(n: number, one: string, more = `${one}s`) {
  const [single, several = more] = one.split("|") as [string, string?];
  return `${n.toLocaleString("en")} ${n === 1 ? single : several}`;
}

/** How long something takes, as one would say it. */
export const lasts = (minutes: number) => (minutes < 90 ? many(Math.max(1, minutes), "minute") : many(Math.round(minutes / 60), "hour"));

export const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** What is true of it, side by side. */
export const beside = (...said: (string | false | undefined)[]) => said.filter(Boolean).join(" | ");

/** Whether any of the texts holds what is searched for. */
export const holds = (find: string, ...texts: (string | undefined)[]) => {
  const f = find.trim().toLowerCase();
  return !f || texts.some((t) => t?.toLowerCase().includes(f));
};

/** What belongs together under one title, in the order it comes. */
export function under<T>(items: T[], title: (item: T) => string): { title: string; items: T[] }[] {
  const parts = new Map<string, T[]>();
  for (const i of items) parts.set(title(i), [...(parts.get(title(i)) ?? []), i]);
  return [...parts].map(([title, items]) => ({ title, items }));
}

/** The letter a name stands under; one that begins with none stands under #. */
export const letter = (name: string) => name.normalize("NFD").charAt(0).toUpperCase().replace(/\P{L}/u, "#");
/** "Mira, Lea and Tom". */
export const listed = (all: string[]) => new Intl.ListFormat("en-GB").format(all);
