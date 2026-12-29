// Malware protection as its page tells it (E-577): what is being watched,
// each with what it says now, and what was stopped, whatever kind it is.
import type { Held as Jar } from "../ds/viz/Shelf.svelte";
import type { Lens } from "../ds/viz/Lenses.svelte";
import type { components } from "./api/schema";
import { fileMark, type Mark } from "./logos.ts";
import { held, heldName, MALWARE, openFinds, scannerSaid, turning, type Quarantine } from "./malware.ts";
import { itemPath } from "./route.ts";
import { current, cutFor, needsYou, type Sensor } from "./sensor.ts";
import { plural } from "./text.ts";

type Malware = components["schemas"]["Malware"];
type App = Malware["apps"][number];
export type Seen = { q: Quarantine; m: Malware; sensor: Sensor; apps: components["schemas"]["App"][]; logo: (app: string) => Mark | undefined };

/** The apps that bring a package known as malicious, or are cut off for one. What the sensor cut off is the sensor's to tell. */
export function infected(m: Malware, sensor: Sensor): App[] {
  const sensed = cutFor(sensor.alerts);
  return m.apps.filter((a) => (a.cutOff && !sensed.has(a.app) && !a.malware?.falseAlarm) || a.malware?.open);
}

/** The alerts still open, those that need a person first. */
export const openAlerts = (sensor: Sensor) => sensor.alerts.filter(current).sort((x, y) => Number(needsYou(y)) - Number(needsYou(x)));

/** The packages compared with the list, in all apps. */
export const compared = (m: Malware) => m.apps.reduce((n, a) => n + (a.malware?.index ? a.malware.packages : 0), 0);

/** What is watched, through one lens each. */
export function lenses({ q, m, sensor, apps, logo }: Seen): Lens[] {
  const s = q.scanner;
  const said = scannerSaid(s, () => "");
  const scan = (used: boolean): Pick<Lens, "tone" | "value"> => {
    if (!used) return { tone: "idle", value: "Nothing to check yet" };
    if (turning(s)) return { tone: "idle", value: s.mode === "off" ? "Turning off" : "Turning on" };
    if (s.phase === "starting") return { tone: "idle", value: "Starting" };
    return said.tone === "ok" ? { tone: "ok", value: "All checked" } : { tone: "warn", value: s.phase === "on" ? "Old signatures" : s.phase === "down" ? "Held back" : "Not checked" };
  };
  const sick = infected(m, sensor), bad = sick.length;
  const old = m.index.stale || !!m.index.error;
  const open = openAlerts(sensor);
  const needing = open.filter(needsYou).length;
  const missing = sensor.machines - sensor.watched;
  return [
    { key: "files", label: "Files", draw: "files", apps: s.apps.map((a) => ({ name: a.app, title: a.title, mark: logo(a.app) })), ...scan(s.apps.length > 0) },
    { key: "mail", label: "Mail", draw: "mail", ...scan(s.mail) },
    { key: "packages", label: "What apps bring along", draw: "parcels", apps: sick.map((a) => ({ name: a.app, title: a.title, mark: logo(a.app) })), tone: bad ? "bad" : old ? "idle" : m.checked ? "ok" : "idle", value: bad ? `${plural(bad, "app")} with malware` : old ? "I am renewing my list" : m.checked ? `${compared(m).toLocaleString("en")} packages` : "Not compared yet" },
    {
      key: "running",
      label: "What apps do",
      draw: "apps",
      apps: apps
        .filter((a) => !a.copyOf)
        .map((a) => ({ name: a.name, title: a.title || a.name, mark: logo(a.name), tone: open.some((x) => x.app === a.name && needsYou(x)) ? ("bad" as const) : open.some((x) => x.app === a.name) ? ("agent" as const) : ("" as const) }))
        .sort((x, y) => Number(!!y.tone) - Number(!!x.tone) || Number(!!y.mark) - Number(!!x.mark)),
      tone: !sensor.watched || missing > 0 ? "warn" : needing ? "bad" : open.length ? "agent" : "ok",
      value: !sensor.watched ? "Not watched" : missing > 0 ? `${sensor.watched} of ${sensor.machines} machines` : needing ? `${needing} to decide` : open.length ? "Ops is looking" : "Nothing odd",
    },
  ];
}

/** Everything that was stopped, or stands out and still runs: what needs a person first. */
export function shelf({ q, m, sensor, logo }: Seen, ago: (iso?: string) => string): Jar[] {
  return [
    ...infected(m, sensor).map((a): Jar => ({ id: `app/${a.app}`, kind: "packages", label: openFinds(a.malware)[0]?.name ?? "A bad package", sub: `${a.title}, ${a.cutOff ? "disconnected" : "still runs"}`, app: a.title, href: itemPath("/apps", a.app), lid: a.cutOff, tone: "need", mark: logo(a.app), icon: "apps" })),
    ...openAlerts(sensor).map((a): Jar => ({ id: a.name, kind: "running", label: a.title, app: a.title, sub: a.state === "cut" ? "Disconnected" : a.state === "unsure" ? "Still runs" : a.state === "left" ? "Removed, data still here" : "Ops is looking", href: itemPath(MALWARE, a.name), lid: a.state === "cut", tone: needsYou(a) ? "need" : "agent", mark: logo(a.app), icon: "apps" })),
    ...held(q.finds).map((f): Jar => ({ id: f.id, kind: f.kind === "mail" ? "mail" : "files", label: heldName(f), sub: ago(f.last), href: itemPath(MALWARE, f.id), lid: true, tone: "", mark: f.kind === "file" ? fileMark(heldName(f)) : undefined, icon: f.kind === "mail" ? "mail" : "files" })),
  ];
}
