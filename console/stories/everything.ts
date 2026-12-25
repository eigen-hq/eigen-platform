// Everything the platform tells anybody: each way to read something, asked
// as one person after the other.
import { readFileSync } from "node:fs";

type Answer = { status(): number; text(): Promise<string> };
type Asks = (path: string) => Promise<Answer>;

/** Every way to read something, by its operation, as api/openapi.yaml lists them; what tells as things happen has no end and is left out. */
export const reads = (() => {
  const all = new Map<string, string>();
  let path = "", last = "", reading = false;
  for (const line of readFileSync(new URL("../../api/openapi.yaml", import.meta.url), "utf8").split("\n")) {
    if (/^\S/.test(line)) path = "";
    else if (/^ {2}\//.test(line)) [path, reading] = [line.trim().slice(0, -1), false];
    else if (/^ {4}\w+:/.test(line)) reading = line === "    get:";
    else if (path && reading && line.startsWith("      operationId: ")) all.set((last = line.slice(19)), path);
    else if (reading && line.includes("text/event-stream")) all.delete(last);
  }
  return all;
})();

/** The names that stand in the paths' braces, by the path before them: of what is there, what carries the mark first, as somebody is told who may see it all. */
export async function names(asks: Asks, mark: string): Promise<Map<string, string>> {
  const out = new Map<string, string>();
  for (const path of reads.values()) {
    let real = "";
    for (const part of path.slice(1).split("/")) {
      if (!part.startsWith("{")) {
        real += `/${part}`;
        continue;
      }
      if (!out.has(real)) {
        const answer = await asks(real);
        const said = answer.status() === 200 ? (JSON.parse(await answer.text()) as unknown) : [];
        const items = (Array.isArray(said) ? said : (Object.values(said ?? {}).find(Array.isArray) ?? [])) as Record<string, unknown>[];
        const item = items.find((i) => JSON.stringify(i).includes(mark)) ?? items[0];
        out.set(real, String(item?.username ?? item?.name ?? item?.id ?? "none"));
      }
      real += `/${encodeURIComponent(out.get(real)!)}`;
    }
  }
  return out;
}

/** What stands in the braces of one path. */
export function filled(path: string, names: Map<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  let real = "";
  for (const part of path.slice(1).split("/")) {
    if (part.startsWith("{")) out[part.slice(1, -1)] = names.get(real) ?? "none";
    real += `/${part.startsWith("{") ? encodeURIComponent(names.get(real) ?? "none") : part}`;
  }
  return out;
}

/** What somebody is told, by operation, when they ask for everything and look for a word in it. */
export async function told(asks: Asks, names: Map<string, string>, word: string): Promise<Map<string, { status: number; text: string }>> {
  const out = new Map<string, { status: number; text: string }>();
  const todo = [...reads];
  const query = new URLSearchParams({ q: word, for: word, name: word, since: "2026-01-01T00:00:00Z", limit: "20" });
  const work = async () => {
    for (let next = todo.shift(); next; next = todo.shift()) {
      const [op, path] = next, parts = filled(path, names);
      const answer = await asks(`${path.replace(/\{(\w+)\}/g, (_, p: string) => encodeURIComponent(parts[p]!))}?${query}`);
      out.set(op, { status: answer.status(), text: await answer.text() });
    }
  };
  await Promise.all([1, 2, 3, 4, 5, 6].map(work));
  return out;
}
