// The glossary's words as data (E-552), apart from the store that loads
// them, so node can check them.

export type Term = { word: string; says: string; re: RegExp };

// Words everyone knows stay plain: the design explains technical words
// only (a second factor, a certificate), never "app" or "team".
const PLAIN = new Set(["Admin", "Agent", "App", "Ask box", "Assistant", "Audit log", "Auditor", "Backup", "Catalog", "Cell", "Change", "Change log", "Console", "Department", "Group", "Machine", "Manager", "Personal app", "Restore", "Role", "Task", "Team", "Viewer", "Warning"]);

/** Turns the guide's glossary lines into terms. */
export function parse(md: string): Term[] {
  const out: Term[] = [];
  for (const line of md.split("\n")) {
    const m = /^- ([^:]{2,40}): (.+)$/.exec(line.trim());
    if (!m || PLAIN.has(m[1]!)) continue;
    const says = m[2]!.replace(/\s*\(Guide: [^)]*\)/, "").replace(/`/g, "");
    const w = m[1]!.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    out.push({ word: m[1]!, says, re: new RegExp(`\\b${w}s?\\b`, "i") });
  }
  return out;
}

/**
 * Splits text into plain pieces and the first mention of each term. seen
 * holds which piece of text claimed a word, so the same piece keeps its
 * mark when it is drawn again.
 */
export function pieces(text: string, list: Term[], seen: Map<string, object>, owner: object): { text: string; term?: Term }[] {
  for (const t of list) {
    const by = seen.get(t.word);
    if (by && by !== owner) continue;
    const m = t.re.exec(text);
    if (!m) continue;
    seen.set(t.word, owner);
    return [{ text: text.slice(0, m.index) }, { text: m[0], term: t }, ...pieces(text.slice(m.index + m[0].length), list.filter((x) => x !== t), seen, owner)].filter((p) => p.text);
  }
  return [{ text }];
}
