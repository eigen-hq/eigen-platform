// An app without a logo gets a color of its own: always the same one for its
// name, from the same arc as everything else we draw. The colors themselves
// are --app-0 to --app-11 in blocks.css; none is red, which means trouble.
const HUES = 12;

const plain = (title: string) => title.replace(/[()]/g, "").trim();
export const key = (title: string) => plain(title).toLowerCase();

/** The color a name has by itself. */
export function own(title: string): number {
  let h = 2166136261;
  for (const c of key(title)) h = Math.imul(h ^ c.codePointAt(0)!, 16777619);
  return ((h ^ (h >>> 15)) >>> 0) % HUES;
}

/** Which of the colors each of these names has: its own, or the next one nobody has yet. */
export function shareOut(titles: string[]): Record<string, number> {
  const all: Record<string, number> = {}, taken = new Set<number>();
  for (const t of [...new Set(titles.map(key))].sort()) {
    let h = own(t);
    for (let i = 0; i < HUES && taken.has(h) && taken.size < HUES; i++) h = (h + 5) % HUES;
    taken.add(h);
    all[t] = h;
  }
  return all;
}

/** The same for apps that some pages know only by their technical name: both names have one color. */
export function shareAmong(apps: { name: string; title?: string }[]): Record<string, number> {
  const all = shareOut(apps.map((a) => a.title || a.name));
  for (const a of apps) for (const other of [a.name, a.name.replaceAll("-", " ")]) all[key(other)] ??= all[key(a.title || a.name)]!;
  return all;
}

/** The words an app's two letters come from: of two words their first ones, of one word its first two. */
export function letters(title: string): string {
  const words = plain(title).split(/\s+/);
  return words.length > 1 ? words.join(" ") : [...words[0]!].slice(0, 2).join(" ");
}
