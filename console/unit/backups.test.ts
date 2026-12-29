// Unit checks of the Backups page's headline (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { quoted } from "../src/lib/text.ts";
import { copiesLine, head, held, nextTry, nightSays, nightsOf, placeName, placeTag } from "../src/pages/backups/backups.ts";

const now = Date.parse("2026-12-14T12:00:00Z");
const wiki = { name: "wiki", title: "Wiki" } as never;
const done = { name: "wiki-1", app: "wiki", phase: "Completed", createdAt: "2026-12-14T02:00:00Z", completedAt: "2026-12-14T02:05:00Z" } as never;
const target = { configured: true, where: "s3://bucket" } as never;

test("the worst news wins the headline", () => {
  assert.equal(head({ apps: [wiki], backups: [done], target: { configured: false } as never }, now).dot, "wait");
  const failing = { ...(target as object), recheck: { state: "failed", target: "s3://bucket", message: "refused" } } as never;
  assert.equal(head({ apps: [wiki], backups: [done], target: failing }, now).title, "The backups cannot reach their target.");
  const gap = { app: "wiki", state: "failed", running: false } as never;
  assert.equal(head({ apps: [wiki], backups: [done], target, gaps: [gap] }, now).title, "Wiki is not backed up.");
});

test("a running backup or restore is the agent at work", () => {
  const running = { ...(done as object), phase: "Running", completedAt: null } as never;
  assert.equal(head({ apps: [wiki], backups: [running], target }, now).acting, true);
  const restore = { action: "restore", phase: "Running", app: "wiki" } as never;
  assert.equal(head({ apps: [wiki], backups: [done], target, changes: [restore] }, now).title, "Wiki comes back from a backup.");
});

test("all well says so, with when", () => {
  const h = head({ apps: [wiki], backups: [done], target, gaps: [] }, now);
  assert.equal(h.title, "Everything is backed up.");
  assert.match(h.sub, /^The last copy is from .* at .*, and it lies outside this server\. If the server breaks, I restore your data from there\.$/); // what a person asks (P7)
});

test("tonight's backup that has not run yet is no missed night", () => {
  // 01:00, the last backup ran at 02:05 the day before.
  const early = Date.parse("2026-12-15T01:00:00Z");
  const n = nightsOf([done], early);
  assert.equal(n.at(-1)!.state, "ok");
  assert.equal(new Date(n.at(-1)!.at).toDateString(), new Date(Date.parse("2026-12-14T12:00:00Z")).toDateString());
  // Two days without one: today is missed.
  assert.equal(nightsOf([done], Date.parse("2026-12-16T13:00:00Z")).at(-1)!.state, "miss");
});

test("the copies say where the backups are and which place needs a look (E-565)", () => {
  assert.equal(copiesLine({ configured: false } as never).need, true);
  assert.equal(copiesLine(target).statement, "A copy outside the cell");
  const ok = { state: "copied", started: "2026-12-14T03:04:00Z", copied: "2026-12-14T03:10:00Z", holds: "2026-12-14T03:04:00Z", current: true };
  const office = { name: "office", title: "Office NAS", where: "http://10.0.0.5/c", root: "c", added: "", local: true, copy: ok };
  const hel = { name: "hel", title: "Helsinki", where: "https://hel1/c", root: "c", added: "", copy: ok };
  const two = copiesLine({ ...(target as object), places: [office, hel] } as never);
  assert.equal(two.statement, "In 3 places outside the cell");
  assert.equal(two.caption, "");
  const broken = copiesLine({ ...(target as object), places: [office, { ...hel, copy: { ...ok, state: "failed" } }] } as never);
  assert.equal(broken.statement, "The copy to Helsinki failed");
  assert.equal(broken.need, true);
  assert.equal(placeTag({ ...hel, copy: undefined } as never).tag, "first copy soon");
  assert.equal(placeTag({ ...hel, copy: { ...ok, current: false } } as never).behind, true);
  assert.match(placeTag(hel as never, now).tag, /^complete, today at/);
});

test("a place's name comes from its title and never takes one in use", () => {
  assert.equal(placeName("Office NAS", []), "office-nas");
  assert.equal(placeName("Office NAS", ["office-nas"]), "office-nas-2");
  assert.equal(placeName("Zweiter Anbieter, Helsinki!", []), "zweiter-anbieter-helsinki");
  assert.equal(placeName("   ", []), "place");
});

test("a night says which apps are backed up, which are not and when it is tried again", () => {
  const app = (name: string) => ({ name: name.toLowerCase(), title: name }) as never;
  const b = (a: string, from: string, to: string, phase = "Completed", reason = "scheduled") => ({ name: a + from, app: a, phase, reason, createdAt: `2026-12-${from}:00Z`, completedAt: `2026-12-${to}:00Z` }) as never;
  const local = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });
  const apps = [app("Wiki"), app("Memos"), app("New")];
  const before = [b("wiki", "13T02:00", "13T02:05"), b("memos", "13T02:00", "13T02:05")];
  const says = (more: never[], gaps: never[] = []) => {
    const backups = [...before, ...more];
    return nightSays(nightsOf(backups, now).at(-1)!, { apps, backups, gaps }, now);
  };
  const wiki = b("wiki", "14T02:00", "14T02:05"), failed = b("memos", "14T02:00", "14T02:31", "Failed");
  // Hours lie between the night's run and the retry: no run length is made of them.
  assert.equal(says([wiki, failed, b("memos", "14T11:00", "14T11:05", "Completed", "retry")]).said, "Both apps are backed up, Memos after a second try.");
  const again = b("memos", "14T10:00", "14T10:31", "Failed", "retry");
  const r = says([wiki, failed, again], [{ app: "memos", state: "failed", schedule: "daily", running: false } as never]);
  assert.equal(r.said, `1 of 2 apps is backed up. Memos is not, I try again at about ${local("2026-12-14T14:31:00Z")}.`);
  assert.deepEqual(r.out.map((a) => a.name), ["memos"]);
  assert.equal(says([wiki]).said, "Both apps are backed up. Today's backup is done for Wiki, Memos follows on schedule.");
  // The line agrees with the page's head: all have a current backup.
  assert.equal(head({ apps, backups: [...before, wiki], gaps: [] }, now).title, "Everything is backed up.");
  // Neither a new app nor one whose newest backup failed counts, as the head says too.
  const gap = (state: string) => [{ app: "memos", state, schedule: "daily", running: false }] as never[];
  assert.equal(nightSays(nightsOf([wiki], now).at(-1)!, { apps, backups: [wiki], gaps: gap("new") }, now).said, "1 of 2 apps is backed up. Memos is new, its first backup follows.");
  assert.equal(head({ apps, backups: [wiki], gaps: gap("new") }, now).title, "Almost everything is backed up.");
  const good = b("memos", "14T02:00", "14T02:05"), later = b("memos", "14T11:30", "14T11:55", "Failed", "before an update");
  assert.equal(says([wiki, good, later], gap("failed")).said, `1 of 2 apps is backed up. Memos is not, I try again at about ${local("2026-12-14T12:05:00Z")}.`);
  // The schedule comes before the next retry; without one nobody tries again.
  assert.equal(nextTry(failed, "hourly"), Date.parse("2026-12-14T02:41:00Z"));
  assert.equal(nextTry(again, "hourly"), Date.parse("2026-12-14T11:00:00Z"));
  assert.equal(nextTry(again, "none"), undefined);
});

test("a failure names its cause right after what happened, and keeps the evidence apart", () => {
  const said = "backup.example.com did not pass its check. Nothing was added: fix it and try again.";
  assert.equal(quoted(said, "it does not accept the password Details: 403 Forbidden"), "backup.example.com did not pass its check. It does not accept the password. Nothing was added: fix it and try again. Details: 403 Forbidden");
  assert.equal(quoted("The last check failed.", "Nobody answers there."), "The last check failed. Nobody answers there.");
  assert.equal(quoted(said), said);
});

test("a backup that has not started says why, one under way does not", () => {
  const b = (phase: string, message: string) => held({ phase, message } as never);
  assert.equal(b("Running", "Es ist noch nicht losgegangen: auf dem Server ist kein Platz dafür Details: 0/2 nodes are available: 1 Too many pods."), "Es ist noch nicht losgegangen: auf dem Server ist kein Platz dafür");
  assert.deepEqual([b("Running", "volumes"), b("Failed", "The backup did not run: why"), b("Pending", "waiting for the backup of CRM")], ["", "", ""]);
});
