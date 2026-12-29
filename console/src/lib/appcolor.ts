// An app without a logo gets a color of its own: always the same one for its
// name, from the same arc as everything else we draw. The colors themselves
// are --app-0 to --app-7 in blocks.css; none is red, which means trouble.
const HUES = 8;

const plain = (title: string) => title.replace(/[()]/g, "").trim();

/** Which of the colors a name has. */
export function hueOf(title: string): number {
  let h = 2166136261;
  for (const c of plain(title).toLowerCase()) h = Math.imul(h ^ c.codePointAt(0)!, 16777619);
  return ((h ^ (h >>> 15)) >>> 0) % HUES;
}

/** The words an app's two letters come from: of two words their first ones, of one word its first two. */
export function letters(title: string): string {
  const words = plain(title).split(/\s+/);
  return words.length > 1 ? words.join(" ") : [...words[0]!].slice(0, 2).join(" ");
}
