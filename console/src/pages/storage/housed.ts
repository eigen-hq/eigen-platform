// The databases where they stand (E-1760): on which machine, how much room, and who uses each. Pure.
import type { components } from "../../lib/api/schema";

type S = components["schemas"];
type Db = S["Database"];
type Client = S["DatabaseClient"];
type App = S["App"];
/** A database where it stands (E-1760): who keeps data in it, how much room it has, and the machine it lies on. */
export type Housed = { db: Db; room: number; users: string[]; tools: Client[] };
export type House = { machine: string; second: string[]; dbs: Housed[] };

const GB = 2 ** 30;
/** "10Gi" as bytes; 0 for what is no amount. */
export const bytes = (q: string) => {
  const m = /^(\d+(?:\.\d+)?)(Ki|Mi|Gi|Ti)?$/.exec(q);
  return m ? Number(m[1]) * { Ki: 1024, Mi: 1024 ** 2, Gi: GB, Ti: 1024 * GB, "": 1 }[(m[2] ?? "") as "Ki" | "Mi" | "Gi" | "Ti" | ""] : 0;
};
/** The apps that share the database another one brings. */
const sharing = (name: string, apps: Pick<App, "name" | "spec">[]) => apps.filter((a) => (a.spec as { needs?: { sharedDatabase?: string } }).needs?.sharedDatabase === name).map((a) => a.name);
/** A database that stands by itself has no program that uses it. */
const alone = (a?: Pick<App, "spec">) => !!a && !Object.keys((a.spec as { source?: object }).source ?? {}).length;

/** Every database on the machine it lies on, the fullest machine first and in it the one that holds most first; `second` are those whose second copy lies there. */
export function housed(dbs: Db[], apps: Pick<App, "name" | "spec" | "data">[], clients: Client[], nodes: Pick<S["Node"], "name" | "apps">[] = []): House[] {
  const at = new Map<string, House>();
  const house = (m: string) => at.get(m) ?? at.set(m, { machine: m, second: [], dbs: [] }).get(m)!;
  for (const db of dbs) {
    const a = apps.find((x) => x.name === db.app), on = a?.data?.machines ?? [];
    // The cell says where it runs; else it is where its app is. The other machine that holds it has the second copy.
    const runs = nodes.filter((n) => n.apps.includes(db.app)).map((n) => n.name);
    const home = db.machine ?? on.find((m) => runs.includes(m)) ?? on[0] ?? runs[0] ?? (nodes.length === 1 ? nodes[0]!.name : "");
    house(home).dbs.push({ db, room: Math.max(bytes(db.room), db.size ?? 0), users: [...(alone(a) ? [] : [db.app]), ...sharing(db.app, apps)], tools: clients.filter((c) => c.app === db.app) });
    if (a?.data?.secondCopy === "On") for (const m of on.filter((x) => x !== home)) house(m).second.push(db.app);
  }
  for (const h of at.values()) h.dbs.sort((x, y) => (y.db.size ?? 0) - (x.db.size ?? 0) || y.room - x.room);
  return [...at.values()].sort((x, y) => y.dbs.length - x.dbs.length || x.machine.localeCompare(y.machine));
}
