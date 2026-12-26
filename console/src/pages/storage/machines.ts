// The machines in plain words (E-552): how they are, how busy they were,
// what happens if one fails, and where they stand. Pure.
import type { components } from "../../lib/api/schema";
import { obj } from "../../lib/change.ts";
import { sizeOf as big } from "../../lib/room.ts";
import { machineName, plural } from "../../lib/text.ts";

type S = components["schemas"];
type Node = S["Node"];
type App = S["App"];
type Finding = S["CellHealth"]["findings"][number];

export type Head = { title: string; sub: string; dot: "" | "warn" | "bad"; acting: boolean };

export const pct = (used: number | undefined, size: number) => (used === undefined || !size ? undefined : Math.round((100 * used) / size));
/** Past this share of its disk a machine takes no new app and gives none more room (the cell's line, health.roomFull). */
const STORAGE_LINE = 0.75;

/** The platform warns of the machine's disk (E-612): from 65 %, or sooner when it will pass the storage's line within two days. */
export const diskFilling = (found: Finding[], name: string) => found.some((f) => f.id === `disk/${name}` && f.severity === "warn");

/** For how many whole days a machine's disk still takes a new app: below 0 where it does no more, Infinity where nobody knows. */
export function fitsFor(n: Node): number {
  const left = STORAGE_LINE * n.disk - (n.diskUsed ?? 0) + (n.diskImages ?? 0);
  return left <= 0 ? -1 : n.diskGrowth ? Math.floor(left / n.diskGrowth) : Infinity;
}

/** From when on a machine's disk takes no new app, "" where nobody knows. What runs there keeps the room it has. */
export function fitsSay(n: Node): string {
  const days = fitsFor(n);
  if (days < 0) return "No new app fits there any more; what runs there goes on.";
  if (days === Infinity) return "";
  return days < 1 ? "From today on no new app fits there; what runs there goes on." : `In about ${plural(days, "day")} no new app fits there any more; what runs there goes on.`;
}

/** How full a machine's disk is and how long it has, in one line. */
export const diskSay = (n: Node) => [`${pct(n.diskUsed, n.disk)} % of its disk is used.`, fitsSay(n)].filter(Boolean).join(" ");

/** Away, unless planned work explains it. */
export const down = (n: Node) => !n.ready && !n.planned;

/** The processor's share in use per step over all ready machines, lined up at the newest point. */
export function load(usages: S["Usage"][], cores: number): { at: number; share: number }[] {
  const pts = usages.map((u) => u.points.filter((p) => p.cpu !== undefined));
  const n = Math.min(...pts.map((p) => p.length));
  if (!pts.length || !cores || !Number.isFinite(n) || n < 2) return [];
  return Array.from({ length: n }, (_, i) => ({ at: Date.parse(pts[0]![pts[0]!.length - n + i]!.at), share: pts.reduce((q, p) => q + p[p.length - n + i]!.cpu!, 0) / cores }));
}

/** How busy, as a person says it, from the typical (median) share. */
export function busy(shares: number[]): string {
  if (!shares.length) return "";
  const m = [...shares].sort((x, y) => x - y)[Math.floor(shares.length / 2)]!;
  return m < 0.25 ? "Mostly under a quarter busy" : m < 0.5 ? "Mostly under half busy" : m < 0.8 ? "Busy most of the day" : "Close to its limit most of the day";
}

/** The page's one answer to "are the machines all right?". */
export function head(nodes: Node[], cap: S["Capacity"] | undefined, found: (n: Node) => Finding[], shares: number[]): Head {
  const one = nodes.length === 1;
  if (!nodes.length) return { title: "No machine reports yet.", sub: "Once the first one runs, it shows here.", dot: "", acting: false };
  const leaving = nodes.find((n) => n.leaving);
  if (leaving) return { title: `${machineName(leaving.name)} is being emptied.`, sub: `I move its apps and their data to the other machines${leaving.leaving!.data ? ` (${big(leaving.leaving!.data)} left)` : ""}, then let it go.`, dot: "warn", acting: true };
  const away = nodes.filter(down);
  if (away.length) return { title: away.length === 1 ? `${machineName(away[0]!.name)} does not answer.` : `${plural(away.length, "machine")} do not answer.`, sub: away.some((n) => n.role === "server") ? "It runs the cell itself, so nothing new starts until it is back." : "Its apps move to the other machines, unless their data is only there.", dot: "bad", acting: false };
  const sick = nodes.find((n) => found(n).some((f) => f.confirmed));
  if (sick) return { title: `${machineName(sick.name)} needs a look.`, sub: found(sick).find((f) => f.confirmed)!.detail ?? "A check under the apps failed.", dot: "bad", acting: false };
  const full = nodes.find((n) => diskFilling(found(n), n.name));
  if (full) return { title: `${machineName(full.name)} is running out of disk.`, sub: `${diskSay(full)} Storage shows what can go.`, dot: "warn", acting: false };
  const planned = nodes.find((n) => n.planned);
  if (planned) return { title: `Planned work on ${machineName(planned.name)}.`, sub: "The cell leaves it alone meanwhile and raises no alarm.", dot: "warn", acting: false };
  if (cap && !cap.enough) return { title: one ? "The machine is getting tight." : "The machines are getting tight.", sub: cap.summary, dot: "warn", acting: false };
  return { title: one ? "The machine runs calmly." : `All ${nodes.length} machines run calmly.`, sub: `${busy(shares) || "Ready"}.`, dot: "", acting: false };
}

/** What happens if a machine fails, in one sentence from the platform's facts. */
export function ifFails(n: Node, nodes: Node[], apps: App[], cap?: S["Capacity"]): string {
  if (n.role === "server") return nodes.length === 1 ? "It is the whole cell: if it is lost, a new one brings every app back from the backups." : "It runs the cell itself: while it is away, apps keep running but nothing new starts.";
  if (!n.ready) return n.gone ? "Declared gone: its apps run on the other machines." : "While it is away, its apps start on the other machines, unless their data is only there.";
  const title = (a: string) => apps.find((x) => x.name === a)?.title || a;
  if (cap?.spare?.machine === n.name) return `If it fails, ${cap.spare.apps.length ? cap.spare.apps.map(title).join(", ") : "its apps"} would not fit on the others: ${big(cap.spare.short)} of memory short.`;
  const alone = apps.filter((a) => a.data?.machines?.length === 1 && a.data.machines[0] === n.name);
  const move = n.apps.length ? n.apps.length === 1 ? "its app starts on another machine" : `its ${n.apps.length} apps start on the other machines` : "nothing runs on it alone";
  return `If it fails, ${move}${alone.length ? `; ${alone.map((a) => title(a.name)).join(", ")} ${alone.length === 1 ? "comes" : "come"} back from the newest backup` : ""}.`;
}

/** The site an app is kept in, if its placement names one (E-350). */
export const siteOf = (a: App) => (obj(obj(a.spec).placement).site as string | undefined) || "";

/** What becomes of the apps when a machine fails, in groups a person can see. */
export type Fate = { key: "stay" | "move" | "wait" | "backup" | "none"; label: string; apps: string[] };
export function fates(n: Node, nodes: Node[], apps: App[], cap?: S["Capacity"]): Fate[] {
  const elsewhere = [...new Set(nodes.filter((o) => o.name !== n.name && o.ready).flatMap((o) => o.apps))].filter((a) => !n.apps.includes(a));
  const groups: Fate[] = [];
  if (nodes.length === 1) groups.push({ key: "backup", label: "Come back from the backups, on a new machine", apps: n.apps });
  else if (n.role === "server") groups.push({ key: "wait", label: "Wait until it is back", apps: n.apps }, { key: "stay", label: "Keep running", apps: elsewhere });
  else {
    const none = cap?.spare?.machine === n.name ? cap.spare.apps : [];
    const alone = apps.filter((a) => a.data?.machines?.length === 1 && a.data.machines[0] === n.name && !none.includes(a.name)).map((a) => a.name);
    const move = n.apps.filter((a) => !none.includes(a) && !alone.includes(a));
    groups.push(
      { key: "none", label: `Find no place: ${big(cap?.spare?.short ?? 0)} of memory short`, apps: none },
      { key: "backup", label: "Come back from the newest backup", apps: alone },
      { key: "move", label: "Start again on the others", apps: move },
      { key: "stay", label: "Keep running", apps: elsewhere },
    );
  }
  return groups.filter((g) => g.apps.length);
}

/** Whether the cell stands a loss, in one sentence; "" while nobody counted it. */
export function stands(nodes: Node[], apps: App[], cap?: S["Capacity"]): string {
  if (nodes.length === 1) return "Every app comes back from the backups, on a new one.";
  if (!cap) return "";
  if (!cap.spare) return cap.enough ? "Any one may: every app finds a place on the others." : "";
  const t = cap.spare.apps.map((a) => apps.find((x) => x.name === a)?.title || a);
  return `If ${machineName(cap.spare.machine)} failed, ${t.length > 1 ? `${t.slice(0, -1).join(", ")} and ${t.at(-1)}` : t[0]} would find no place.`;
}

const AWAY = 30 * 60_000;
/** Whether an admin may say the machine is gone for good (E-229): half an hour away, and not the one the cell runs on. */
export const canDeclare = (n: Node, now = Date.now()) => n.role !== "server" && !n.ready && !n.gone && now - Date.parse(n.since) >= AWAY;
