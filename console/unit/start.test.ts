// Unit checks of the Start page's tiles (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { appBadge, hero } from "../src/lib/home.ts";
import { nights } from "../src/lib/nights.ts";
import { atOnce, calmly, downs, inOrder, tiles, together, waits, wishes, type Data } from "../src/pages/start.ts";

const DAY = 864e5;
const now = Date.parse("2026-12-14T12:00:00Z");
const app = (name: string, phase = "Ready", up = phase === "Ready", extra = {}) =>
  ({ name, phase, groups: [], open: false, cutOff: false, lastBackup: null, conditions: [{ type: "Ready", status: up ? "True" : "False" }], ...extra }) as never;
const backup = (daysAgo: number, phase = "Completed") => {
  const at = new Date(now - daysAgo * DAY).toISOString();
  return { name: `b${daysAgo}${phase}`, app: "wiki", phase, createdAt: at, completedAt: at } as never;
};
const noMark = () => undefined;

test("a night is backed up, failed first, or missed, from the first backup on", () => {
  const n = nights([backup(0), backup(1, "Failed"), backup(1), backup(3, "Failed")], now, 5);
  assert.deepEqual(
    n.map((x) => x.state),
    ["miss", "miss", "late", "ok"],
  );
  assert.equal(n.at(-1)!.label, "Today: backed up");
  assert.equal(n.at(-2)!.label, "Yesterday: backed up, after a second try");
  assert.deepEqual(nights([], now), []);
  // An app that never made it that night, by a failure or because nothing ran, is not "backed up".
  const crm = (daysAgo: number, phase?: string) => ({ ...(backup(daysAgo, phase) as object), app: "crm" }) as never;
  const wiki = [0, 1, 2, 3, 4].map((d) => backup(d));
  const apps = [{ name: "wiki", title: "Wiki" }, { name: "crm", title: "CRM" }] as never[];
  const two = nights([...wiki, crm(4), crm(3), crm(2, "Failed"), crm(0)], now, 5, apps);
  assert.deepEqual(two.map((x) => x.state), ["ok", "ok", "part", "part", "ok"]);
  assert.equal(two[2]!.label, "2 days ago: backed up, except CRM");
  // One backed up now and then, and one that is gone, are not missing.
  assert.deepEqual(nights([...wiki, crm(4)], now, 5, apps).map((x) => x.state), ["ok", "ok", "ok", "ok", "ok"]);
  assert.deepEqual(nights([...wiki, crm(1, "Failed")], now, 5, apps.slice(0, 1)).map((x) => x.state), ["ok", "ok", "ok", "ok", "ok"]);
});

test("an app's badge says what goes on, none when all is well", () => {
  assert.equal(appBadge(app("wiki")), "");
  assert.equal(appBadge(app("wiki", "Installing", false)), "new");
  assert.equal(appBadge(app("wiki", "Updating")), "upd");
  assert.equal(appBadge(app("wiki", "NeedsAttention", false)), "need");
  assert.equal(appBadge(app("wiki", "NeedsAttention", false), [{ app: "wiki", phase: "Running" } as never]), "work");
});

test("a tile whose data did not come is left out", () => {
  const d: Data = { apps: [app("wiki"), app("notes", "NeedsAttention", false)], changes: [] };
  assert.deepEqual(tiles(d, noMark).map((t) => t.key), ["apps"]);
  assert.deepEqual(tiles({ ...d, backups: [], capacity: { enough: true, memory: { size: 8e9, reserved: 4e9 } } as never }, noMark).map((t) => t.key), ["apps", "backup", "store"]);
  const apps = tiles(d, noMark)[0]!;
  assert.equal(apps.state, "bad");
  assert.equal(apps.caption, "1 running, 1 needs a look");
});

test("storage says how long it lasts, and asks when it is nearly full", () => {
  const room = { size: 8e9, reserved: 4e9 };
  const cap = (used: number, growth: number) => ({ enough: true, summary: "Fine.", memory: room, cpu: { size: 4, reserved: 1 }, disk: { size: 100e9, used, images: 0, growth }, reasons: [] }) as never;
  const store = (c: never) => tiles({ apps: [], changes: [], capacity: c }, noMark).find((t) => t.key === "store")!;
  assert.equal(store(cap(60e9, 40e9 / 300)).caption, "used, lasts about 10 months");
  assert.equal(store(cap(60e9, 40e9 / 300)).state, undefined);
  const full = store(cap(95e9, 1e9));
  assert.equal(full.caption, "full in about 5 days");
  assert.equal(full.state, "wait");
  // One machine alone, and what the cell's sum does not know: as the pages behind it say (E-1333).
  const node = (name: string, used: number, diskGrowth?: number) => ({ name, ready: true, disk: 50e9, diskUsed: used, diskGrowth });
  const on = (c: never, ...nodes: unknown[]) => tiles({ apps: [], changes: [], capacity: c, nodes: nodes as never }, noMark).find((t) => t.key === "store")!;
  assert.deepEqual([on(cap(58e9, 0), node("a", 46e9, 1e9), node("b", 12e9, 0))].map((t) => [t.caption, t.state]), [["used; one machine runs short", "wait"]]);
  assert.deepEqual([on(cap(78e9, 0), node("a", 39e9), node("b", 39e9))].map((t) => [t.caption, t.state]), [["used, no room for a new app", undefined]]);
  assert.equal(on(cap(58e9, 0), node("a", 29e9), node("b", 29e9)).caption, "used", "no pace was measured");
  // The page's one answer says it too, to who can do something about it.
  const waiting = (c: never, admin: boolean) => waits({ apps: [], changes: [], capacity: c }, admin).map((w) => w.question);
  assert.deepEqual(waiting(cap(95e9, 1e9), true), ["The storage is full in about 5 days"]);
  assert.deepEqual([...waiting(cap(95e9, 1e9), false), ...waiting(cap(60e9, 40e9 / 300), true)], []);
});

test("an AI provider that refuses is an admin's to solve, and says what waits (E-1055)", () => {
  const f = { id: "models/anthropic", layer: "platform", component: "anthropic", severity: "warn", detail: "It has no credit left. The agents wait. What to do: add credit there.", since: "", confirmed: false };
  const d = { apps: [], changes: [], spend: { thisMonth: [], currency: "EUR" }, findings: { problems: [], warnings: [], all: [f] } } as unknown as Data;
  assert.deepEqual(waits(d, true).map((w) => [w.question, w.sub, w.href]), [["The AI provider anthropic refuses the cell", "It has no credit left. The agents wait.", "/ai"]]);
  assert.deepEqual(waits(d, false), []);
  // The API says it in the person's language.
  const de = { ...d, findings: { problems: [], warnings: [], all: [{ ...f, detail: "Das Guthaben ist leer. Die Agenten warten. Das hilft: Lade dort Guthaben auf." }] } } as unknown as Data;
  assert.equal(waits(de, true)[0]!.sub, "Das Guthaben ist leer. Die Agenten warten.");
  const tile = tiles(d, noMark).find((t) => t.key === "ai")!;
  assert.deepEqual([tile.state, tile.caption], ["wait", "The AI provider anthropic refuses the cell"]);
});

test("without a place for backups the tile says so, whatever failed for want of one", () => {
  const steps = (state: string) => ({ steps: [{ id: "backups", state }] }) as never;
  const tile = (state: string, backups: never[]) => tiles({ apps: [app("wiki")], changes: [], backups, setup: steps(state) }, noMark).find((t) => t.key === "backup")!;
  assert.deepEqual([tile("later", [backup(1, "Failed")]).hero, tile("later", [backup(1, "Failed")]).tone, tile("open", []).hero], ["No place yet", undefined, "No place yet"]);
  assert.equal(tile("done", [backup(1, "Failed")]).caption, "the last backup failed");
});

test("what waits leads with what is most urgent, and an admin's alone stays an admin's", () => {
  const cut = app("wiki", "Ready", true, { cutOff: true, badPackage: true });
  const misfit = app("crm", "Ready", true, { adapted: { state: "collides", line: "A new version came." } });
  const d: Data = { apps: [cut, misfit], changes: [] };
  assert.deepEqual(waits(d, true).map((w) => w.key), ["cut/wiki", "misfit/crm"]);
  // Only what brings a bad package is said to: one cut off for what it did has its alert, and without one only that it is off.
  const both: Data = { apps: [cut, app("huddle", "Ready", true, { cutOff: true })], changes: [] };
  assert.deepEqual(waits(both, true, ["huddle"]).map((w) => w.question), ["wiki brought a malicious package."]);
  assert.deepEqual(waits(both, true).map((w) => w.question), ["wiki brought a malicious package.", "huddle is disconnected from the network."]);
  assert.match(hero([both.apps[1]!], [], (n) => n).lines[1], /^Nobody gets in/);
  assert.match(hero([cut], [], (n) => n).lines[1], /malicious package/);
  // Bringing a cut-off app back is an admin's.
  assert.deepEqual(waits(d, false).map((w) => w.key), ["misfit/crm"]);
  assert.equal(waits(d, true).find((w) => w.key === "misfit/crm")!.href, "/apps/crm#changes");
});

test("what stops the company soon comes before what an app would like to know, and the setup last", () => {
  const w = (key: string, soon = false) => ({ key, soon }) as never;
  const i = (id: string, kind: string, priority?: number) => ({ id, kind, priority }) as never;
  const cards = inOrder([w("cut/wiki"), w("storage", true), w("setup/mail")], [i("urgent", "app", 1), i("change", "change"), i("hr", "app", 5)]);
  assert.deepEqual(cards.map((c) => c.key), ["cut/wiki", "urgent", "change", "storage", "hr", "setup/mail"]);
});

test("the list has one row for what belongs together, and one press only where its headline says all (E-1835)", () => {
  const w = (key: string, apps?: string[]) => ({ key, w: { key, apps } }) as never;
  const alert = (key: string, app: string) => ({ key, i: { id: key, kind: "alert", app } }) as never;
  const rows = (cards: never[], alone?: (k: { key: string }) => boolean) => together(cards, alone).map((r) => [r.card.key, r.also.map((k) => k.key)]);
  // What the apps brought leads, whichever came first, and takes the alarms of each of them.
  assert.deepEqual(rows([alert("a", "habits"), alert("b", "polls"), w("cut", ["habits", "polls"]), alert("c", "habits"), alert("d", "wiki")]), [["cut", ["a", "b", "c"]], ["d", []]]);
  assert.deepEqual(rows([w("x"), w("y"), alert("a", "wiki"), alert("b", "wiki")]), [["x", []], ["y", []], ["a", ["b"]]]);
  // An answered one keeps its own row, which says what became of it.
  assert.deepEqual(rows([w("cut", ["habits"]), alert("a", "habits")], (k) => k.key === "a"), [["cut", []], ["a", []]]);

  const answers = [{ answer: "yes" }, { answer: "no" }, { answer: "malicious" }] as never;
  const i = (kind: string, more = {}) => ({ kind, ...more }) as never;
  assert.deepEqual([atOnce(i("change"), answers, true)?.answer, atOnce(i("change"), answers, false), atOnce(i("alert"), answers, false)?.answer, atOnce(i("question"), answers, false), atOnce(i("app"), answers, false)], ["yes", undefined, "malicious", undefined, undefined]);
  // What takes something for good, sends a text or runs several steps is read first.
  for (const more of [{ means: "Its data goes for good." }, { text: "Dear Ms Berger" }, { with: [{}] }, { does: [{}] }]) assert.equal(atOnce(i("proposal", more), answers, false), undefined);
});

const outage = (id: string, target: string, startedAt: string, endedAt?: string) => ({ id, action: "noticeOutage", targets: [target], startedAt, endedAt }) as never;

test("what was down is said until a day after it is over, before anything that only could be better (E-1321)", () => {
  const d: Data = { apps: [app("wiki", "Ready", true, { title: "Wiki" })], changes: [], broke: { actions: [outage("1", "app/wiki", "2026-12-14T03:12:00Z", "2026-12-14T03:52:00Z"), outage("2", "app/gone", "2026-12-10T03:00:00Z", "2026-12-10T05:00:00Z")] } };
  assert.deepEqual(downs(d).map((x) => [x.name, (x.to! - x.from) / 6e4]), [["Wiki", 40], ["gone", 120]]);
  const said = calmly(d, true, now);
  assert.equal(said.title, "Everything is running again.");
  assert.match(said.line, /^Wiki was down .* from .* to .*\. You need not do anything\.$/);
  assert.match(said.beside!, /^Wiki was down .* from .* to .* and runs again\.$/);
  assert.equal(calmly(d, true, now + DAY).line, "Nothing waits for you.");
  assert.equal(calmly(d, true, now + DAY, true).line, "As far as I can see, nothing waits.");
  // Two at once are counted; one that still lasts is no news of the past.
  const two = { ...d, broke: { actions: [outage("1", "app/wiki", "2026-12-14T03:12:00Z", "2026-12-14T03:52:00Z"), outage("3", "node/m2", "2026-12-14T06:00:00Z", "2026-12-14T06:10:00Z"), outage("4", "part/keycloak", "2026-12-14T11:50:00Z")] } };
  assert.match(calmly(two, true, now).line, /^Two times/);
  // While the entrance is away all of it is; a pause of the checks, as it was written until E-1258, nobody noticed.
  const parts = { ...d, broke: { actions: [outage("1", "part/entrance", "2026-12-14T03:12:00Z", "2026-12-14T03:14:00Z"), outage("2", "part/keycloak", "2026-12-14T03:10:00Z"), outage("3", "part/cell-metrics", "2026-12-14T03:08:00Z"), outage("4", "cell", "2026-12-14T03:00:00Z", "2026-12-14T03:04:00Z")] } };
  assert.deepEqual(downs(parts).map((x) => x.name), ["Everything", "the sign-in", "a part of the platform"]);
  assert.ok(downs(parts).every((x) => x.href === "/audit"), "a part of the platform is no machine: its record tells more, not Storage");
  assert.match(calmly({ ...d, broke: { actions: parts.broke.actions.slice(0, 1) } }, true, now).line, /^Everything was down /);
});

const layer = (key: string, more: object) => ({ key, icon: "key", label: key, note: "", value: "", done: false, tone: "warn", gap: `${key} is open.`, ...more }) as never;

test("Start never says less than the pages behind it: no copy, then a gap a person can close (E-1320, E-1323)", () => {
  const setup = { steps: [{ id: "backups", state: "later" }] } as never;
  const d: Data = { apps: [app("wiki")], changes: [], setup, layers: [layer("second", {}), layer("holes", { mine: true })] };
  assert.equal(calmly(d, true, now).href, "/setup#backups");
  assert.equal(calmly(d, false, now).line, "Nothing waits for you.");
  assert.equal(calmly({ ...d, setup: undefined }, true, now).line, "Nothing waits for you. One thing would protect you better.");
  assert.equal(calmly({ ...d, setup: undefined, layers: [layer("holes", { mine: true })] }, true, now).href, undefined);
});

test("the line under a calm headline says what goes on: a move by itself, then what the agent recommends in a letter", () => {
  const d: Data = { apps: [app("wiki")], changes: [], switchover: { move: { title: "Microsoft 365", stage: "copy" } } as never, layers: [layer("second", {})] };
  const letter = { line: "I looked after everything and recommend two things.", task: "round-1" };
  assert.deepEqual([calmly(d, true, now, false, letter).href, calmly(d, true, now, false, letter).beside], ["/move", "Your move from Microsoft 365 is under way."]);
  const own = { ...d, switchover: { move: { title: "Microsoft 365", stage: "copy", next: { say: "x" } } } as never };
  assert.equal(calmly(own, true, now, false, letter).href, "/agents/round-1");
  assert.equal(calmly(own, true, now).href, "/security");
});

test("what people come for leads right there, and an empty cell offers only what makes sense in it", () => {
  assert.deepEqual(wishes(true).map((w) => w.href), ["/team#invite", "/catalog", "/backups#back", "/evidence"]);
  assert.deepEqual(wishes(true, true).map((w) => w.href), ["/catalog", "/team#invite"]);
  assert.deepEqual(wishes(false), []);
});

test("the way over from Microsoft or Google stands on Start in the first months, or once the mail is found there, and goes with the move", () => {
  const at = (days: number) => ({ startedAt: new Date(now - days * DAY).toISOString(), steps: [] }) as never;
  const move = (switchover: unknown, days: number) => wishes(true, false, { switchover: switchover as never, setup: at(days) }, now).find((w) => w.href === "/move")?.label;
  assert.equal(move({ mail: true }, 5), "Move here from Microsoft or Google");
  assert.equal(move({ mail: true, found: "microsoft" }, 400), "Move here from Microsoft 365");
  assert.equal(move({ mail: true }, 400), undefined);
  assert.equal(move({ mail: true, move: { stage: "copy" } }, 5), undefined);
  assert.equal(move(undefined, 5), undefined, "not read, so nothing is offered that may be under way");
});

test("an app has one name on all of Start, the one its people use (E-1334)", () => {
  const d: Data = { apps: [app("vault", "Ready", true, { title: "Vaultwarden", usedFor: "Passwords" }), app("wiki", "Ready", true, { title: "Wiki", usedFor: "Notes" }), app("docs", "Ready", true, { title: "Docs", usedFor: "Notes" })], changes: [], broke: { actions: [outage("1", "app/vault", "2026-12-14T03:12:00Z", "2026-12-14T03:52:00Z")] } };
  const shown = tiles({ ...d, tasks: [] } as Data, () => undefined)[0]!.visual;
  assert.deepEqual(shown.kind === "apps" && shown.apps.map((a) => a.title), ["Passwords", "Wiki", "Docs"], "a word two apps share says neither");
  assert.equal(downs(d)[0]!.name, "the app Passwords");
  const own = { ...d, apps: d.apps.map((a) => (a.name === "vault" ? { ...a, title: "Safe", named: true } : a)) };
  assert.equal(downs(own)[0]!.name, "Safe", "a name the company gave it comes first (E-1336)");
  assert.match(calmly(d, true, now).line, /^The app Passwords was down /);
});

test("a serious hole whose update waits for approval is a card for an admin (E-1323)", () => {
  const vulns = { apps: [{ app: "wiki", title: "Wiki", takesUpdates: false, check: { update: "2", fixable: { critical: 1, high: 1 }, counts: { critical: 1, high: 1 } } }] };
  const d = { apps: [app("wiki")], changes: [], vulns } as unknown as Data;
  assert.deepEqual(waits(d, false), []);
  assert.deepEqual(waits(d, true).map((w) => [w.key, w.question, w.href]), [["holes/wiki", "Shall I update Wiki?", "/updates"]]);
});
