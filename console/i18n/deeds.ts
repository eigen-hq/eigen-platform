// What each operation that changes something does, as the platform says it
// before a person's yes: the phrases of told.ts, made whole, so that they
// stand in one place. The words command writes them to internal/say/deeds,
// and the platform fills the names in.
import { readFileSync } from "node:fs";

type Told = Omit<typeof import("../src/lib/told.ts"), "TOOK_BACK"> & { TOOK_BACK: string };
const OUT = new URL("../../internal/say/deeds/", import.meta.url).pathname;

/** The operations of the contract, those that only read apart. */
export function operations(): { read: string[]; change: string[] } {
  const ops: { read: string[]; change: string[] } = { read: [], change: [] };
  let method = "";
  for (const l of readFileSync(new URL("../../api/openapi.yaml", import.meta.url), "utf8").split("\n")) {
    method = /^ {4}(get|post|put|patch|delete):$/.exec(l)?.[1] ?? method;
    const op = /^ {6}operationId: (\w+)/.exec(l)?.[1];
    if (op) ops[method === "get" ? "read" : "change"].push(op);
  }
  return ops;
}

/** What may go without a name in a phrase, and what never does. */
function names(phrase: string): { free: string[]; bound: string[] } {
  const [free, bound] = [new Set<string>(), new Set<string>()];
  for (const [piece] of phrase.matchAll(/\[[^\]]*\]|\{[^}]*\}/g)) {
    const [, name, , instead] = /\{(\w+)(\|([^}]*))?\}/.exec(piece)!;
    (piece[0] === "[" || instead !== undefined || name === "on" ? free : bound).add(name!);
  }
  return { free: [...free], bound: [...bound] };
}

/** A phrase as a line with these names in it, each as {name}. */
function line(phrase: string, has: readonly string[], told: Told, own: (out: string) => string): string {
  let out = "";
  for (const piece of phrase.split(/(\[[^\]]*\]|\{[^}]*\})/)) {
    const m = /\{(\w+)(?:\|([^}]*))?\}/.exec(piece);
    if (!m) out += piece;
    else if (piece[0] !== "[") out += has.includes(m[1]!) ? `{${m[1]}}` : (m[2] ?? told.whole(out));
    else if (has.includes(m[1]!)) out += piece.slice(1, -1);
  }
  // The record tells of somebody, this asks the person themselves.
  out = own(out);
  return out.charAt(0).toUpperCase() + out.slice(1);
}

const OWN: Record<string, (out: string) => string> = { en: (out) => out.replace(/\btheir\b/g, "your").replace(/\bthem\b/g, "you") };

/** Every way of `of` things to be there or not, all of them first. */
const ways = (of: readonly string[]): string[][] => of.reduce<string[][]>((all, x) => [...all.map((w) => [...w, x]), ...all], [[]]);

/** The files as they should be, by their path: the lines of each language in the same order. */
export async function deeds(): Promise<Map<string, string>> {
  const all: Record<string, Told> = { en: await import("../src/lib/told.ts"), de: await import("./de/lib/told.ts") };
  const { change } = operations();
  return new Map(
    Object.entries(all).map(([lang, told]) => {
      const out = change.filter((op) => op in all.en!.TOLD && op in all.de!.TOLD).sort().flatMap((op) => {
        const { free, bound } = names(all.en!.TOLD[op]!);
        return [op, ...ways(free).map((has) => `  ${line(told.TOLD[op]!, [...bound, ...has], told, OWN[lang] ?? ((x) => x))}`)];
      });
      return [`${OUT}${lang}.txt`, `// Written by \`npm run words\` in console from told.ts. Change the words there.\n${out.join("\n")}\n`];
    }),
  );
}
