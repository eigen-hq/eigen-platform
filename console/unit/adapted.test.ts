// The two sources of an adapted app in words (E-497), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { collision, page, repo, standing, steps } from "../src/lib/adapted.ts";

test("a repository reads the same from its https, ssh and short link", () => {
  for (const url of ["https://git.example.org/team/wiki.git", "ssh://git@git.example.org/team/wiki", "git@git.example.org:team/wiki.git"]) assert.deepEqual(repo(url), { host: "git.example.org", path: "team/wiki" }, url);
  assert.deepEqual(repo("https://git.example.org:8443/team/wiki"), { host: "git.example.org", path: "team/wiki" });
  assert.equal(page("https://git.example.org:8443/team/wiki.git"), "https://git.example.org:8443/team/wiki");
  assert.equal(page("git@git.example.org:team/wiki.git"), "https://git.example.org/team/wiki");
});

test("the steps say where the last run stands or stopped", () => {
  const of = (...a: Parameters<typeof steps>) => steps(...a).map((s) => s.state).join(" ");
  const fit = { copy: "c", version: "v2.0.0" };
  const trial = (state: "Running" | "Passed" | "Failed" | "Skipped") => ({ state, at: "2026-12-01T10:00:00Z", message: "the app has no backup yet" });
  assert.equal(of(undefined, "checking"), "todo todo todo");
  assert.equal(of({ ...fit, result: "Collides" }, "collides"), "failed todo todo");
  assert.equal(of({ ...fit, result: "Fits" }, "checking"), "done todo todo");
  assert.equal(of({ ...fit, result: "BuildFails" }, "build"), "done failed todo");
  assert.equal(of({ ...fit, result: "Fits", trial: trial("Running") }, "checking"), "done done todo");
  assert.equal(of({ ...fit, result: "CopyFails", trial: trial("Failed") }, "copy"), "done done failed");
  assert.equal(of({ ...fit, result: "Fits", trial: trial("Skipped") }, "waits"), "done done skipped");
  assert.equal(of({ ...fit, result: "Fits", trial: trial("Passed") }, "current"), "done done done");
});

test("a collision reads as what happened, whatever Git calls it", () => {
  assert.match(collision("modify/delete"), /deleted/);
  assert.match(collision("contents"), /same place/);
  assert.match(collision("something new"), /same place/);
});

test("the list says up to date only of what runs", () => {
  const of = (state: Parameters<typeof standing>[0]["state"], behind = 0) => standing({ state, behind, line: "", security: 0 });
  assert.deepEqual([of("current"), of("build"), of("back"), of("pushed"), of("collides", 1), of("new", 3)], ["Up to date", "Needs a look", "Under way", "New commits", "1 version behind", "3 versions behind"]);
});
