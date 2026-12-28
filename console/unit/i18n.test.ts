// The console in another language (E-1133): its words stand beside the source
// and are put in when it is built, so a name never goes through them.
import { test } from "node:test";
import assert from "node:assert/strict";
import { globSync, readFileSync } from "node:fs";
import { operations } from "../i18n/deeds.ts";
import { find } from "../i18n/find.ts";
import { put } from "../i18n/put.ts";
import { read } from "../i18n/words.ts";
import { ownModule, textFiles } from "../i18n/files.ts";

const API = new Set(["Running", "Paused"]);
const none = new Map<string, string>();
const inGerman = (file: string, code: string, words: string) => put(file, code, read(words, "words"), none, "de-DE", API);

test("names of apps, groups and people stay as they are, whatever they are called", () => {
  // The app is called Home, the group Settings: the page's own words of the same name change, theirs do not.
  const code = `<h1>Home</h1>{#each apps as a (a.name)}<b>{a.title}</b><i>{groupName(g)}</i>{/each}<a href="/me" aria-label="Settings">Settings</a><p>{a.title} is back.</p>`;
  const de = inGerman("src/x.svelte", code, "Home\n  Start\n\nSettings\n  Einstellungen\n\n{a.title} is back.\n  {a.title} ist wieder da.\n");
  assert.equal(de.code, `<h1>Start</h1>{#each apps as a (a.name)}<b>{a.title}</b><i>{groupName(g)}</i>{/each}<a href="/me" aria-label="Einstellungen">Einstellungen</a><p>{a.title} ist wieder da.</p>`);
  assert.deepEqual([de.missing, de.wrong, de.compared], [[], [], []]);
});

test("what screen readers alone hear is a text like any other", () => {
  const keys = find("src/x.svelte", `<button aria-label="Close the menu" title={open ? "Close" : "Open the menu"}><Icon name="x" /></button><span class="dot" aria-label={bad ? "needs you" : "fine now"}></span>{#if n}Up to {n}<Switch label="Ask me first" onflip={go} />{/if}`, API).texts.map((t) => t.key);
  for (const k of ["Close the menu", "Close", "Open the menu", "needs you", "fine now", "Up to {n}", "Ask me first"]) assert.ok(keys.includes(k), k);
  assert.ok(!keys.includes("x"));
});

test("words keep the code of their text, in the order and the forms their language wants", () => {
  const code = "export const line = (n: number, who: string) => `${n} ${n === 1 ? \"app waits\" : \"apps wait\"} for ${who}`;";
  const key = '${n} ${n === 1 ? "app waits" : "apps wait"} for ${who}';
  assert.equal(inGerman("src/x.ts", code, `${key}\n  Auf \${who} \${n === 1 ? "wartet eine App" : \`warten \${n} Apps\`}\n`).code, "export const line = (n: number, who: string) => `Auf ${who} ${n === 1 ? \"wartet eine App\" : `warten ${n} Apps`}`;");
  assert.match(inGerman("src/x.ts", code, `${key}\n  \${n} Apps warten\n`).wrong[0]!.why, /\{who\} is missing/);
  assert.match(inGerman("src/x.ts", code, `${key}\n  Auf \${who} warten \${plural(n, "App|Apps")}\n`).wrong[0]!.why, /knows no plural/);
  // A text inside a text is easily left as it was: "7 % belegt, full in 9 days at this pace" (E-1334).
  const pace = '${p} % used${d ? `, full in ${d} at this pace` : ""}.';
  assert.match(inGerman("src/x.ts", `export const s = (p: number, d: string) => \`${pace}\`;`, `${pace}\n  \${p} % belegt\${d ? \`, full in \${d} at this pace\` : ""}.\n`).wrong[0]!.why, /still says ", full in "|still says "/);
  assert.match(inGerman("src/x.svelte", "<p>See <b>all</b> of it</p>", "See <b>all</b> of it\n  Alles ansehen\n").wrong[0]!.why, /tags/);
});

test("words that call what the file only writes in a text are refused, or the page breaks in that language alone", () => {
  // The move broke in German when it waited for Microsoft's code: its words called day(), and the file only wrote "day" in a text.
  const code = '<script lang="ts">import { dayIn } from "./time"; const now = r.when === "day" || r.day;</script><p>Started {dayIn(t)} on the first day.</p>';
  const key = "Started {dayIn(t)} on the first day.";
  assert.match(inGerman("src/x.svelte", code, `${key}\n  {day(t)} gestartet, {dayIn(t)}.\n`).wrong[0]!.why, /knows no day/);
  assert.deepEqual(inGerman("src/x.svelte", code, `${key}\n  Gestartet: {dayIn(t)}.\n`).wrong, []);
  assert.match(inGerman("src/x.ts", 'const a = (n: Day) => `${n} a day`; const b = x.day;', "${n} a day\n  ${day(n)} am Tag, ${n}\n").wrong[0]!.why, /knows no day/);
});

test("a tail that starts with a comma may lose it", () => {
  const code = "const t = `${a}${n ? `, and ${n} more` : \"\"}`;";
  assert.equal(inGerman("src/x.ts", code, ", and ${n} more\n  und ${n} weitere\n").code, "const t = `${a}${n ? ` und ${n} weitere` : \"\"}`;");
});

test("a function of ours is none of the browser's", () => {
  const code = 'const sign = (key: string, label: string) => ({ key, label });\nexport const all = [sign("disk", "The disk is encrypted"), keys.sign("the plain text")];';
  assert.deepEqual(find("src/x.ts", code, API).texts.map((t) => t.key), ["The disk is encrypted"]);
});

test("a word the code also goes by is no text, and a lone one is decided on", () => {
  const code = 'const said = ok ? "Checked twice" : ""; if (said === "Checked twice") go(); const LABEL = { paused: "Paused" }; const light = mode === "dark" ? "night" : "noon";';
  assert.deepEqual(inGerman("src/x.ts", code, "Checked twice\n  Zweimal geprüft\n").compared, ["Checked twice"]);
  assert.deepEqual(find("src/x.ts", code, API).texts.map((t) => t.key), ["Checked twice", "[paused] Paused"]);
  assert.deepEqual(find("src/x.ts", code, API).doubts.map((d) => d.key), ["[light] night", "[light] noon"]);
});

test("numbers and dates are written in the page's language", () => {
  assert.equal(inGerman("src/x.ts", 'const d = (t: Date) => t.toLocaleDateString("en-GB", { day: "numeric" }) + new Intl.NumberFormat("en").format(1.5);', "").code, 'const d = (t: Date) => t.toLocaleDateString("de-DE", { day: "numeric" }) + new Intl.NumberFormat("de-DE").format(1.5);');
});

test("a German module has everything the one it stands in for has", async () => {
  const own = textFiles().flatMap((f) => (ownModule("de", f) ? [[f, ownModule("de", f)!] as const] : []));
  assert.ok(own.length > 5);
  assert.equal(own.length, globSync("i18n/de/**/*.ts").length, "a German module stands in for no file");
  for (const [file, de] of own) {
    const has = Object.keys((await import(de)) as object);
    for (const name of Object.keys((await import(`../${file}`)) as object)) assert.ok(has.includes(name), `${de} has no ${name}`);
  }
});

test("every action and every step of an agent is told in both languages", async () => {
  const [en, de] = [await import("../src/lib/told.ts"), await import("../i18n/de/lib/told.ts")];
  const ops = operations();
  for (const [lang, told] of [["src", en.TOLD], ["i18n/de", de.TOLD]] as const)
    assert.deepEqual(ops.change.filter((o) => !(o in told)), [], `${lang}/lib/told.ts has no words for these operations: say what they do`);
  assert.deepEqual(Object.keys(en.TOLD).sort(), Object.keys(de.TOLD).sort());
  for (const phrase of Object.values(de.TOLD)) assert.ok(de.knows(phrase.split(" ").at(-1)!), `told.ts knows no participle of the last word: ${phrase}`);
  const [see, sieht] = [await import("../src/lib/steps.ts"), await import("../i18n/de/lib/steps.ts")];
  for (const k of ["SEES", "DOES"] as const) assert.deepEqual(Object.keys(see[k]).sort(), Object.keys(sieht[k]).sort(), k);
});

test("a number as a word grows together with mal: Zweimal, but 13-mal", () => {
  // "Zwei-mal war etwas ausgefallen" stood on Start (E-1361).
  const files = globSync("i18n/de/**/*.txt"), bad = files.flatMap((f) => (/[wW]ord\([^)]*\)\}-mal/.test(readFileSync(f, "utf8")) ? [f] : []));
  assert.ok(files.length > 100);
  assert.deepEqual(bad, []);
});

test("one build holds both languages, and each text is picked as it runs", () => {
  const both = (file: string, code: string, words: string) => put(file, code, read(words, "words"), none, "de-DE", API, "de").code;
  assert.equal(both("src/x.ts", 'const title = "Not " + "Up to 5" + `, ${n} left`;', "Up to 5\n  Bis zu 5\n\n, ${n} left\n  noch ${n}\n"), 'const title = "Not " + (de ? "Bis zu 5" : "Up to 5") + (de ? ` noch ${n}` : `, ${n} left`);');
  assert.equal(both("src/x.ts", 'const d = new Intl.DateTimeFormat("en-GB");', ""), 'const d = new Intl.DateTimeFormat((de ? "de-DE" : "en-GB"));');
  // An attribute becomes an expression, a sentence keeps its tags and their own words in either language.
  assert.equal(both("src/x.svelte", '<A title="Hold {n}" />', "Hold {n}\n  {n} halten\n"), '<A title="{de ? `${n} halten` : `Hold ${n}`}" />');
  assert.equal(both("src/x.svelte", '<p>See <b title="All of it">all</b> here</p>', "See <b>all</b> here\n  Hier <b>alles</b> sehen\n\nAll of it\n  Alles\n"), '<p>{#if de}Hier <b title="{de ? `Alles` : `All of it`}">alles</b> sehen{:else}See <b title="{de ? `Alles` : `All of it`}">all</b> here{/if}</p>');
});

test("class names are no text, in whichever call they stand", () => {
  const code = 'const look = tv({ base: "flex items-center", variants: { size: { small: "h-8 px-2" } } });\nconst all = cn("rounded-md border", other);\nconst label = "Not a class";';
  assert.deepEqual(find("src/x.ts", code, API).texts.map((t) => t.key), ["Not a class"]);
});
