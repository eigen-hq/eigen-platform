// What pages.mjs and shots.mjs both read out of a guide page.
export const LANGS = { en: { dir: "", domain: "cell.example.com" }, de: { dir: "de", domain: "cloud.example.com" } };

const OPENS = /`https:\/\/console\.(?:\{\{domain\}\}|[a-z.]+)(\/[a-z/-]*)?`/;

const PRESS = /(?<=\b(?:press|pick|choose|open|or|and|auf|klicke|öffne|wähle|oder|und) )\*\*([^*]+)\*\*/gi;

/** The first step that opens a page of the console: the line, the page, and what the list it stands in tells one to press. */
export function firstSteps(text) {
  const lines = text.split("\n");
  const i = lines.findIndex((l) => /^\d+\. /.test(l) && OPENS.test(l));
  if (i < 0) return undefined;
  let to = i;
  while (to < lines.length && !lines[to].startsWith("## ")) to++;
  const list = lines.slice(i, to).filter((l) => /^\d+\. /.test(l));
  // Another page opens: what comes after it is not on this picture.
  const next = list.findIndex((l, n) => n > 0 && OPENS.test(l));
  const here = next < 0 ? list : list.slice(0, next);
  // "press **Invite someone**", not a heading or a result that is named on the way.
  const labels = here.slice(0, 2).flatMap((l) => [...l.matchAll(PRESS)].map((m) => m[1])).filter((l) => l.length > 5);
  return { line: lines[i], route: OPENS.exec(lines[i])[1] ?? "/", labels };
}
