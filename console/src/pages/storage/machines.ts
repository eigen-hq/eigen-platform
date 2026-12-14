// The machines in plain words (E-552): how they are, how busy they were,
// what happens if one fails, and where they stand. Pure.
import type { components } from "../../lib/api/schema";
import { obj } from "../../lib/change.ts";
import { sizeOf as big } from "../../lib/room.ts";
import { machineName, plural } from "../../lib/text.ts";
import { ago } from "../../lib/time.ts";

type S = components["schemas"];
type Node = S["Node"];
type App = S["App"];
type Finding = S["CellHealth"]["findings"][number];

export type Head = { title: string; sub: string; dot: "" | "warn" | "bad"; acting: boolean };

export const pct = (used: number | undefined, size: number) => (used === undefined || !size ? undefined : Math.round((100 * used) / size));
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
  if (leaving) return { title: `${machineName(leaving.name)} is being emptied.`, sub: `I move its apps and their data to the other machines${leaving.leaving!.data ? ` (${big(leaving.leaving!.data)} left)` : ""}, then let it go. You need not do anything.`, dot: "warn", acting: true };
  const away = nodes.filter(down);
  if (away.length) return { title: away.length === 1 ? `${machineName(away[0]!.name)} does not answer.` : `${plural(away.length, "machine")} do not answer.`, sub: `It stopped answering ${ago(away[0]!.since)}. ${away[0]!.role === "server" ? "It runs the cell itself, so nothing new starts until it is back." : "Its apps start on the other machines while it is away."}`, dot: "bad", acting: false };
  const sick = nodes.find((n) => found(n).some((f) => f.confirmed));
  if (sick) return { title: `${machineName(sick.name)} needs a look.`, sub: found(sick).find((f) => f.confirmed)!.detail ?? "A check under the apps failed.", dot: "bad", acting: false };
  const full = nodes.find((n) => (pct(n.diskUsed, n.disk) ?? 0) >= 85);
  if (full) return { title: `${machineName(full.name)} is running out of disk.`, sub: `${pct(full.diskUsed, full.disk)} % of its disk is used. Storage shows the ways to more room.`, dot: "bad", acting: false };
  const planned = nodes.find((n) => n.planned);
  if (planned) return { title: `Planned work on ${machineName(planned.name)}.`, sub: "The cell leaves it alone meanwhile and raises no alarm.", dot: "warn", acting: false };
  if (cap && !cap.enough) return { title: one ? "The machine is getting tight." : "The machines are getting tight.", sub: cap.summary, dot: "warn", acting: false };
  const sites = [...new Set(nodes.map((n) => n.site).filter(Boolean))];
  const where = sites.length ? ` ${one ? "It stands" : "They stand"} in ${sites.join(" and ")}.` : "";
  return { title: one ? "The machine runs calmly." : `All ${nodes.length} machines run calmly.`, sub: `${busy(shares) || "Ready"}.${where}`, dot: "", acting: false };
}

/** What happens if a machine fails, in one sentence from the platform's facts. */
export function ifFails(n: Node, nodes: Node[], apps: App[], cap?: S["Capacity"]): string {
  if (n.role === "server") return nodes.length === 1 ? "It is the whole cell: if it is lost, a new one brings every app back from the backups." : "It runs the cell itself: while it is away, apps keep running but nothing new starts.";
  if (!n.ready) return n.gone ? "Declared gone: its apps run on the other machines." : "While it is away, its apps start on the other machines.";
  const title = (a: string) => apps.find((x) => x.name === a)?.title || a;
  if (cap?.spare?.machine === n.name) return `If it fails, ${cap.spare.apps.length ? cap.spare.apps.map(title).join(", ") : "its apps"} would not fit on the others: ${big(cap.spare.short)} of memory short.`;
  const alone = apps.filter((a) => a.data?.machines?.length === 1 && a.data.machines[0] === n.name);
  const move = n.apps.length ? `its ${plural(n.apps.length, "app")} start on the other machines` : "nothing runs on it alone";
  return `If it fails, ${move}${alone.length ? `; ${alone.map((a) => title(a.name)).join(", ")} ${alone.length === 1 ? "comes" : "come"} back from the newest backup` : ""}.`;
}

/** The site an app is kept in, if its placement names one (E-350). */
export const siteOf = (a: App) => (obj(obj(a.spec).placement).site as string | undefined) || "";
