// Unit checks of the guide's reading (E-427): parts, callouts, problems,
// the start path, prev and next, and the search. Run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { anchor, brief, measure, neighbours, parts, problem, search, startPath, type Guide, type Section } from "../src/lib/guide.ts";

const page = (slug: string, title: string, body: string, area = "Data and backups"): Section => ({ slug, title, summary: `${title}.`, area, order: 1, icon: "backups", body });

test("parts carry anchors and kinds; callouts take their label off and the list they introduce", () => {
  const ps = parts("Lead.\n\nBefore you start: you need:\n\n- a key\n- a bucket\n\n## Set the target\n\n1. Press **Set a target**.\n2. Wait.\n\nResult: it is **in use**.\n\n## If it does not work\n\n- **Failed, nothing changed**: a wrong key.\n\n## Details\n\nUse `setBackupTarget`.");
  assert.deepEqual(ps.map((p) => [p.kind, p.id]), [["intro", undefined], ["part", "set-the-target"], ["trouble", "if-it-does-not-work"], ["details", "details"]]);
  const before = ps[0]!.blocks[1]!;
  assert.equal(before.t, "callout");
  assert.ok(before.t === "callout" && before.kind === "before" && before.list?.length === 2);
  assert.deepEqual(before.t === "callout" && before.parts, [{ t: "text", v: "You need:" }]);
  const result = ps[1]!.blocks[1]!;
  assert.ok(result.t === "callout" && result.kind === "result");
  assert.equal(anchor("Move the backups, somewhere else"), "move-the-backups-somewhere-else");
});

test("a problem is its symptom and what to do, and a long text before the colon is none", () => {
  const [, , trouble] = parts("x\n\n## y\n\nz\n\n## If it does not work\n\n- **check failed** on the target in use: fix it there.\n- " + "a".repeat(100) + ": b");
  const items = trouble!.blocks[0]!.t === "ul" ? trouble!.blocks[0]!.items : [];
  const p = problem(items[0]!);
  assert.deepEqual(p?.symptom, [{ t: "bold", parts: [{ t: "text", v: "check failed" }] }, { t: "text", v: " on the target in use" }]);
  assert.deepEqual(p?.fix, [{ t: "text", v: "Fix it there." }]);
  assert.equal(problem(items[1]!), null);
});

test("a step keeps its first sentences and what one presses, the rest opens", () => {
  const long = "It takes a few minutes and you can close the page meanwhile, since the cell goes on.";
  const b = brief([{ t: "text", v: "Open the page of the app you want to have back, and look which of its backups is the right one. Then press " }, { t: "bold", parts: [{ t: "text", v: "Restore" }] }, { t: "text", v: `. ${long}` }], 10);
  assert.deepEqual(b?.more, [{ t: "text", v: long }]);
  assert.equal(b?.now.at(-1)?.t, "text");
  assert.equal(brief([{ t: "text", v: "Press it. Wait." }], 10), null);
});

const guide: Guide = {
  language: "en",
  areas: ["Get started", "Data and backups"],
  sections: [
    page("start", "Set up your cell", "Do these.\n\n1. Guide: Set where backups go. First, so data is safe.\n2. Guide: Restore data from a backup.\n\n## Next\n\n- more", "Get started"),
    page("backups", "Set where backups go", "Lead.\n\n## Set the target\n\n1. One.\n2. Two.\n3. Three.\n\n## If it does not work\n\n1. Not a step.\n\n## Details\n\nMore words."),
    page("restore", "Restore data from a backup", "Lead about copies.\n\n## Look into a backup as a copy\n\nOpen the copy and restore files one by one."),
  ],
};

test("the start path is the start page's steps that open another page, with why", () => {
  assert.deepEqual(startPath(guide).map((p) => [p.section.slug, p.why]), [["backups", "First, so data is safe."], ["restore", ""]]);
});

test("a page's steps count only what is visible, and its neighbours follow the guide's order", () => {
  assert.equal(measure(guide.sections[1]!).steps, 3);
  assert.deepEqual([neighbours(guide, "backups").prev?.slug, neighbours(guide, "backups").next?.slug], ["start", "restore"]);
  assert.deepEqual(neighbours(guide, "nope"), {});
});

test("the search ranks a title first, leaves out small words and points into a part whose heading holds every word", () => {
  assert.deepEqual(search(guide, "backup").map((h) => h.section.slug), ["backups", "restore", "start"]);
  const [copy] = search(guide, "how do I look into a copy");
  assert.equal(copy?.section.slug, "restore");
  assert.equal(copy?.id, "look-into-a-backup-as-a-copy");
  assert.equal(search(guide, "restore copy")[0]?.id, undefined);
  assert.deepEqual(search(guide, "  "), []);
  assert.deepEqual(search(guide, "zebra"), []);
});
