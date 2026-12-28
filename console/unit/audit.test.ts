// The audit log's export, with a slow fake API.
import { test } from "node:test";
import assert from "node:assert/strict";
import { auditCsv, fits, type Filter } from "../src/lib/audit.ts";
import { readAsk } from "../src/lib/auditask.ts";

const act = (id: string, actorKind: "person" | "agent" | "operator", outcome?: "succeeded" | "failed") => ({
  id, actorKind, actor: actorKind === "operator" ? "cell-operator" : "alice", action: "createUser", targets: ["user/bob"], startedAt: "2026-11-29T10:00:00Z", outcome,
});

test("an export reads every page with the period and filter it started with", async () => {
  const pages: Record<string, { actions: ReturnType<typeof act>[]; next?: string }> = {
    "": { actions: [act("4", "person"), act("3", "agent")], next: "3" },
    "3": { actions: [act("2", "person", "failed"), act("1", "operator")] },
  };
  const asked: string[] = [];
  let since = "2026-11-23T00:00:00.000Z";
  let filter: Filter = "person";
  const done = auditCsv(
    async (from, before) => {
      asked.push(`${from} ${before ?? ""}`);
      since = "2026-09-01T00:00:00.000Z"; // the period and filter change while a page is on its way
      filter = "all";
      await new Promise((r) => setTimeout(r, 5));
      return pages[before ?? ""];
    },
    since,
    filter,
    new Date("2026-11-30T12:00:00Z"),
  );
  const { name, body } = await done;
  assert.deepEqual(asked, ["2026-11-23T00:00:00.000Z ", "2026-11-23T00:00:00.000Z 3"]);
  assert.equal(name, "audit-2026-11-23-to-2026-11-30.csv");
  const ids = body.trim().split("\n").slice(1).map((l) => l.split(",")[0]);
  assert.deepEqual(ids, ['"4"', '"2"']);
  assert.ok(since && filter); // changed, and not read by the export
});

test("what broke is found by asking for it, by its filter, and an attack under security too", async () => {
  const ctx = { people: { jonas: "Jonas Keller" }, apps: { nextcloud: "Nextcloud" } };
  const asked = (q: string) => readAsk(q, ctx, Date.parse("2026-12-24T10:00:00Z"));
  const night = asked("Was Nextcloud down last night?");
  assert.deepEqual([night.kind, night.target, night.span?.label], ["incident", "app/nextcloud", "last night"]);
  assert.ok(night.span!.to - night.span!.from <= 15 * 3_600_000);
  assert.equal(asked("What broke this month?").kind, "incident");
  assert.equal(asked("What did not go through this week?").kind, "failed");
  for (const q of ["Who restored Nextcloud?", "Who brought back Nextcloud?", "Did Jonas bring back Nextcloud?"]) assert.equal(asked(q).word, "restore", q);
  assert.equal(asked("When did Jonas shut down his account?").kind, undefined);
  const { readAsk: gefragt } = (await import("../i18n/de/lib/auditask.ts")) as typeof import("../src/lib/auditask.ts");
  assert.equal(gefragt("Ist letzte Nacht etwas ausgefallen?", ctx).kind, "incident");
  assert.equal(gefragt("Was hat diese Woche nicht geklappt?", ctx).kind, "failed");
  const saw = (action: string) => (["incident", "security", "operator", "failed"] as Filter[]).filter((f) => fits({ ...act("1", "operator"), action }, f));
  assert.deepEqual(saw("noticeOutage"), ["incident", "operator"]);
  assert.deepEqual(saw("noticeAttack"), ["incident", "security", "operator"]);
  assert.deepEqual(saw("backup"), ["operator"]);
});
