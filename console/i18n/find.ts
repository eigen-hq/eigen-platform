// Finds what a person reads in a source file of the console: the runs of text
// in its markup, its attributes, and the texts its code builds. The build puts
// another language in their place (plugin.ts). Only what stands in the source
// is ever a text here, so a name, a message or an answer that comes from the
// API stays as people and apps wrote it.
import { parse, type AST } from "svelte/compiler";
import ts from "typescript";

/**
 * One text of a file, from start to end in its source.
 * run: markup, with the expressions and the elements inside the sentence.
 * raw: a template literal or an attribute with expressions, between its quotes.
 * string: a plain string, between its quotes.
 */
export type Text = { start: number; end: number; key: string; as: "run" | "raw" | "string"; quote: string; tags: Tag[] };
/** A tag inside a run, as its key has it, and where it is in the source. */
export type Tag = { name: string; start: number; end: number };
/** A word that a person may read or that only the code knows; where it stands says more than the word. */
export type Doubt = { key: string; start: number; end: number; quote: string };
export type Found = {
  texts: Text[];
  doubts: Doubt[];
  /** The language a date, a number or a list is written in. */
  locales: { start: number; end: number }[];
  /** What the code compares with: a text among them would never be equal again. */
  compared: Set<string>;
};

type Node = AST.SvelteNode & { start: number; end: number };
type Span = { start: number; end: number };

const letters = (s: string) => /\p{L}{2,}/u.test(s);
/** White space as one space, as a browser shows it. */
export const flat = (s: string) => s.replace(/\s+/g, " ").trim();
/** A template literal keeps its line breaks. */
const lines = (s: string) => s.trim().replace(/[^\S\n]*\n[^\S\n]*/g, "\\n").replace(/\s+/g, " ");

// Elements that stand inside a sentence.
const INLINE = new Set("a abbr b bdi br button code em i kbd mark q s small span strong sub sup time u".split(" "));
// The attributes of an element that a browser or a screen reader reads out.
const READ = /^(title|placeholder|alt|label|aria-(label|description|roledescription|valuetext|placeholder)|data-(label|title|text|say|note))$/;
// Properties, attributes and functions that a lone word is a text for.
const SAID = new Set("about again alt answer ask back body button caption cap counted ds doing did empty errors gone head hint join label line link long meta more name no note now once out plain placeholder plural question reason said say says sentence short sub statement sum tag tags text texts tip title told unit was way what when where who why word words yes".split(" "));
// Those that never hold one, and those where a lone word is a name.
const NEVER = new Set("animation background border class classes color cursor d dashoffset easing fill filter font gradient href icon mask path points rel src stroke style transform transition url viewBox width height z".split(" "));
const NAMED = new Set("id key kind role target type".split(" "));
// Functions of an object that take names of the code, and those that stand alone: a sign() or has() of ours is neither.
const NAMES = /^(GET|POST|PUT|PATCH|DELETE|HEAD|querySelector(All)?|closest|matches|getElementById|getElementsBy\w+|(add|remove)EventListener|(get|set|has|remove|toggle)Attribute|createElement(NS)?|getContext|matchMedia|startsWith|endsWith|includes|indexOf|lastIndexOf|split|has|get|set|delete|getItem|setItem|removeItem|localeCompare|log|warn|error|info|debug|getPropertyValue|setProperty|removeProperty|animate|observe|test|match|matchAll|search|padStart|padEnd|normalize|scrollIntoView|focus|dispatchEvent|supports|append|importKey|deriveBits|digest|encrypt|decrypt|sign)$/;
const ALONE = /^(RegExp|Event|CustomEvent|URL|URLSearchParams|fetch|matchMedia|addEventListener|removeEventListener|import|logoKeys)$/;
const WRITTEN = /^(toLocale\w+|DateTimeFormat|NumberFormat|ListFormat|RelativeTimeFormat|PluralRules|Collator)$/;

/** Every text of a file. enums are the API's own words: alone they are values, unless they are given to something that shows them. */
export function find(file: string, code: string, enums: ReadonlySet<string>): Found {
  const f = new Finder(code, enums);
  if (file.endsWith(".svelte")) {
    const ast = parse(code, { modern: true });
    for (const s of [ast.module, ast.instance]) if (s) f.script(s.content as unknown as Span);
    f.markup(ast.fragment);
  } else f.script({ start: 0, end: code.length });
  f.found.texts.sort((a, b) => a.start - b.start);
  return f.found;
}

/** The names a file's code goes by: what it imports, declares and uses. A word that only stands in a text, a type or behind a dot is none. */
export function names(file: string, code: string): Set<string> {
  const out = new Set<string>();
  if (!file.endsWith(".svelte")) {
    const walk = (n: ts.Node): void => {
      if (ts.isTypeNode(n) || ts.isInterfaceDeclaration(n) || ts.isTypeAliasDeclaration(n)) return;
      const p = n.parent;
      if (ts.isIdentifier(n) && !((ts.isPropertyAccessExpression(p) || ts.isPropertyAssignment(p)) && p.name === n)) out.add(n.text);
      ts.forEachChild(n, walk);
    };
    walk(ts.createSourceFile("x.ts", code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS));
    return out;
  }
  type Any = { type?: string; name?: string; computed?: boolean; shorthand?: boolean; key?: unknown; property?: unknown; expression?: unknown };
  const walk = (x: unknown): void => {
    if (Array.isArray(x)) return x.forEach(walk);
    if (!x || typeof x !== "object") return;
    const n = x as Any;
    // Of a type nothing is left when it runs; an "as" keeps what stands before it.
    if (n.type?.startsWith("TS")) return walk(n.expression);
    if (n.type === "Identifier") out.add(n.name!);
    for (const [k, v] of Object.entries(n)) if (n.computed || n.shorthand || !((k === "property" && n.type === "MemberExpression") || (k === "key" && n.type === "Property"))) walk(v);
  };
  const ast = parse(code, { modern: true });
  walk([ast.module, ast.instance, ast.fragment]);
  return out;
}

/**
 * What of a file is still read when a language has a module of its own in its
 * place: that module takes some of its names over and passes the others on. The
 * spans of what the passed on names are made of, helpers included.
 */
export function left(code: string, own: string): Span[] {
  const tree = (s: string) => ts.createSourceFile("x.ts", s, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const declared = (s: ts.Statement): string[] =>
    ts.isVariableStatement(s) ? s.declarationList.declarations.flatMap((d) => (ts.isIdentifier(d.name) ? [d.name.text] : d.name.elements.flatMap((e) => (ts.isBindingElement(e) ? [e.name.getText()] : [])))) : (ts.isFunctionDeclaration(s) || ts.isClassDeclaration(s)) && s.name ? [s.name.text] : [];
  const theirs = tree(own).statements;
  const taken = new Set(theirs.flatMap(declared));
  const uses = new Set<string>();
  let all = false;
  for (const s of theirs) {
    if (ts.isExportDeclaration(s) && !s.isTypeOnly && !s.exportClause) all = true;
    else if (ts.isImportDeclaration(s) && !s.importClause?.isTypeOnly && s.importClause?.namedBindings && ts.isNamedImports(s.importClause.namedBindings)) for (const e of s.importClause.namedBindings.elements) uses.add((e.propertyName ?? e.name).text);
  }
  const ours = tree(code).statements.map((s) => ({ s, names: declared(s), out: ts.canHaveModifiers(s) && !!ts.getModifiers(s)?.some((m) => m.kind === ts.SyntaxKind.ExportKeyword) }));
  const read = new Set<ts.Statement>();
  const follow = (o: (typeof ours)[number]) => {
    if (read.has(o.s)) return;
    read.add(o.s);
    const used = names("x.ts", o.s.getText());
    ours.filter((x) => x.names.some((n) => used.has(n))).forEach(follow);
  };
  ours.filter((o) => o.names.some((n) => uses.has(n) || (all && o.out && !taken.has(n)))).forEach(follow);
  return [...read].map((s) => ({ start: s.getStart(), end: s.getEnd() }));
}

const LOCALE = Symbol("locale");
/** Where a value goes: what takes it, "" when it is shown as it is, "?" when that is not to be seen, null when the code compares or looks it up. */
type Slot = string | null | typeof LOCALE;

class Finder {
  readonly found: Found = { texts: [], doubts: [], locales: [], compared: new Set() };
  private readonly code: string;
  private readonly enums: ReadonlySet<string>;
  constructor(code: string, enums: ReadonlySet<string>) {
    this.code = code;
    this.enums = enums;
  }

  /** The texts of a piece of code; into is what an expression of the markup is given to. */
  script(at: Span, into?: string) {
    // An expression stands in brackets, or an object would be a block.
    const piece = this.code.slice(at.start, at.end);
    const [src, from] = into === undefined ? [piece, at.start] : [`(${piece}\n)`, at.start - 1];
    const file = ts.createSourceFile("x.ts", src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
    const visit = (x: ts.Node): void => {
      if (ts.isTypeNode(x) || ts.isImportDeclaration(x) || ts.isExportDeclaration(x) || ts.isInterfaceDeclaration(x) || ts.isTypeAliasDeclaration(x)) return;
      if ((ts.isStringLiteralLike(x) || ts.isTemplateExpression(x)) && this.literal(x, src, from, place(x, into))) return;
      ts.forEachChild(x, visit);
    };
    visit(file);
  }

  /** Whether a literal is a text: then what stands inside belongs to it. */
  private literal(x: ts.StringLiteralLike | ts.TemplateExpression, src: string, from: number, slot: Slot): boolean {
    const start = x.getStart() + 1, end = x.getEnd() - 1;
    const said = ts.isTemplateExpression(x) ? [x.head.text, ...x.templateSpans.map((p) => p.literal.text)].join("\0") : x.text;
    if (slot === LOCALE) {
      if (/^en(-GB|-US)?$/.test(said)) this.found.locales.push({ start: from + start, end: from + end });
      return false;
    }
    if (slot === null) {
      this.found.compared.add(said);
      return false;
    }
    const is = judge(said, slot, this.enums);
    if (!is) return false;
    const quote = src[start - 1]!;
    const inside = src.slice(start, end);
    const key = quote === "`" ? lines(inside) : said.trim().replaceAll("\n", "\\n");
    const spot = { start: from + start, end: from + end, quote };
    if (is === "doubt") this.found.doubts.push({ ...trimmed(spot, inside), key: `[${slot}] ${key}`, quote });
    else this.found.texts.push({ ...trimmed(spot, inside), key: is === "word" ? `[${slot}] ${key}` : key, as: quote === "`" ? "raw" : "string", quote, tags: [] });
    return is !== "doubt";
  }

  markup(f: AST.Fragment | null | undefined) {
    let run: Node[] = [];
    const flush = () => {
      const all = run.filter((n) => n.type !== "Text");
      const ns = ends(run);
      run = [];
      if (!ns.some((n) => n.type === "Text" && letters(n.data))) return all.forEach((n) => this.node(n));
      // A button or a component beside the words is no part of them, but has texts of its own.
      all.filter((n) => !ns.includes(n)).forEach((n) => this.node(n));
      const tags: Tag[] = [];
      const key = flat(ns.map((n) => this.shown(n, tags)).join(""));
      const at = { start: ns[0]!.start, end: ns.at(-1)!.end };
      this.found.texts.push({ ...trimmed(at, this.code.slice(at.start, at.end)), key, as: "run", quote: "", tags });
      ns.forEach((n) => this.around(n));
    };
    for (const n of (f?.nodes ?? []) as Node[]) {
      if (inline(n)) run.push(n);
      else {
        flush();
        this.node(n);
      }
    }
    flush();
  }

  /** A node as its run's key has it: its words and expressions, its tags without what is in them. */
  private shown(n: Node, tags: Tag[]): string {
    const src = (at: unknown) => this.code.slice((at as Span).start, (at as Span).end);
    if (n.type === "Text") return n.raw;
    if (n.type === "ExpressionTag") return src(n);
    if (n.type === "IfBlock") {
      const say = (f: AST.Fragment) => (f.nodes as Node[]).map((c) => this.shown(c, tags)).join("");
      let s = `{#if ${src(n.test)}}${say(n.consequent)}`;
      for (let rest = n.alternate; rest; ) {
        const only = rest.nodes.length === 1 ? (rest.nodes[0] as Node) : undefined;
        if (only?.type === "IfBlock" && only.elseif) {
          s += `{:else if ${src(only.test)}}${say(only.consequent)}`;
          rest = only.alternate;
        } else {
          s += `{:else}${say(rest)}`;
          rest = null;
        }
      }
      return `${s}{/if}`;
    }
    const e = n as AST.RegularElement | AST.Component;
    const kids = e.fragment.nodes as Node[];
    const tag = (name: string, start: number, end: number) => (tags.push({ name, start, end }), name);
    if (!kids.length) return tag(`<${e.name}/>`, e.start, e.end);
    return tag(`<${e.name}>`, e.start, kids[0]!.start) + kids.map((c) => this.shown(c, tags)).join("") + tag(`</${e.name}>`, kids.at(-1)!.end, e.end);
  }

  /** The attributes of what stands in a run: they are texts of their own. */
  private around(n: Node) {
    if ("attributes" in n) this.attributes(n as AST.RegularElement);
    for (const f of n.type === "IfBlock" ? branches(n) : "fragment" in n && n.fragment ? [n.fragment] : []) (f.nodes as Node[]).forEach((c) => this.around(c));
  }

  private node(n: Node) {
    const code = (e: unknown, into: string) => e && this.script(e as Span, into);
    switch (n.type) {
      case "ExpressionTag":
      case "HtmlTag":
        return code(n.expression, "");
      case "RenderTag":
        return code(n.expression, RUNS);
      case "ConstTag":
        return this.script(n.declaration as unknown as Span);
      case "IfBlock":
        code(n.test, RUNS);
        return branches(n).forEach((f) => this.markup(f));
      case "EachBlock":
        code(n.expression, "each");
        this.markup(n.body);
        return this.markup(n.fallback);
      case "AwaitBlock":
        code(n.expression, RUNS);
        return [n.pending, n.then, n.catch].forEach((f) => this.markup(f));
      case "SnippetBlock":
        return this.markup(n.body);
    }
    if ("attributes" in n) this.attributes(n as AST.RegularElement);
    if ("fragment" in n) this.markup(n.fragment as AST.Fragment | null);
  }

  private attributes(e: AST.RegularElement | AST.Component) {
    const component = e.type !== "RegularElement";
    for (const a of e.attributes as (Node & { name: string })[]) {
      if (a.type !== "Attribute") {
        // bind:, use:, class: and what is spread.
        if ("expression" in a && a.expression) this.script(a.expression as unknown as Span, a.type === "ClassDirective" ? "class" : RUNS);
        continue;
      }
      if (a.value === true) continue;
      const into = e.name === "Icon" ? "icon" : component || READ.test(a.name) ? a.name : a.name.startsWith("on") ? RUNS : "class";
      const vs = (Array.isArray(a.value) ? a.value : [a.value]) as Node[];
      if (vs.some((v) => v.type === "Text")) {
        const at = { start: vs[0]!.start, end: vs.at(-1)!.end };
        const src = this.code.slice(at.start, at.end);
        const is = judge(vs.map((v) => (v.type === "Text" ? v.data : "\0")).join(""), into, this.enums);
        const key = is === "text" ? flat(src) : `[${into}] ${flat(src)}`;
        if (is === "doubt") this.found.doubts.push({ ...trimmed(at, src), key, quote: "" });
        else if (is) {
          this.found.texts.push({ ...trimmed(at, src), key, as: "raw", quote: "", tags: [] });
          continue;
        }
      }
      for (const v of vs) if (v.type === "ExpressionTag") this.script(v.expression as unknown as Span, into);
    }
  }
}

/** An expression that runs and shows nothing by itself. */
const RUNS = "\0";

/** The span without the white space at its ends, which the source keeps. */
function trimmed<T extends Span>(at: T, src: string): T {
  return { ...at, start: at.start + src.length - src.trimStart().length, end: at.end - src.length + src.trimEnd().length };
}

// ---- where a literal goes ----

function place(x: ts.Node, into?: string): Slot {
  const K = ts.SyntaxKind;
  // What a callback gives to run() is shown by it, also where nobody takes what run() gives.
  let run = false;
  for (let n = x, p = x.parent; p; [n, p] = [p, p.parent]) {
    if (ts.isParenthesizedExpression(p)) {
      if (into !== undefined && ts.isExpressionStatement(p.parent) && ts.isSourceFile(p.parent.parent)) return into;
    } else if (ts.isConditionalExpression(p)) {
      if (n === p.condition) return null;
    } else if (ts.isBinaryExpression(p)) {
      const op = p.operatorToken.kind;
      if (n === p.right && [K.EqualsToken, K.PlusEqualsToken, K.BarBarEqualsToken, K.QuestionQuestionEqualsToken].includes(op)) return named(p.left);
      if (![K.BarBarToken, K.QuestionQuestionToken, K.AmpersandAmpersandToken, K.PlusToken, K.CommaToken].includes(op)) return null;
    } else if (ts.isArrayLiteralExpression(p)) {
      // ["a", "b"].includes(x) and new Set(["a", "b"]) hold names.
      const by = p.parent;
      if ((ts.isPropertyAccessExpression(by) && /^(includes|indexOf|some|find|every)$/.test(by.name.text)) || ts.isNewExpression(by)) return null;
    } else if (ts.isPropertyAssignment(p)) {
      return n === p.name ? null : ts.isComputedPropertyName(p.name) ? "?" : named(p.name);
    } else if (ts.isVariableDeclaration(p) || ts.isPropertyDeclaration(p) || ts.isBindingElement(p) || ts.isParameter(p)) {
      return named(p.name);
    } else if (ts.isReturnStatement(p) || ts.isArrowFunction(p)) {
      const f = ts.isArrowFunction(p) ? p : functionOf(p);
      if (!f) return "?";
      if ("name" in f && f.name) return named(f.name as ts.Node);
      const by = f.parent;
      if (ts.isVariableDeclaration(by) || ts.isPropertyAssignment(by)) return named(by.name);
      // What a callback gives goes where the value of its call goes.
      if (!ts.isCallExpression(by)) return "?";
      if (!/^(map|flatMap|by|run|untrack|then|derived)$/.test(called(by))) return called(by);
      run ||= called(by) === "run";
      [n, p] = [f, by];
    } else if (ts.isCallExpression(p) || ts.isNewExpression(p)) {
      if (n === p.expression) continue;
      const to = called(p);
      if (WRITTEN.test(to)) return n === p.arguments?.[0] ? LOCALE : null;
      if ((ts.isPropertyAccessExpression(p.expression) ? NAMES : ALONE).test(to)) return null;
      if (!/^replace(All)?$/.test(to)) return to || "?";
      if (n === p.arguments?.[0]) return null;
    } else if (ts.isElementAccessExpression(p)) {
      if (n === p.argumentExpression) return null;
    } else if (ts.isCaseClause(p) || ts.isComputedPropertyName(p)) {
      return null;
    } else if (ts.isExpressionStatement(p) || ts.isStatement(p)) {
      if (!ts.isThrowStatement(p)) return run ? "?" : null;
    }
  }
  return "?";
}
function functionOf(n: ts.Node): ts.SignatureDeclaration | undefined {
  for (let p = n.parent; p; p = p.parent) if (ts.isFunctionLike(p)) return p;
  return undefined;
}
const named = (n: ts.Node): string =>
  ts.isPropertyAccessExpression(n) ? n.name.text : ts.isElementAccessExpression(n) ? named(n.expression) : ts.isIdentifier(n) || ts.isStringLiteralLike(n) ? n.text : (n.getText().split(/\W/)[0] ?? "");
const called = (c: ts.CallExpression | ts.NewExpression) => named(c.expression);

/** text: people read it. word: they read it, but it is a value of the API elsewhere. doubt: one or the other. */
function judge(said: string, slot: string, enums: ReadonlySet<string>): "text" | "word" | "doubt" | "" {
  const t = said.replaceAll("\0", " ").trim();
  if (!letters(t) || NEVER.has(slot)) return "";
  if (/^(https?:|mailto:|tel:|data:|blob:|[/#@?&*]|\.{0,2}\/|--)/.test(t) || /^[\w-]+[:/]\0/.test(said)) return "";
  if (/\s/.test(t) || /\0\s+\p{L}|\p{L}\s+\0/u.test(said)) {
    const drawn = /^[Mm][\d. -]/.test(t) || /\b(var\(|calc\(|min\(\d+%|translate|rotate\(|scale\(|rgba?\(|linear-gradient|cubic-bezier)|\dpx\b/.test(t);
    return drawn ? "" : "text";
  }
  if (/^\p{L}+[.:,…!?]+$/u.test(t)) return "text";
  if (/[_/:=@<>{}()[\]|\\]|\w\.\w/.test(t)) return "";
  if (slot === "") return "text";
  if (NAMED.has(slot)) return "";
  if (SAID.has(slot)) return enums.has(t) || /^[a-z]+[A-Z]|[a-z]-[a-z]/.test(t) ? "word" : "text";
  // "Running" may be the API's word or ours: whoever writes the words says which.
  if (/^\p{Lu}\p{Ll}+(-\p{L}+)*$/u.test(t)) return enums.has(t) ? "word" : "text";
  return "doubt";
}

// ---- markup ----

const branches = (n: AST.IfBlock) => [n.consequent, ...(n.alternate ? [n.alternate] : [])];
const kids = (n: Node) => ("fragment" in n && n.fragment ? (n.fragment.nodes as Node[]) : []);

/** Whether a node can stand inside a sentence. */
function inline(n: Node): boolean {
  if (n.type === "Text" || n.type === "ExpressionTag") return true;
  if (n.type === "RegularElement") return INLINE.has(n.name) && kids(n).every(inline);
  if (n.type === "Component") return kids(n).every(inline);
  return n.type === "IfBlock" && branches(n).every((f) => (f.nodes as Node[]).every(inline));
}

/** A run without the white space, icons and pictures at its ends. */
function ends(ns: Node[]): Node[] {
  const says = (n: Node): boolean => (n.type === "Text" ? !!n.data.trim() : n.type === "ExpressionTag" || (n.type === "IfBlock" ? branches(n).flatMap((f) => f.nodes as Node[]) : kids(n)).some(says));
  const from = ns.findIndex(says);
  return from < 0 ? ns.filter((n) => n.type !== "Text") : ns.slice(from, ns.findLastIndex(says) + 1);
}
