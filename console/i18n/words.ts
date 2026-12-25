// The words of another language, one file per source file:
//
//   i18n/de/pages/backups/Backups.svelte.txt
//
//   Checking {place.target} before it holds a copy …
//     {place.target} wird geprüft, bevor dort eine Kopie liegt …
//
//   [tag] copying
//     wird kopiert
//
// A text of the source, white space as one space, and below it, two spaces
// in, what stands in its place. That is source again: it holds the same
// expressions and the same tags (without their attributes), in the order the
// language wants, and may choose its own forms, such as
// {n === 1 ? "Rechner" : "Rechnern"}. "=" leaves the text as it is, because
// nobody reads it or it is the same word. "?" waits for its words, and people
// read English until then. A lone word the code may know as a name says where
// it stands: [tag]. Words of common.txt hold in every file that has none.
// A text that starts with a comma may lose it: ", and {n} more" is "und {n} weitere".
export type Words = Map<string, string>;

export function read(text: string, file: string): Words {
  const words: Words = new Map();
  let key: string | undefined;
  text.split("\n").forEach((line, i) => {
    if (!line.trim() || line.startsWith("// ")) return;
    const bad = (why: string) => new Error(`${file}:${i + 1}: ${why}`);
    if (!line.startsWith("  ")) {
      if (key !== undefined) throw bad(`"${key}" has no words below it`);
      if (words.has(line)) throw bad(`"${line}" stands here twice`);
      key = line.trimEnd();
    } else {
      if (key === undefined) throw bad("these words belong to no text");
      words.set(key, line.trim());
      key = undefined;
    }
  });
  if (key !== undefined) throw new Error(`${file}: "${key}" has no words below it`);
  return words;
}

export const write = (words: Words): string => [...words].map(([key, said]) => `${key}\n  ${said}\n`).join("\n");
