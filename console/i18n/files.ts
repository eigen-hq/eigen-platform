// Where the texts and their words lie.
import { existsSync, globSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { put, type Put } from "./put.ts";
import { read, type Words } from "./words.ts";

/** The languages besides English: how each writes dates and numbers, and whether all its words are there. Until then only CELL_LANG shows it, and what is missing fails nothing. */
export const LANGUAGES: Record<string, { locale: string; ready: boolean }> = { de: { locale: "de-DE", ready: true } };

/** The console whose words these are: this one, or the one WORDS_OF names, such as ../console-next. */
const ROOT = process.env.WORDS_OF ? `${resolve(process.env.WORDS_OF)}/` : new URL("..", import.meta.url).pathname;
const UI = "node_modules/@cell/ui/dist/src/";
// Names of products and of code, and the tests of the shared parts: nobody reads them on a page.
const SKIP = /\/(logos[\w-]*|highlight|schema\.d|icons)\.(ts|js)$|\.d\.ts$|\/a11y\//;

/** A source file by its path below console/, undefined when nobody reads anything in it. */
export function textFile(path: string): string | undefined {
  const file = path.startsWith(ROOT) ? path.slice(ROOT.length) : path;
  // The other console takes hardly anything of the shared parts, and nothing one reads.
  if (process.env.WORDS_OF && file.startsWith(UI)) return undefined;
  return /^(src\/|node_modules\/@cell\/ui\/dist\/src\/).*\.(svelte|ts|js)$/.test(file) && !SKIP.test(file) ? file : undefined;
}
export const textFiles = (): string[] => globSync(["src/**/*.{svelte,ts}", `${UI}**/*.{svelte,js}`], { cwd: ROOT }).filter(textFile).sort();

/** src/lib/time.ts has its words in i18n/de/lib/time.ts.txt, and where grammar needs more than words, a module of its own in i18n/de/lib/time.ts. */
const beside = (lang: string, file: string) => `${ROOT}i18n/${lang}/${file.startsWith(UI) ? `ui/${file.slice(UI.length)}` : file.slice(4)}`;
export const wordsFile = (lang: string, file: string) => `${beside(lang, file)}.txt`;
export function ownModule(lang: string, file: string): string | undefined {
  const own = beside(lang, file).replace(/\.js$/, ".ts");
  return !file.endsWith(".svelte") && existsSync(own) ? own : undefined;
}
export const commonFile = (lang: string) => `${ROOT}i18n/${lang}/common.txt`;

export const source = (file: string) => readFileSync(ROOT + file, "utf8");
export const words = (path: string): Words => (existsSync(path) ? read(readFileSync(path, "utf8"), path.slice(ROOT.length)) : new Map());

/** The words the API answers with, such as a phase. */
export const enums = (): Set<string> =>
  new Set([...readFileSync(`${ROOT}../api/openapi.yaml`, "utf8").matchAll(/\benum: *\[([^\]]*)\]/g)].flatMap((m) => m[1]!.split(",").map((w) => w.trim().replace(/^["']|["']$/g, ""))));

/** A file in another language, or in both where when picks one. */
export const said = (lang: string, file: string, code: string, api: ReadonlySet<string>, when?: string): Put => put(file, code, words(wordsFile(lang, file)), words(commonFile(lang)), LANGUAGES[lang]!.locale, api, when);
