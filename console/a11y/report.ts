// The report of the accessibility tests (E-591): a table to read, the same
// as JSON for a CI, and a failure only for what known.json does not name.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { FullResult, Reporter, Suite, TestCase, TestError, TestResult } from "@playwright/test/reporter";
import { gather, judge, list, SERIOUS, type Finding, type Known, type Problem } from "@cell/ui/a11y";
import { known as wordy, KNOWN as WORDY, shrunk, tooMuch, type Words } from "./words";

const KNOWN = new URL("known.json", import.meta.url);
const OUT = new URL("../../.a11y/report.json", import.meta.url);
const shown = "console/a11y/known.json";
const count = (ps: { elements: string[] }[]) => ps.reduce((n, p) => n + p.elements.length, 0);
const many = (n: number, one: string) => `${n} ${one}${n === 1 ? "" : "s"}`;

export default class Report implements Reporter {
  private found: Finding[] = [];
  private broken: string[] = [];
  private words: Words[] = [];
  private unsure = new Set<string>();
  private all = 0;
  private done = 0;

  onBegin(_: unknown, suite: Suite) {
    this.all = suite.allTests().length;
    console.log(`Looking at the console in ${many(this.all, "step")}: both tones, on a desktop and a phone, and by keyboard.`);
  }
  onError(e: TestError) {
    this.broken.push(e.message ?? String(e.value));
  }
  onTestEnd(test: TestCase, result: TestResult) {
    this.done++;
    if (process.stdout.isTTY) process.stdout.write(`\r\x1b[2K${this.done}/${this.all} ${test.title}`);
    if (result.status === "skipped" && test.expectedStatus === "skipped") return;
    const body = result.attachments.find((a) => a.name === "a11y")?.body;
    if (result.status !== "passed" || !body) return void this.broken.push(`${test.title} (${test.parent.project()?.name}): ${result.error?.message ?? result.status}`);
    const words = result.attachments.find((a) => a.name === "words")?.body;
    if (words && String(words) !== "null") this.words.push(JSON.parse(String(words)) as Words);
    const { found, unsure } = JSON.parse(String(body)) as { found: Finding[]; unsure: string[] };
    this.found.push(...found);
    for (const x of unsure) this.unsure.add(x);
  }
  async onEnd(result: FullResult): Promise<{ status: FullResult["status"] }> {
    if (process.stdout.isTTY) process.stdout.write("\r\x1b[2K");
    if (result.status === "interrupted") return result;
    if (this.done < this.all) this.broken.push(`${many(this.all - this.done, "test")} did not run, since the ones before did not work`);
    const part = !!process.env.RUN, whole = !part && !this.broken.length;
    const problems = gather(this.found), known = JSON.parse(readFileSync(KNOWN, "utf8")) as Known[];
    if (process.env.KNOWN === "write") {
      if (!whole) console.error(`\n${shown} stays as it is: it is written only from a run of everything that works.`);
      else writeFileSync(KNOWN, JSON.stringify(list(problems), null, 2) + "\n");
      if (whole) writeFileSync(WORDY, JSON.stringify(shrunk(this.words, wordy()), null, 2) + "\n");
    }
    const { fresh, gone } = judge(problems, whole && process.env.KNOWN === "write" ? list(problems) : known);
    const walls = tooMuch(this.words, wordy());
    const ok = !fresh.length && !walls.length && !this.broken.length;

    table(problems, fresh);
    console.log(`\n${many(problems.length, "problem")} in ${many(count(problems), "place")}, ${count(fresh)} of them new.`);
    if (this.unsure.size) console.log(`The contrast of ${many(this.unsure.size, "text")} could not be measured, such as words with a picture over them: look at those yourself (unsure in the JSON).`);
    for (const p of fresh) {
      console.log(`\nNEW  ${p.page}: ${p.problem} (${p.rule}, ${p.serious})`);
      for (const e of p.elements.slice(0, 8)) console.log(`     at ${e}`);
      if (p.elements.length > 8) console.log(`     and ${p.elements.length - 8} more, see the JSON`);
      console.log(`     such as ${p.example}\n     fix: ${p.fix}`);
    }
    if (fresh.length) console.log(`\nFix what is new. Only if it must wait: make a11y KNOWN=write puts it on the list, ${shown}.`);
    for (const w of walls) {
      console.log(`\nTOO MUCH TO READ  ${w.key}: ${w.words} words in sight, at most ${w.most} (E-1834)`);
      for (const t of w.long) console.log(`     more than a breath: ${t}`);
      console.log("     fix: a picture, a sentence, what to press; the rest behind Details (docs/ui-rules.md, \"A window says it at a glance\").");
    }
    if (whole && gone.length) {
      console.log(`\nFixed, thank you. Take ${many(count(gone), "place")} off the list with make a11y KNOWN=write:`);
      for (const k of gone) console.log(`  ${k.page}: ${k.problem} (${k.rule}), ${k.elements.join(", ")}`);
    }
    if (this.broken.length) console.log(`\nCould not be checked, so nothing is known about it:\n${this.broken.map((b) => `  ${b.split("\n").slice(0, 6).join("\n  ")}`).join("\n")}`);
    if (ok) console.log("\nNothing new.");
    mkdirSync(new URL(".", OUT), { recursive: true });
    writeFileSync(OUT, JSON.stringify({ at: new Date().toISOString(), ok, whole, unsure: [...this.unsure].sort(), broken: this.broken, words: this.words, walls, new: fresh, gone: whole ? gone : [], problems }, null, 2) + "\n");
    console.log(`As JSON: ${fileURLToPath(OUT)}`);
    return { status: ok ? "passed" : "failed" };
  }
  printsToStdio = () => true;
}

function table(problems: Problem[], fresh: Problem[]) {
  const news = (p: Problem) => fresh.find((f) => f.page === p.page && f.rule === p.rule)?.elements.length ?? 0;
  const rows = [...problems]
    .sort((a, b) => Number(!!news(b)) - Number(!!news(a)) || SERIOUS.indexOf(a.serious) - SERIOUS.indexOf(b.serious))
    .map((p) => [p.page, p.problem, String(p.elements.length), p.serious, news(p) ? `NEW (${news(p)})` : "known"]);
  const all = [["Page", "Problem", "Places", "How bad", "List"], ...rows];
  const wide = all[0]!.map((_, i) => Math.max(...all.map((r) => r[i]!.length)));
  console.log();
  for (const r of all) console.log(r.map((c, i) => (i === 2 ? c.padStart(wide[i]!) : c.padEnd(wide[i]!))).join("  ").trimEnd());
}
