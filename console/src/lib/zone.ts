// Time zones as people know them (E-416): a city, its region and the zone's
// own name, and the time there now. The cell stores IANA names; empty means
// nobody set one yet, and the cell goes by UTC.

/** The zone the browser runs in. */
export const browserZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

/** Whether a zone is UTC itself: servers and privacy browsers report it, so it says nothing about where a company is. */
export const isUTC = (zone: string) => /^(Etc\/)?(UTC|UCT|GMT|Universal|Zulu)$/.test(zone);

/** The city a zone is named after: "America/New_York" is "New York". */
export function city(zone: string): string {
  if (!zone || isUTC(zone)) return "UTC";
  return zone.slice(zone.lastIndexOf("/") + 1).replaceAll("_", " ");
}

/** How the window's hours are named: "Berlin time", or plain "UTC". */
export const zoneTime = (zone: string) => (city(zone) === "UTC" ? "UTC" : `${city(zone)} time`);

function part(zone: string, style: "longGeneric" | "longOffset", at: Date): string {
  const f = new Intl.DateTimeFormat("en", { timeZone: zone || "UTC", timeZoneName: style });
  return f.formatToParts(at).find((p) => p.type === "timeZoneName")?.value ?? "";
}

/** Minutes ahead of UTC at a moment: 60 for Berlin in winter, -300 for New York. */
export function offset(zone: string, at = new Date()): number {
  const m = /GMT([+-])(\d\d):(\d\d)/.exec(part(zone, "longOffset", at));
  return m ? (m[1] === "-" ? -1 : 1) * (Number(m[2]) * 60 + Number(m[3])) : 0;
}

const pad = (n: number) => String(n).padStart(2, "0");
const hm = (minutes: number) => {
  const m = ((minutes % 1440) + 1440) % 1440;
  return `${pad(Math.floor(m / 60))}:${pad(m % 60)}`;
};

type Zone = { id: string; city: string; region: string; name: string };

/** One zone as a row: "New York", "America", "Eastern Time". */
export function describe(id: string, at = new Date()): Zone {
  return {
    id,
    city: city(id),
    region: id.includes("/") ? id.slice(0, id.lastIndexOf("/")).replaceAll("/", " · ").replaceAll("_", " ") : "",
    name: part(id, "longGeneric", at),
  };
}

/** The time in a zone now: "08:32". */
export const clockIn = (zone: string, at = new Date()) =>
  new Intl.DateTimeFormat("en", { timeZone: zone || "UTC", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(at);

let all: Zone[] | undefined;
/** Every zone the browser knows, by city; worked out once a page load (a few hundred formatters). */
export function zones(at = new Date()): Zone[] {
  if (all) return all;
  const ids = Intl.supportedValuesOf("timeZone");
  if (!ids.includes("UTC")) ids.push("UTC");
  return (all = ids.map((id) => describe(id, at)).sort((a, b) => a.city.localeCompare(b.city)));
}

const fold = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

/** The zones whose city, region or name hold every word typed ("sao paulo", "central european"); a city that starts with it first. */
export function find(list: Zone[], query: string): Zone[] {
  const words = fold(query).split(/[\s/_,]+/).filter(Boolean);
  if (!words.length) return [];
  const hits = list.filter((z) => {
    const hay = fold(`${z.city} ${z.region} ${z.name} ${z.id}`);
    return words.every((w) => hay.includes(w));
  });
  const first = (z: Zone) => (fold(z.city).startsWith(words.join(" ")) ? 0 : 1);
  return hits.sort((a, b) => first(a) - first(b));
}

/** The update window in words: "01:00 to 05:00 Berlin time", the reader's own hours when theirs differ, and whether it is night there. */
export function span(start: number, hours: number, zone: string, reader = browserZone(), at = new Date()) {
  if (hours >= 24) return { there: "around the clock", from: "", yours: "", night: false };
  const from = start * 60;
  const shift = offset(reader, at) - offset(zone, at);
  return {
    there: `${hm(from)} to ${hm(from + hours * 60)} ${zoneTime(zone)}`,
    from: hm(from),
    yours: shift ? `${hm(from + shift)} to ${hm(from + hours * 60 + shift)} your time` : "",
    night: Array.from({ length: hours }, (_, i) => (start + i) % 24).every((h) => h >= 20 || h < 7),
  };
}

const clockOf = (zone: string, at: Date) => {
  const p = new Intl.DateTimeFormat("en", { timeZone: zone || "UTC", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).formatToParts(at);
  const n = (t: string) => Number(p.find((x) => x.type === t)?.value);
  return { h: n("hour"), m: n("minute") };
};

/** When the update window opens next, in the cell's zone: now while it is open, else the next time the zone's clock reads its start. */
export function nextOpen(start: number, hours: number, zone: string, now = new Date()): { at: Date; open: boolean } {
  if ((clockOf(zone, now).h - start + 24) % 24 < hours) return { at: now, open: true };
  // A quarter of an hour covers every zone's offset; two days cover the longest wait.
  const t = new Date(Math.ceil(now.getTime() / 900e3) * 900e3);
  for (let i = 0; i < 200; i++, t.setTime(t.getTime() + 900e3)) {
    const c = clockOf(zone, t);
    if (c.h === start && c.m === 0) break;
  }
  return { at: t, open: false };
}
