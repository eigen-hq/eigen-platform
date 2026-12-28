// When something comes again and again, in words: what a person's own
// assistant does by itself is scheduled by cron expressions (E-1615).
const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
const NAMES = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];

/** The weekdays a cron field names, Monday first; nothing where it is no list of days. */
function weekdays(field: string): number[] {
  const one = (s: string) => {
    const i = NAMES.indexOf(s.slice(0, 3).toLowerCase());
    return i >= 0 ? i : /^[0-7]$/.test(s) ? +s % 7 : NaN;
  };
  const out = new Set<number>();
  for (const part of field.split(",")) {
    const [a, b] = part.split("-").map(one);
    if (Number.isNaN(a) || Number.isNaN(b)) return [];
    for (let d = a!; ; d = (d + 1) % 7) {
      out.add(d);
      if (b === undefined || d === b) break;
    }
  }
  return [...out].sort((x, y) => ((x + 6) % 7) - ((y + 6) % 7));
}

/** A schedule in words, "" where there are none for it. */
export function often(schedule: string): string {
  const every = /^every (\d+)\s?(m|h|d)/.exec(schedule);
  if (every) {
    const n = +every[1]!;
    if (every[2] === "d") return n === 1 ? "Every day" : `Every ${n} days`;
    if (every[2] === "h" || n % 60 === 0) {
      const h = every[2] === "h" ? n : n / 60;
      return h === 1 ? "Every hour" : `Every ${h} hours`;
    }
    return `Every ${n} minutes`;
  }
  const [minute, hour, date, month, week, more] = schedule.trim().split(/\s+/);
  if (!week || more || !/^\d+$/.test(minute!) || !/^\d+(,\d+)*$/.test(hour!) || month !== "*") return "";
  const at = hour!.split(",").map((h) => `${h.padStart(2, "0")}:${minute!.padStart(2, "0")}`).join(", ");
  if (date === "*" && week === "*") return `Every day at ${at}`;
  if (week === "*") return /^\d+$/.test(date!) ? `On day ${date} of each month at ${at}` : "";
  if (date !== "*") return "";
  const days = weekdays(week);
  if (!days.length) return "";
  if (days.length === 7) return `Every day at ${at}`;
  if (days.length > 2 && days.every((d, i) => !i || d === (days[i - 1]! + 1) % 7)) return `${DAYS[days[0]!]} to ${DAYS[days.at(-1)!]} at ${at}`;
  return `${days.map((d) => DAYS[d]).join(", ")} at ${at}`;
}
