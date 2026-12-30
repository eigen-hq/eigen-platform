// Which stories meet a change, by the words they look for on a page. make
// check names them, so that whoever changed a page walks them before the
// merge: main walks them all after it, and one that broke there keeps every
// deploy waiting. Prints the command, or nothing.
//   node console/stories/touched.ts <since which commit>
import { execFileSync } from "node:child_process";
import { globSync, readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const TEXT = /"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|`(?:[^`\\]|\\.)*`/g;
const PATTERN = /\/(?:[^/\\\n[]|\\.|\[(?:[^\]\\\n]|\\.)*\])+\/[a-z]*/g;
// How a story says what it looks for.
const SEEKS = new RegExp(`(?:\\bname|\\bhas(?:Not)?Text|getBy(?:Text|Label|Placeholder|Title)|to(?:Have|Contain)Text)\\s*[:(]\\s*(${TEXT.source}|${PATTERN.source})`, "g");
const letters = (s: string) => s.replace(/\\.|\P{L}/gu, "").length;

/** Finds what a story looks for in the words of the source. What stands in many places finds nothing. */
function finds(seeks: string): RegExp | undefined {
  if (seeks.startsWith("/")) {
    const end = seeks.lastIndexOf("/");
    return letters(seeks.slice(1, end)) > 4 ? new RegExp(seeks.slice(1, end), seeks.slice(end + 1)) : undefined;
  }
  const said = seeks.slice(1, -1).trim(), parts = said.split(/\$\{[^}]*\}/);
  if (letters(parts.join("")) < 3) return;
  const words = parts.map((s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join(".+");
  // One word stands in many sentences, so it counts where it stands alone.
  return new RegExp(/\s/.test(said) ? `(?<!\\p{L})${words}(?!\\p{L})` : `^${words}$`, "u");
}

/** What lines of source say to people: what stands in quotes, between tags or alone, and no comment. */
const words = (lines: string[]) =>
  lines.filter((l) => !/^\s*(\/\/|\/?\*|<!--)/.test(l)).flatMap((l) => [...l.matchAll(TEXT)].map(([s]) => s.slice(1, -1)).concat(l.split(/[<>]/)).map((s) => s.trim()));

/** A sentence with a number or a name in it: does the story look for what stands between them? */
const between = (said: string, seeks: string) => said.includes("${") && said.split(/\$\{[^}]*\}/).some((part) => letters(part) > 7 && seeks.includes(part.trim()));

/** The numbers of the stories these lines meet; where a page changed, also of those that open every page. */
export function met(stories: string[], lines: string[], page: boolean): string[] {
  const said = words(lines);
  return stories
    .flatMap((file) => file.split(/^story\("/m).slice(1))
    .filter((story) => (page && story.includes("opener(")) || [...story.matchAll(SEEKS)].some(([, seeks]) => said.some((s) => finds(seeks!)?.test(s) || between(s, seeks!))))
    .map((story) => story.slice(0, story.indexOf('"')));
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const root = new URL("../../", import.meta.url).pathname;
  const read = (path: string) => readFileSync(root + path, "utf8");
  const git = (...args: string[]) => execFileSync("git", [...args, "--", "console/src", "console/i18n/de", "internal", "deploy/base/identity-theme", ":!*_test.go"], { cwd: root, encoding: "utf8", maxBuffer: 2 ** 28 });
  const since = process.argv[2]!, fresh = git("ls-files", "--others", "--exclude-standard").split("\n").filter(Boolean);
  const lines = git("diff", "-U0", "--no-renames", since).split("\n").filter((l) => /^[+-](?!\+\+ |-- )/.test(l)).map((l) => l.slice(1));
  const page = [...fresh, ...git("diff", "--name-only", "--no-renames", since).split("\n")].some((f) => f.startsWith("console/"));
  // The first day comes before every other story, so the smoke test alone tells it too.
  const files = globSync("console/stories/*.story.ts", { cwd: root }).sort(), first = files.filter((f) => f.includes("first-day")), others = files.filter((f) => !first.includes(f));
  const all = [...lines, ...fresh.flatMap((f) => read(f).split("\n"))];
  const named = met(others.map(read), all, page), many = others.map(read).join("").match(/^story\("/gm)!.length;
  if (named.length > many / 2) console.log("make stories");
  else if (named.length || met(first.map(read), all, false).length) console.log(`make stories RUN='${["smoke", ...named.map((id) => `${id} `)].join("|")}'`);
}
