// How times, sizes and sums read.
const minute = 60_000, hour = 60 * minute, day = 24 * hour;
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
  if (far < day) return relative.format(Math.round(off / hour), "hour");
  if (far < 7 * day) return relative.format(Math.round(off / day), "day");
  return (t.getFullYear() === new Date().getFullYear() ? date : dated).format(t);
}

/** The date and time in full, for a row of facts. */
export const stamp = (at: string | null | undefined) => (at ? exact.format(new Date(at)) : "");

export function size(bytes: number): string {
  let n = bytes, u = 0;
  while (n >= 1000 && u < 5) [n, u] = [n / 1000, u + 1];
  return `${n < 10 && u > 1 ? n.toFixed(1) : Math.round(n)} ${["B", "KB", "MB", "GB", "TB", "PB"][u]}`;
}

/** "8Gi", as the cell writes a size, for people. */
export const room = (s: string | undefined) => s?.replace(/^(\d+)([KMGT])i$/, "$1 $2B");

export const money = (n: number, currency: string) => new Intl.NumberFormat("en", { style: "currency", currency, maximumFractionDigits: n < 100 ? 2 : 0 }).format(n);

export const many = (n: number, one: string, more = `${one}s`) => `${n.toLocaleString("en")} ${n === 1 ? one : more}`;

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
