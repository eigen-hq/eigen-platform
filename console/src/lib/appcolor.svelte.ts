// An app without a logo gets a color of its own: always the same one for its
// name, from the same arc as everything else we draw. The colors themselves
// are --app-0 to --app-11 in blocks.css; none is red, which means trouble.
const HUES = 12;

const plain = (title: string) => title.replace(/[()]/g, "").trim();
const key = (title: string) => plain(title).toLowerCase();

function own(title: string): number {
  let h = 2166136261;
  for (const c of key(title)) h = Math.imul(h ^ c.codePointAt(0)!, 16777619);
  return ((h ^ (h >>> 15)) >>> 0) % HUES;
}

// Two apps that would share a color take the next free one, as long as there
// is one. Kept in the browser, so nothing changes its color while a page loads.
const KEPT = "app-colors";
function kept(): Record<string, number> {
  try {
    return (JSON.parse(localStorage.getItem(KEPT) ?? "{}") as Record<string, number>) ?? {};
  } catch {
    return {};
  }
}
let given = $state.raw<Record<string, number>>(kept());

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

/** The cell's apps without a logo, as soon as they are known. */
export function settle(titles: string[]) {
  const next = shareOut(titles), said = JSON.stringify(next);
  if (said === JSON.stringify(given)) return;
  given = next;
  try {
    localStorage.setItem(KEPT, said);
  } catch {
    // Without a store the colors are worked out again on the next page.
  }
}

/** Which of the colors a name has. */
export const hueOf = (title: string): number => given[key(title)] ?? own(title);

/** The words an app's two letters come from: of two words their first ones, of one word its first two. */
export function letters(title: string): string {
  const words = plain(title).split(/\s+/);
  return words.length > 1 ? words.join(" ") : [...words[0]!].slice(0, 2).join(" ");
}
