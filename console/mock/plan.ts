// The plan of a new cell (E-680), for the mock: the API's rule over the words
// it has (internal/capability), so what one types here is read as on a cell.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { components } from "../src/lib/api/schema";
import { jobsWords } from "./capabilities.ts";
import { machines } from "./care.ts";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type Id = S["Capability"];
type Need = { id: Id; words: string[]; trade: boolean };

const source = readFileSync(fileURLToPath(new URL("../../internal/capability/company.go", import.meta.url)), "utf8");
const strings = (t: string) => [...t.matchAll(/"([^"]+)"/g)].map((m) => m[1]!);
const basics = strings(/var Basics = \[\]string\{([^}]*)\}/.exec(source)?.[1] ?? "") as Id[];
const trades = [...source.split("var trades")[1]!.split("\n}\n")[0]!.matchAll(/\{\[\]string\{([^}]*)\},\s*\[\]string\{([^}]*)\}\}/g)].map((m) => ({ words: strings(m[1]!), jobs: strings(m[2]!) as Id[] }));

type Token = { word: string; from: number; to: number };
const read = (t: string): Token[] => [...t.matchAll(/[\p{L}\p{Nd}]+/gu)].map((m) => ({ word: m[0].toLowerCase(), from: m.index, to: m.index + m[0].length }));
/** The parts of a text a phrase stands at; one that ends in * takes any ending. */
function found(text: string, all: Token[], phrase: string): { at: number; said: string }[] {
  const want = read(phrase).map((t) => t.word), stem = phrase.endsWith("*");
  if (!want.length) return [];
  return all.flatMap((_, i) => {
    const part = all.slice(i, i + want.length);
    const fits = part.length === want.length && part.every((t, k) => t.word === want[k] || (stem && k === want.length - 1 && t.word.startsWith(want[k]!)));
    return fits ? [{ at: i, said: text.slice(part[0]!.from, part.at(-1)!.to) }] : [];
  });
}
const longest = (said: string[]) => said.filter((a) => !said.some((b) => b.length > a.length && b.includes(a)));

export function needs(text: string): Need[] {
  const all = read(text);
  const said = jobsWords
    .flatMap(({ id, words }) => {
      const hits = words.flatMap((w) => found(text, all, w));
      return hits.length ? [{ id, at: Math.min(...hits.map((h) => h.at)), words: longest([...new Set(hits.map((h) => h.said))]) }] : [];
    })
    .sort((a, b) => a.at - b.at)
    .map(({ id, words }): Need => ({ id, words, trade: false }));
  for (const t of trades) {
    const hits = longest([...new Set(t.words.flatMap((w) => found(text, all, w).map((h) => h.said)))]);
    if (hits.length) for (const id of t.jobs) if (!said.some((n) => n.id === id)) said.push({ id, words: hits, trade: true });
  }
  return said;
}

const MB = 1024 ** 2;
const asks: Record<string, number> = { bookstack: 128, etherpad: 128, forgejo: 320, nextcloud: 512, office: 1024, "uptime-kuma": 128, umami: 256, memos: 64, vikunja: 64, hedgedoc: 192 };

/** The memory the machines have and what is left of it. MOCK_ROOM=small is a small server; one more machine brings 16 GB. */
export function memoryOf(c: Cell): { size: number; free: number } {
  const [size, free] = process.env.MOCK_ROOM === "small" ? [7.6, 1.2] : [15.6, 9.4], more = machines(c.nodes).length > c.nodes.length ? 15.6 : 0;
  return { size: (size + more) * 1024 * MB, free: (free + more) * 1024 * MB };
}

/** What of the cell itself goes with the apps (servicesOf in internal/api/setupplan.go). */
function servicesOf(apps: S["SetupPlan"]["apps"], extras: S["Extra"][], free: number): S["SetupPlan"]["services"] {
  let left = free - apps.reduce((n, a) => n + (a.fits ? a.memory : 0), 0);
  return extras.flatMap((x) => {
    const memory = { "malware-scan": 1536, "voice-input": 1024, "read-aloud": 256 }[x.name] * MB, fits = memory <= left;
    if (x.name === "malware-scan" && !apps.some((a) => a.name === "nextcloud")) return [];
    const recommended = x.mode !== "off" && (x.name === "malware-scan" || (x.name === "voice-input" && fits));
    if (fits && recommended) left -= memory;
    return [{ name: x.name, memory, fits, recommended, ...{
      "malware-scan": { title: "Malware scan", says: "Checks each file before anyone opens it.", why: "Files come in from outside, and one bad one is enough." },
      "voice-input": { title: "Voice input", says: "Say what you need instead of typing it.", why: "What you say is written down here and never leaves your cell." },
      "read-aloud": { title: "Read aloud", says: "Reads my answers to you.", why: "For anyone who would rather listen than read." },
    }[x.name] }];
  });
}

export function planOf(c: Cell, r: { about?: string; jobs?: Id[] }, extras: S["Extra"][]): S["SetupPlan"] {
  const title = (id: Id) => jobsWords.find((j) => j.id === id)!.title;
  const open: S["SetupNeed"][] = [];
  const add = (id: Id, because: S["SetupNeed"]["because"], words: string[] = []) => void (open.some((n) => n.capability === id) || open.push({ capability: id, title: title(id), words, because }));
  const said = needs(r.about ?? "");
  for (const n of said) if (!n.trade) add(n.id, "said", n.words);
  for (const id of r.jobs ?? []) add(id, "picked");
  for (const n of said) if (n.trade) add(n.id, "trade", n.words);
  const guess = !open.length;
  const entries = c.catalog.filter((e) => !e.perPerson && !c.apps.some((a) => a.name === e.name)), apps: S["SetupPlan"]["apps"] = [];
  // Where no app does any of it, the plan still begins with what nearly every company needs.
  if (!open.some((n) => entries.some((e) => e.capabilities.some((j) => j.capability === n.capability)))) for (const id of basics) add(id, "basic");

  const { size, free } = memoryOf(c);
  let left = free, rest = open;
  for (;;) {
    const does = (e: S["CatalogEntry"]) => rest.filter((n) => e.capabilities.some((j) => j.capability === n.capability));
    const memory = (e: S["CatalogEntry"]) => (asks[e.name] ?? 128) * MB;
    const best = entries.filter((e) => does(e).length).sort((a, b) => does(b).length - does(a).length || memory(a) - memory(b) || a.name.localeCompare(b.name))[0];
    if (!best) break;
    const fits = memory(best) <= left;
    if (fits) left -= memory(best);
    const mine = does(best);
    apps.push({ name: best.name, title: best.title, usedFor: best.usedFor, memory: memory(best), fits, for: mine });
    rest = rest.filter((n) => !mine.includes(n));
  }
  // In the order they were asked for.
  const at = (a: S["SetupPlan"]["apps"][number]) => Math.min(...a.for.map((n) => open.indexOf(n)));
  apps.sort((a, b) => at(a) - at(b));
  const named = rest.filter((n) => n.because === "said" || n.because === "picked"), own = (id: Id) => jobsWords.find((j) => j.id === id)?.cell;
  return {
    apps, services: servicesOf(apps, extras, free), guess, read: "rule", free, size,
    own: named.flatMap((n) => (own(n.capability) ? [{ ...n, because: n.because as "said" | "picked", says: own(n.capability)! }] : [])),
    gaps: named.filter((n) => !own(n.capability)),
  };
}
