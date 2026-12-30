// Whether every text of the console has its words in every language.
//
//   node i18n/check.ts            says what is missing, wrong or no longer there
//   node i18n/check.ts --write [src/lib/x.ts …]
//                                 writes the files anew: a text without words
//                                 gets a "?" to replace, one that is gone goes,
//                                 and one whose code alone changed keeps its words
//   node i18n/check.ts --doubts src/lib/x.ts
//                                 the lone words of a file that may be texts
import { existsSync, globSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import { parse } from "svelte/compiler";
import { deeds } from "./deeds.ts";
import { find, left } from "./find.ts";
import { commonFile, enums, LANGUAGES, ownModule, said, source, textFiles, words, wordsFile } from "./files.ts";
import { write, type Words } from "./words.ts";

const api = enums();
const [mode, ...only] = process.argv.slice(2);
if (mode === "--doubts") {
  for (const f of only) for (const d of find(f, source(f), api).doubts) console.log(`${f}: ${d.key}`);
  process.exit();
}

/** A text without the code in it, and that code in its order. */
function bones(key: string): { text: string; code: string[] } {
  const code: string[] = [];
  let [text, deep, from] = ["", 0, 0];
  for (let i = 0; i < key.length; i++) {
    const c = key[i];
    if (c === "{" && !deep++) from = i;
    else if (c === "}" && !--deep) (code.push(key.slice(from, i + 1)), (text += "{}"));
    else if (!deep) text += c;
  }
  return { text, code };
}
/** The words of a text whose code alone changed, undefined when they do not say it any more. */
function carried(key: string, gone: Words): string | undefined {
  const now = bones(key);
  for (const [was, said] of gone) {
    const old = bones(was);
    if (old.text !== now.text || said === "?" || old.code.length !== now.code.length || !old.code.every((c) => said.includes(c))) continue;
    return old.code.reduce((s, c, i) => s.replaceAll(c, `\0${i}\0`), said).replace(/\0(\d+)\0/g, (_, i: string) => now.code[Number(i)]!);
  }
  return undefined;
}

/** The texts without words that people meet. What a module of the language's own says in their place needs none. */
function unsaid(lang: string, file: string, missing: string[]): string[] {
  const own = ownModule(lang, file);
  if (!own || !missing.length) return missing;
  const code = source(file);
  const spans = left(code, readFileSync(own, "utf8"));
  const met = new Set(find(file, code, api).texts.filter((t) => spans.some((s) => s.start <= t.start && t.end <= s.end)).map((t) => t.key));
  return missing.filter((k) => met.has(k));
}

let [bad, missing] = [0, 0];
for (const [path, now] of await deeds()) {
  if (mode === "--write") {
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, now);
  } else if (!existsSync(path) || readFileSync(path, "utf8") !== now) {
    console.error(`internal/say/deeds is not what told.ts says: npm run words writes it anew`);
    bad++;
    break;
  }
}
for (const [lang, { ready }] of Object.entries(LANGUAGES)) {
  const common = words(commonFile(lang));
  const all = new Map<string, string>();
  const used = new Set<string>();
  const files = textFiles().map((file) => {
    const own = words(wordsFile(lang, file));
    for (const [k, v] of own) if (v !== "?") all.set(k, v);
    return { file, own, put: said(lang, file, source(file), api) };
  });
  for (const { file, own, put } of files) {
    const path = wordsFile(lang, file);
    const short = path.slice(path.indexOf("i18n/"));
    const keys = new Set(put.keys);
    const none = unsaid(lang, file, put.missing);
    for (const k of keys) if (!own.has(k)) used.add(k);
    const gone: Words = new Map([...own].filter(([k]) => !keys.has(k)));
    if (mode === "--write") {
      if (only.length && !only.includes(file)) continue;
      const next: Words = new Map();
      for (const k of keys) {
        const w = own.get(k);
        if (w === undefined && common.has(k)) continue;
        const says = w && w !== "?" ? w : (carried(k, gone) ?? all.get(k));
        if (says || none.includes(k)) next.set(k, says ?? "?");
      }
      if (next.size) {
        mkdirSync(dirname(path), { recursive: true });
        writeFileSync(path, write(next));
      } else rmSync(path, { force: true });
      continue;
    }
    if (!ready) missing += none.length;
    const says = [
      ...(ready ? none.map((k) => `has no words: ${k}`) : []),
      ...[...gone.keys()].map((k) => `is no text any more: ${k}`),
      ...put.wrong.map((w) => `${w.why}: ${w.key}`),
      ...put.compared.map((k) => `the code compares with it, so its words need another way: ${k}`),
    ];
    if (!says.length && file.endsWith(".svelte")) {
      try {
        parse(put.code, { modern: true });
      } catch (e) {
        says.push(`does not hold with its words: ${(e as Error).message.split("\n")[0]}`);
      }
    }
    if (!says.length) continue;
    bad += says.length;
    console.error(`${short}\n${says.map((s) => `  ${s}`).join("\n")}`);
  }
  if (mode !== "--write") {
    const known = new Set(textFiles().map((f) => wordsFile(lang, f)));
    for (const f of globSync(commonFile(lang).replace("common.txt", "**/*.txt"))) if (f !== commonFile(lang) && !known.has(f)) (bad++, console.error(`${f.slice(f.indexOf("i18n/"))} belongs to no file any more`));
    for (const k of common.keys()) if (!used.has(k)) (bad++, console.error(`i18n/${lang}/common.txt: no file has it any more: ${k}`));
  }
}
if (bad) {
  console.error(`\nThe console speaks more than English (i18n/words.ts). "npm run words" writes what is missing into these files as "?": put the words there.`);
  process.exit(1);
}
if (mode !== "--write") console.log(missing ? `${missing} texts have no words yet, in a language that is not ready (i18n/files.ts).` : "Every text of the console has its words.");
