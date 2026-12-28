// Puts the words of another language in the place of a file's texts.
import ts from "typescript";
import { find, names as namesOf, type Tag, type Text } from "./find.ts";
import type { Words } from "./words.ts";

export type Put = {
  code: string;
  /** The keys of the file's texts, in their order. */
  keys: string[];
  /** Those without words. */
  missing: string[];
  /** Words that do not fit their text, and why. */
  wrong: { key: string; why: string }[];
  /** Words for a text the code also compares with. */
  compared: string[];
};

/**
 * A file in another language. own are its words, common those for every file, locale how it writes numbers and dates.
 * With when, a condition such as "globalThis.german", the file holds both: each text stands there twice, and the condition picks one as the page runs.
 */
export function put(file: string, code: string, own: Words, common: Words, locale: string, enums: ReadonlySet<string>, when?: string): Put {
  const { texts, doubts, locales, compared } = find(file, code, enums);
  const out: Put = { code: "", keys: [], missing: [], wrong: [], compared: [] };
  type Change = { start: number; end: number; to: (piece: (start: number, end: number) => string) => string };
  const changes: Change[] = [];
  /** Puts the words in: in the place of the text, or beside it. */
  const change = (t: { start: number; end: number; quote: string; as?: Text["as"]; tags?: Tag[] }, words: (piece: Change["to"] extends (p: infer P) => string ? P : never) => string) => {
    if (!when) return changes.push({ start: t.start, end: t.end, to: words });
    if (t.as === "run") {
      const tags = t.tags!.toSorted((a, b) => a.start - b.start);
      // The attributes of its tags have words of their own, in either language.
      const was = (piece: (start: number, end: number) => string) => tags.reduce(([s, at], g) => [s + code.slice(at, g.start) + piece(g.start, g.end), g.end] as const, ["", t.start] as readonly [string, number]);
      return changes.push({ start: t.start, end: t.end, to: (piece) => { const [s, at] = was(piece); return `{#if ${when}}${words(piece)}{:else}${s}${code.slice(at, t.end)}{/if}`; } });
    }
    // An attribute becomes an expression inside its quotes.
    if (!t.quote) return changes.push({ start: t.start, end: t.end, to: (piece) => `{${when} ? ${template(words(piece))} : ${template(code.slice(t.start, t.end))}}` });
    // A literal is taken with its quotes, and keeps the space at its ends.
    let [from, till] = [t.start, t.end];
    while (code[from - 1] !== t.quote) from--;
    while (code[till] !== t.quote) till++;
    return changes.push({ start: from - 1, end: till + 1, to: (piece) => `(${when} ? ${code.slice(from - 1, t.start)}${words(piece)}${code.slice(t.end, till + 1)} : ${code.slice(from - 1, till + 1)})` });
  };
  for (const l of locales) change({ ...l, quote: code[l.start - 1]! }, () => locale);
  const names = namesOf(file, code);

  for (const t of texts) {
    out.keys.push(t.key);
    const said = own.get(t.key) ?? common.get(t.key);
    if (said === undefined || said === "?") out.missing.push(t.key);
    if (said === undefined || said === "?" || said === "=") continue;
    if (t.quote && compared.has(t.key)) out.compared.push(t.key);
    const w = wrong(t, said, names);
    if (w) out.wrong.push({ key: t.key, why: w });
    else change(t, (piece) => apart(t.key, t.as === "run" ? run(said, t.tags, piece) : quoted(said, t.quote)));
  }
  // A doubtful word is a text once it has words.
  for (const d of doubts) {
    const said = own.get(d.key);
    if (said === undefined) continue;
    out.keys.push(d.key);
    if (said !== "=" && said !== "?") change(d, () => quoted(said, d.quote));
  }

  changes.sort((a, b) => a.start - b.start || b.end - a.end);
  // What stands inside a run (the attributes of its tags) is put in with the tag.
  const piece = (start: number, end: number): string => {
    let [s, at] = ["", start];
    for (const c of changes) {
      if (c.start < at || c.end > end) continue;
      s += code.slice(at, c.start) + c.to(piece);
      at = c.end;
    }
    return s + code.slice(at, end);
  };
  out.code = piece(0, code.length);
  return out;
}

/** What stands between the quotes of an attribute, as a template literal: Up to {n} is `Up to ${n}`. */
function template(said: string): string {
  let out = "";
  for (let i = 0; i < said.length; ) {
    const end = said[i] === "{" ? closing(said, i) : i + 1;
    out += end > i + 1 ? `$${said.slice(i, end)}` : /[`\\$]/.test(said[i]!) ? `\\${said[i]}` : said[i];
    i = end;
  }
  return `\`${out.replaceAll("&amp;", "&").replaceAll("&quot;", '"').replaceAll("&nbsp;", "\u00a0")}\``;
}

/** A text that starts with a comma (", and 2 more") stands right behind a word: words that start without one get the space between. */
const apart = (key: string, said: string) => (/^[,.;:]/.test(key) && /^[^\s,.;:!?)]/.test(said) ? ` ${said}` : said);

/** Words between the quotes of a literal. */
const quoted = (said: string, quote: string) => (quote === '"' || quote === "'" ? said.replaceAll(new RegExp(`\\\\(?!n)|${quote}`, "g"), (x) => `\\${x}`) : said);

type Token = { text: string } | { tag: string; nth?: number };
/** The words of a run in pieces: its tags, and what is between them. */
function tokens(said: string): Token[] {
  const out: Token[] = [];
  let text = "";
  for (let i = 0; i < said.length; ) {
    if (said[i] === "{") {
      const end = closing(said, i);
      text += said.slice(i, end);
      i = end;
      continue;
    }
    const tag = /^<(\/?)([A-Za-z][\w.]*)(?::(\d+))?(\/?)>/.exec(said.slice(i));
    if (tag) {
      if (text) out.push({ text });
      text = "";
      out.push({ tag: `<${tag[1]}${tag[2]}${tag[4]}>`, nth: tag[3] ? Number(tag[3]) : undefined });
      i += tag[0].length;
    } else text += said[i++];
  }
  if (text) out.push({ text });
  return out;
}
/** Where the bracket that opens at i closes. */
function closing(s: string, i: number): number {
  let deep = 0;
  for (let quote = ""; i < s.length; i++) {
    const c = s[i]!;
    if (quote) {
      if (c === "\\") i++;
      else if (c === quote) quote = "";
      else if (quote === "`" && c === "$" && s[i + 1] === "{") i = closing(s, i + 1) - 1;
    } else if (c === '"' || c === "'" || c === "`") quote = c;
    else if (c === "{") deep++;
    else if (c === "}" && !--deep) return i + 1;
  }
  return s.length;
}

function run(said: string, tags: Tag[], piece: (start: number, end: number) => string): string {
  const seen = new Map<string, number>();
  return tokens(said)
    .map((t) => {
      if ("text" in t) return t.text;
      const same = tags.filter((x) => x.name === t.tag);
      if (t.tag.startsWith("</")) return same[0] ? piece(same[0].start, same[0].end) : "";
      const nth = t.nth ?? (seen.get(t.tag) ?? 0) + 1;
      seen.set(t.tag, nth);
      const it = same[nth - 1]!;
      return piece(it.start, it.end);
    })
    .join("");
}

/** The names a piece of source stands for by itself: {name}, ${a.b}. */
const values = (s: string) => new Set([...s.matchAll(/\{([\w.!?]+)\}/g)].map((m) => m[1]!));

/** The code in the words: what stands between { and }, without the {#if and {:else if around a condition. */
function codeIn(said: string): string[] {
  const out: string[] = [];
  for (let i = 0; i < said.length; i++) {
    if (said[i] !== "{") continue;
    const end = closing(said, i);
    out.push(said.slice(i + 1, end - 1).replace(/^(#if|#each|:else if|@render|@html|@const)\s|^(:else|\/if|\/each)$/, ""));
    i = end - 1;
  }
  return out.filter((c) => c.trim());
}
const GLOBAL = new Set(["Date", "Intl", "Math", "Number", "String", "undefined"]);
/** A name in the words' code that the file does not know: it would only fail when a person opens the page. */
function stranger(said: string, names: ReadonlySet<string>): string | undefined {
  for (const c of codeIn(said)) {
    const own = new Set<string>(), used: string[] = [];
    const walk = (n: ts.Node): void => {
      if (ts.isTypeNode(n)) return;
      if (ts.isParameter(n) && ts.isIdentifier(n.name)) own.add(n.name.text);
      const p = n.parent;
      if (ts.isIdentifier(n) && !(p && ((ts.isPropertyAccessExpression(p) && p.name === n) || (ts.isPropertyAssignment(p) && p.name === n)))) used.push(n.text);
      ts.forEachChild(n, walk);
    };
    walk(ts.createSourceFile("x.ts", `(${c})`, ts.ScriptTarget.Latest, true));
    const odd = used.find((x) => !names.has(x) && !own.has(x) && !GLOBAL.has(x));
    if (odd) return odd;
  }
  return undefined;
}

/** What the code in a text says itself, of two words and more: {n ? "at this pace" : ""}. */
function inner(text: string): Set<string> {
  const out = new Set<string>();
  for (const c of codeIn(text)) {
    const walk = (n: ts.Node): void => {
      if ((ts.isStringLiteralLike(n) || ts.isTemplateHead(n) || ts.isTemplateMiddleOrTemplateTail(n)) && /\p{L}+[ ,]+\p{L}+/u.test(n.text)) out.add(n.text);
      ts.forEachChild(n, walk);
    };
    walk(ts.createSourceFile("x.ts", `(${c})`, ts.ScriptTarget.Latest, true));
  }
  return out;
}

/** What is wrong with the words of a text. */
function wrong(t: Text, said: string, names: ReadonlySet<string>): string {
  for (const v of values(t.key)) if (!said.includes(v)) return `{${v}} is missing`;
  const odd = t.as === "string" ? undefined : stranger(said, names);
  if (odd) return `the file knows no ${odd}`;
  if (t.as !== "string") {
    const was = inner(t.key), left = [...inner(said)].find((x) => was.has(x));
    if (left) return `inside it still says "${left.trim()}"`;
  }
  if (t.as !== "run") return "";
  const count = (names: string[]) => [...new Set(names)].sort().map((n) => `${names.filter((x) => x === n).length} ${n}`).join(", ");
  const has = count(tokens(said).flatMap((x) => ("tag" in x ? [x.tag] : [])));
  const wants = count(t.tags.map((x) => x.name));
  return has === wants ? "" : `its tags are ${wants || "none"}, the words have ${has || "none"}`;
}
