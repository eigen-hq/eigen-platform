// Times as people say them: "4 min ago", "yesterday 14:02", "12 Nov".

// A day and its month stay on one line: "27 Nov".
const whole = (date: string) => date.replace(/(\d\.?) (?=\p{L})/gu, "$1\u00a0");

const clock = (d: Date) => d.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });

/** How long ago a moment was, in the words a person would use. */
export function ago(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return "never";
  const d = new Date(iso);
  const s = Math.round((now - d.getTime()) / 1000);
  if (s < 45) return "just now";
  if (s < 59.5 * 60) return `${Math.round(s / 60)} min ago`;
  if (s < 6 * 3600) return `${Math.round(s / 3600)} h ago`;
  const today = new Date(now).toDateString();
  if (d.toDateString() === today) return `today ${clock(d)}`;
  if (d.toDateString() === dayBefore(now)) return `yesterday ${clock(d)}`;
  return whole(d.toLocaleDateString("en-GB", { day: "numeric", month: "short" }));
}

// The calendar day before, not 24 hours back: a day is 23 or 25 hours long
// when the clocks change.
function dayBefore(now: number): string {
  const d = new Date(now);
  d.setDate(d.getDate() - 1);
  return d.toDateString();
}

/** The day a moment falls on, as a heading: "Today", "Yesterday", "Fri, 27 Nov", with the year when it is another year. */
export function day(iso: string, now = Date.now()): string {
  const d = new Date(iso);
  if (d.toDateString() === new Date(now).toDateString()) return "Today";
  if (d.toDateString() === dayBefore(now)) return "Yesterday";
  const year = d.getFullYear() === new Date(now).getFullYear() ? {} : { year: "numeric" as const };
  return whole(d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short", ...year }));
}

/** The same day inside a sentence: "today", "yesterday", "Fri, 27 Nov". */
export function dayIn(iso: string, now = Date.now()): string {
  const d = new Date(iso).toDateString();
  return d === new Date(now).toDateString() ? "today" : d === dayBefore(now) ? "yesterday" : day(iso, now);
}

/** And as when something was or will be: "today", "yesterday", "on Fri, 27 Nov". */
export function onDay(iso: string, now = Date.now()): string {
  const d = day(iso, now), said = dayIn(iso, now);
  return said === d ? `on ${d}` : said;
}

/** A day within the year, to name it in a sentence: "1 January". */
export const dayMonth = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "long" });

/** A moment ahead as people name it: "today 18:00", "tomorrow 18:00", "Fri 26 Dec 18:00", with the year when it is another year. */
export function whenAt(t: string | number, now = Date.now()): string {
  const d = new Date(t);
  const next = new Date(now);
  next.setDate(next.getDate() + 1);
  const on = d.toDateString() === new Date(now).toDateString() ? "today" : d.toDateString() === next.toDateString() ? "tomorrow" : day(d.toISOString(), now).replace(",", "");
  return `${on} ${clock(d)}`;
}

/** The moments people mean by "the end of the week" and "the end of the month", still ahead: Friday and the last day of the month, at 18:00. */
export function closings(now = Date.now()): number[] {
  const d = new Date(now);
  const evening = (day: number, months = 0) => new Date(d.getFullYear(), d.getMonth() + months, day, 18).getTime();
  const friday = d.getDate() + ((5 - d.getDay() + 7) % 7);
  const ahead = (t: number, later: number) => (t > now ? t : later);
  return [...new Set([ahead(evening(friday), evening(friday + 7)), ahead(evening(0, 1), evening(0, 2))])].sort((a, b) => a - b);
}

/** The last minute of a day, as "until January 31" means it. */
export const endOfDay = (day: string) => new Date(`${day}T23:59:00`).getTime();
/** A moment as the browser's date field writes its day. */
export const dayField = (t: number) => fieldTime(t).slice(0, 10);
/** The ends of the next two months that are more than a week away. */
export function monthEnds(now = Date.now()): number[] {
  const d = new Date(now);
  return [1, 2, 3]
    .map((m) => new Date(d.getFullYear(), d.getMonth() + m, 0, 23, 59).getTime())
    .filter((t) => t - now > 7 * 864e5)
    .slice(0, 2);
}

/** A moment as the browser's datetime-local field writes it, in the person's own time. */
export const fieldTime = (t: number) => new Date(t - new Date(t).getTimezoneOffset() * 6e4).toISOString().slice(0, 16);

/** The items of each calendar day together (key: the local date), every day once, days and items in the order given. */
export function byDay<T>(items: T[], at: (x: T) => string, now = Date.now()): { key: string; day: string; items: T[] }[] {
  const days = new Map<string, { key: string; day: string; items: T[] }>();
  for (const x of items) {
    const key = new Date(at(x)).toDateString();
    let g = days.get(key);
    if (!g) days.set(key, (g = { key, day: day(at(x), now), items: [] }));
    g.items.push(x);
  }
  return Array.from(days.values());
}

/** The last n days up to today, oldest first, each with the items of that day (key: the local date, as in byDay). */
export function lastDays<T>(items: T[], at: (x: T) => string, n: number, now = Date.now()): { key: string; day: string; items: T[] }[] {
  const days = new Map<string, T[]>();
  for (const x of items) {
    const key = new Date(at(x)).toDateString();
    days.set(key, [...(days.get(key) ?? []), x]);
  }
  return Array.from({ length: n }, (_, i) => {
    const d = new Date(now);
    d.setDate(d.getDate() - (n - 1 - i));
    return { key: d.toDateString(), day: day(d.toISOString(), now), items: days.get(d.toDateString()) ?? [] };
  });
}

/** A moment in full, for the technical part: "27 Nov 2026, 14:02". */
export const exact = (t: string | number) => new Date(t).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" });

/** The time of day, with seconds, for log-like lists. */
export const stamp = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", second: "2-digit" });

/** The time of day on a 24-hour clock, for rows under a day heading. */
export const clock24 = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });

const utcStamp = /\b(\d{4})-(\d{2})-(\d{2}) (\d{2}):(\d{2}) UTC\b/g;
const two = (n: number) => String(n).padStart(2, "0");

/** Text from the platform names moments in UTC ("2026-12-08 15:04 UTC", E-426); people read them in their own time, UTC beside: "2026-12-08 16:04 (15:04 UTC)". */
export function localTimes(text: string): string {
  return text.replace(utcStamp, (s, y: string, mo: string, d: string, h: string, mi: string) => {
    const t = new Date(Date.UTC(+y, +mo - 1, +d, +h, +mi));
    if (t.getTimezoneOffset() === 0) return s;
    const day = `${t.getFullYear()}-${two(t.getMonth() + 1)}-${two(t.getDate())}`;
    return `${day} ${two(t.getHours())}:${two(t.getMinutes())} (${day === `${y}-${mo}-${d}` ? "" : `${y}-${mo}-${d} `}${h}:${mi} UTC)`;
  });
}
