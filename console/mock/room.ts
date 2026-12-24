// Room on the machines, for the mock: the API's one rule (POST /v0/room),
// what an install without room gets, and the installs that wait for it.
// MOCK_ROOM=1.2 is a small server of 8 GB with so many free; one more
// machine, joined or booked, brings 16 GB.
import type { components } from "../src/lib/api/schema";
import { machines } from "./care.ts";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type Body = { apps?: { catalog?: string; copyOf?: string; name?: string }[]; services?: string[] };
const MB = 1024 ** 2, GB = 1024 * MB;
const memory: Record<string, number> = { crm: 48, hr: 48, bookstack: 128, etherpad: 128, forgejo: 320, nextcloud: 512, office: 1024, "uptime-kuma": 128, umami: 256, langfuse: 2304, memos: 64, service: 48, vikunja: 64, documenso: 512, kaneo: 256, listmonk: 72, paperless: 768, penpot: 1472, vaultwarden: 64, erp: 48, erpnext: 1248, hedgedoc: 192 };
export const asks = (name: string) => (memory[name] ?? 128) * MB;
export const serves: Record<S["Extra"]["name"], { title: string; memory: number }> = {
  "malware-scan": { title: "Malware scan", memory: 1.5 * GB },
  "voice-input": { title: "Voice input", memory: GB },
  "read-aloud": { title: "Reading aloud", memory: GB / 4 },
};
/** What the cell's own mail server takes once it starts (E-797). */
const mail = 272 * MB;
const small = Number(process.env.MOCK_ROOM);
const before = new Set<string>();

/** The memory the machines have and what is left of it. */
export function memoryOf(c: Cell): { size: number; free: number } {
  if (!before.size) for (const a of c.sample ? [{ name: "-" }] : c.apps) before.add(a.name);
  const more = machines(c.nodes).length > c.nodes.length ? 15.6 * GB : 0;
  const took = c.apps.reduce((n, a) => n + (before.has(a.name) ? 0 : asks(a.name)), 0);
  const all = c.nodes.filter((n) => n.ready && !n.leaving).reduce((n, x) => n + x.memory, 0);
  const [size, free] = small ? [7.6 * GB, small * GB] : c.sample ? [15.6 * GB, 9.4 * GB] : [all, 0.45 * all];
  return { size: size + more, free: Math.max(0, free + more - took) };
}

const big = (b: number) => (b >= GB ? `${+(b / GB).toFixed(1)} GB` : `${Math.round(b / MB)} MB`);

export function weigh(c: Cell, body: Body): S["RoomCheck"] {
  const { size, free } = memoryOf(c);
  let left = free;
  const wishes = [
    ...(body.apps ?? []).map((a) => {
      const name = a.catalog ?? a.copyOf ?? a.name ?? "", e = c.catalog.find((x) => x.name === name);
      if (a.copyOf) return { name: `${name}-copy`, title: `${c.apps.find((x) => x.name === name)?.title || name} (copy)`, kind: "app" as const, memory: asks(name) };
      return { name, title: e?.usedFor || e?.title || name, kind: "app" as const, memory: asks(name) };
    }),
    ...(body.services ?? []).map((name) => ({ name, kind: "service" as const, ...(name === "mail" ? { title: "Mail server", memory: c.mail.ownServer?.asleep ? mail : 0 } : serves[name as S["Extra"]["name"]]) })),
  ].map((w): S["RoomCheck"]["wishes"][number] => {
    if (w.kind === "service" && w.name === "mail" && w.memory > left) return { ...w, fits: "no", code: "first-machine", why: `The mail server starts when somebody needs it and takes ${big(w.memory)} of memory on the first machine, which has ${big(left)} free.` };
    if (w.memory > left) return { ...w, fits: "no", code: "memory", why: `It needs ${big(w.memory)} of memory, and ${big(left)} is free.` };
    // A service of the cell leaves a fifth free for the apps.
    if (w.kind === "service" && w.name !== "mail" && left - w.memory < size / 5) return { ...w, fits: "no", code: "spare", why: "It would leave less than a fifth of the memory free, which the apps need when they get busy." };
    left -= w.memory;
    return { ...w, fits: "yes" };
  });
  return { size: { memory: size }, free: { memory: free }, wishes, ways: wishes.some((w) => w.fits === "no") ? ways(c, wishes.some((w) => w.fits === "no" && w.code !== "first-machine"), body.apps?.[0]?.copyOf) : [] };
}

/** What a wait for room is about: an install of the catalog or a copy (E-909). */
export const wishOf = (w: S["ChangeRequest"]) => (w.app.endsWith("-copy") ? { copyOf: w.app.replace(/-copy$/, "") } : { catalog: w.app });

/** What makes room; no machine where only the first one counts. */
export function ways(c: Cell, machine = true, copyOf = ""): S["RoomWay"][] {
  const idle = c.apps.filter((a) => !a.owner && a.phase === "Ready" && a.name !== "nextcloud" && a.name !== copyOf)[0];
  return [
    ...(!machine ? [] : [process.env.MOCK_HOSTED ? { kind: "book", text: "Book one more machine, from about 59.00 EUR a month", operation: "bookMachine", memory: 3 * GB, price: 59, currency: "EUR" } : { kind: "connect", text: "Connect a server of your own with at least 3 GB of memory", operation: "createJoin", memory: 3 * GB }] satisfies S["RoomWay"][]),
    ...(idle ? [{ kind: "pause" as const, text: `Pause ${idle.title || idle.name} while nobody needs it. Its data stays, and it frees ${big(asks(idle.name))}`, operation: "updateApp", target: idle.name, memory: asks(idle.name) }] : []),
  ];
}

/** What a step of the install of name lacks on the first machine (E-912). */
export function stepWaits(c: Cell, name: string): S["RoomCheck"] {
  const need = 512 * MB, free = 180 * MB;
  return {
    size: { memory: 7.6 * GB }, free: { memory: free },
    wishes: [{ name, kind: "step", memory: need, fits: "no", code: "first-machine", why: `Its next step needs ${big(need)} of memory for a while on the first machine, which has ${big(free)} free.` }],
    ways: ways(c, false).map((w) => ({ ...w, memory: need, text: w.text.replace(/frees .*$/, `frees ${big(need)}`) })),
  };
}
