// Room on the machines, for the mock: the API's one rule (POST /v0/room),
// what an install without room gets, and the installs that wait for it.
// MOCK_ROOM=small is a small server where not everything fits; one more
// machine, joined or booked, brings 16 GB.
import type { components } from "../src/lib/api/schema";
import { machines } from "./care.ts";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type Body = { apps?: { catalog?: string; name?: string }[]; services?: string[] };
const MB = 1024 ** 2, GB = 1024 * MB;
const memory: Record<string, number> = { bookstack: 128, etherpad: 128, forgejo: 320, nextcloud: 512, office: 1024, "uptime-kuma": 128, umami: 256, memos: 64, vikunja: 64, hedgedoc: 192 };
export const asks = (name: string) => (memory[name] ?? 128) * MB;
export const serves: Record<S["Extra"]["name"], { title: string; memory: number }> = {
  "malware-scan": { title: "Malware scan", memory: 1.5 * GB },
  "voice-input": { title: "Voice input", memory: GB },
  "read-aloud": { title: "Read aloud", memory: GB / 4 },
};
const small = process.env.MOCK_ROOM === "small";
const before = new Set<string>();

/** The memory the machines have and what is left of it. */
export function memoryOf(c: Cell): { size: number; free: number } {
  if (!before.size) for (const a of c.sample ? [{ name: "-" }] : c.apps) before.add(a.name);
  const more = machines(c.nodes).length > c.nodes.length ? 15.6 * GB : 0;
  const took = c.apps.reduce((n, a) => n + (before.has(a.name) ? 0 : asks(a.name)), 0);
  const all = c.nodes.filter((n) => n.ready && !n.leaving).reduce((n, x) => n + x.memory, 0);
  const [size, free] = small ? [7.6 * GB, 1.2 * GB] : c.sample ? [15.6 * GB, 9.4 * GB] : [all, 0.45 * all];
  return { size: size + more, free: Math.max(0, free + more - took) };
}

export const big = (b: number) => (b >= GB ? `${+(b / GB).toFixed(1)} GB` : `${Math.round(b / MB)} MB`);

export function weigh(c: Cell, body: Body): S["RoomCheck"] {
  const { free } = memoryOf(c);
  let left = free;
  const wishes = [
    ...(body.apps ?? []).map((a) => {
      const name = a.catalog ?? a.name ?? "", e = c.catalog.find((x) => x.name === name);
      return { name, title: e?.usedFor || e?.title || name, kind: "app" as const, memory: asks(name) };
    }),
    ...(body.services ?? []).map((name) => ({ name, kind: "service" as const, ...serves[name as S["Extra"]["name"]] })),
  ].map((w): S["RoomCheck"]["wishes"][number] => {
    if (w.memory > left) return { ...w, fits: "no", code: "memory", why: `It needs ${big(w.memory)} of memory; ${big(left)} ${left < free ? "would be left beside the rest" : left ? "are free" : "is free"}.` };
    left -= w.memory;
    return { ...w, fits: "yes" };
  });
  return { free: { memory: free }, wishes, ways: wishes.some((w) => w.fits === "no") ? ways(c) : [] };
}

export function ways(c: Cell): S["RoomWay"][] {
  const most = c.apps.filter((a) => !a.owner && a.phase === "Paused")[0];
  return [
    process.env.MOCK_HOSTED ? { kind: "book", text: "Book one more machine", operation: "bookMachine", memory: 16 * GB, price: 59, currency: "EUR" } : { kind: "connect", text: "Connect one more server", operation: "addNode", memory: 16 * GB },
    ...(most ? [{ kind: "remove" as const, text: `Remove ${most.title || most.name}`, operation: "removeApp", target: most.name, memory: asks(most.name) }] : []),
  ];
}
