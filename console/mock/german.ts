// The mock's data in German, where the console is shown in German: what the
// platform itself says by its own words (internal/say/de), and what the made-up
// company wrote by german.txt, in the same form: the English, and under it,
// indented, the German.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const exact = new Map<string, string>(), forms: { at: RegExp; holes: string[]; to: string }[] = [];

function read(file: string) {
  let en = "";
  for (const line of readFileSync(file, "utf8").split("\n")) {
    if (!line || line.startsWith("//")) en = "";
    else if (!line.startsWith("  ")) en = line;
    else if (line.trim() === "=") en = ""; // it stays as it is
    else if (en) {
      const holes = [...en.matchAll(/\{[~#@]?(\w+)\}/g)].map((m) => m[1]!);
      if (!holes.length) exact.set(en, line.trim());
      // A sentence that is nearly all holes would fit anything.
      else if (en.replace(/\{[~#@]?\w+\}/g, "").trim().length > 11) forms.push({ at: new RegExp(`^${en.split(/\{[~#@]?\w+\}/).map((x) => x.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("(.+?)")}$`), holes, to: line.trim() });
      en = "";
    }
  }
}
function all(dir: string) {
  for (const f of readdirSync(dir, { withFileTypes: true })) f.isDirectory() ? all(join(dir, f.name)) : f.name.endsWith(".txt") && f.name !== "openapi.yaml.txt" && read(join(dir, f.name));
}
const on = process.env.CELL_LANG === "de";
if (on) {
  const said = join(here, "../../internal/say/de");
  if (existsSync(said)) all(said);
  read(join(here, "german.txt"));
}

const known = new Map<string, string>();
/** What names or addresses a thing is never translated, and one word alone only where it is a title. */
const NAMES = new Set(["name", "id", "key", "kind", "phase", "state", "url", "href", "host", "path", "app", "task", "model", "operation", "username", "email", "ref"]), TITLES = new Set(["title", "text", "label", "usedFor", "word"]);
function words(s: string): string {
  const e = exact.get(s) ?? known.get(s) ?? (/^\d+ (minutes|hours|days)$/.test(s) ? s.replace("minutes", "Minuten").replace("hours", "Stunden").replace("days", "Tage") : undefined);
  if (e !== undefined) return e;
  // "Files (Nextcloud)": what the app is for, then its name.
  const both = /^([^()]+) \(([^()]+)\)$/.exec(s);
  if (both && exact.has(both[1]!)) return `${exact.get(both[1]!)} (${both[2]})`;
  let out = s;
  if (s.includes(" ") && s.length < 400) {
    const f = forms.find((x) => x.at.test(s));
    if (f) {
      const got = f.at.exec(s)!;
      const raw = (k: string) => got[f.holes.indexOf(k) + 1] ?? "";
      // {people|1 person=Die Person|Jede der {people}}: the value chooses.
      const chosen = f.to.replace(/\{(\w+)\|((?:[^{}]|\{\w+\})*)\}/g, (_, k: string, ways: string) => {
        const each = ways.split("|");
        return each.slice(0, -1).find((w) => w.startsWith(`${raw(k)}=`))?.slice(raw(k).length + 1) ?? each.at(-1)!;
      });
      out = f.to === "=" ? s : chosen.replace(/\{[~#@]?(\w+)\}/g, (_, k: string) => words(raw(k)));
    } else {
      // Several sentences: each by itself.
      const parts = s.split(/(?<=[.?!]) (?=[A-Z])/);
      if (parts.length > 1) out = parts.map(words).join(" ");
    }
  }
  known.set(s, out);
  return out;
}
/** What the API answers, with every sentence in German that has one. */
export function german<T>(v: T, key = ""): T {
  if (!on || NAMES.has(key)) return typeof v === "object" && on ? inside(v) : v;
  if (typeof v === "string") return (v.includes(" ") || TITLES.has(key) ? words(v) : v) as T;
  return inside(v, key);
}
function inside<T>(v: T, key = ""): T {
  if (Array.isArray(v)) return v.map((x) => german(x, key)) as T;
  if (v && typeof v === "object") return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, german(x, k)])) as T;
  return v;
}
