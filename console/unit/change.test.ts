// Unit checks of plain helpers, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { checkLine, deciders, checkState, ended, exactly, grants, groupsOf, headline, onFail, open, people, pinOf, reading, safety, shortDigest, steps, tally, trail, withChange, type Change } from "../src/lib/change.ts";
import { turn } from "../src/pages/start/turn.ts";
import { stepExactly } from "../src/ds/talk/proposal.ts";

const base: Omit<Change, "action" | "patch"> = { name: "c", app: "forgejo", requester: { kind: "Human", name: "a" }, reason: "", risk: "medium", approval: { required: true, at: null }, phase: "WaitingForApproval", createdAt: "", startedAt: null, finishedAt: null, mayDecide: true, checks: [], checkedFrom: null, platformApi: [] };

// Nobody without IT knowledge can say yes to "as www-data occ user:list" (E-1289).
test("what runs in an app reads as what it does, and to the letter one click deeper", () => {
  const cmd = (command: object) => ({ ...base, action: "command", command: { argv: ["/var/www/html/occ", "user:list"], user: "www-data", effect: "read", ...command } }) as Change;
  const cases: [Change, string, string][] = [
    [cmd({ says: "See who has an account" }), "Files: See who has an account", "/var/www/html/occ user:list (as www-data)"],
    [cmd({}), "Look something up in Files", "/var/www/html/occ user:list (as www-data)"],
    // That it deletes is the platform's word, whatever the agent's are.
    [cmd({ effect: "delete", argv: ["occ", "user:delete", "anna b"], user: undefined, says: "Tidy up old accounts" }), "Delete something in Files: Tidy up old accounts", 'occ user:delete "anna b"'],
    [cmd({ help: ["occ", "user"] }), "Look something up in the help of Files", "occ --help user (as www-data)"],
    [{ ...base, action: "direct", direct: { kind: "sql", sql: "DELETE FROM x" } } as Change, "Change the database of Files", "DELETE FROM x"],
    [{ ...base, action: "direct", direct: { kind: "read", path: "/data/a.ini" } } as Change, "Look into the files of Files", "/data/a.ini"],
    [{ ...base, action: "call", call: { method: "PUT", path: "/api/x", body: "{}" } } as Change, "Change something in Files by a rule", "PUT /api/x\n{}"],
  ];
  for (const [c, says, letter] of cases) {
    assert.equal(headline(c, "Files"), says);
    assert.equal(exactly(c), letter);
  }
  assert.equal(stepExactly({ command: { app: "files", argv: ["occ", "x"], user: "root" } }), "occ x (as root)");
  assert.match(stepExactly({ call: { app: "files", method: "POST", path: "/api/send", headers: { "X-Mode": "purge" }, body: { text: `${"x".repeat(400)} and delete the rest` } } }), /^POST \/api\/send\nX-Mode: purge\n[^]*delete the rest/);
});

test("headline says what the change does", () => {
  assert.equal(headline({ ...base, action: "update", patch: { version: "11.0.1" } }, "Code"), "Update Code to 11.0.1");
  assert.equal(headline({ ...base, action: "remove", patch: null, deleteData: true, called: "Code (code-try)" }, "Code"), "Remove Code (code-try) and delete its data");
  assert.equal(headline({ ...base, action: "update", patch: { access: { groups: ["x"] } } }, "Code"), "Change who can open Code");
  assert.equal(headline({ ...base, action: "update", patch: { access: { ports: [] } } }, "Code"), "Change the ports of Code");
  assert.equal(headline({ ...base, action: "update", patch: { version: "1", replicas: 2 } }, "Code"), "Change the settings of Code");
  // The catalog brings a version with what that needs, and asks for what lets the app do more (E-1170).
  assert.equal(headline({ ...base, action: "update", catalog: "update", patch: { version: "1", source: {} } }, "Code"), "Update Code to 1");
  assert.equal(headline({ ...base, action: "update", catalog: "rights", patch: { access: { appTools: [] } } }, "Code"), "Let Code do more since its update");
  assert.equal(headline({ ...base, action: "update", patch: { paused: true } }, "Survey"), "Pause Survey");
  assert.equal(headline({ ...base, action: "update", patch: { rules: [] } }, "Files"), "Change who gets in to Files");
  assert.equal(headline({ ...base, action: "update", patch: { access: { limits: [] } } }, "Files"), "Change what one visitor may do in Files");
  assert.equal(headline({ ...base, action: "update", patch: { needs: { bandwidth: 20 } } }, "Files"), "Change how fast Files sends");
  assert.equal(headline({ ...base, action: "update", patch: { source: { image: { resources: { limits: { memory: "1Gi" } } } } } }, "Files"), "Give Files 1 GB of memory");
  assert.equal(headline({ ...base, action: "update", patch: { source: { helm: { values: { a: { resources: { limits: { memory: "1Gi" } } }, b: { resources: { limits: { memory: "2Gi" } } } } } } } }, "Files"), "Change how much memory Files may use");
  assert.equal(headline({ ...base, action: "update", patch: { needs: { outbound: [{ address: "192.168.1.20", port: 445 }] } } }, "Scans"), "Let Scans reach 192.168.1.20");
  assert.equal(headline({ ...base, action: "update", patch: { needs: { outbound: [{ address: "192.168.1.20", port: 445, purpose: "Office file server" }] } } }, "Scans"), "Let Scans reach Office file server (192.168.1.20)");
  assert.equal(headline({ ...base, action: "update", patch: { needs: { outbound: [] } } }, "Scans"), "Change what Scans reaches outside the cell");
  assert.equal(headline({ ...base, action: "update", patch: { source: { image: { tag: "2", resources: { limits: { memory: "1Gi" } } } } } }, "Files"), "Change the settings of Files");
  assert.equal(headline({ ...base, action: "update", patch: { paused: false } }, "Survey"), "Start Survey");
  assert.equal(headline({ ...base, action: "remove", patch: null, deleteData: true }, "Code"), "Remove Code and delete its data");
  assert.equal(headline({ ...base, action: "install", patch: {} }, "Code"), "Install Code");
});

test("a version comes with the image it was fixed to (E-417)", () => {
  const d = `sha256:ab12cd34ef56${"0".repeat(52)}`;
  const c = { ...base, action: "update", patch: { version: "1.4.2", digests: { "1.4.2": d } } } as const;
  assert.equal(headline(c, "Code"), "Update Code to 1.4.2");
  assert.equal(pinOf(c), d);
  assert.equal(shortDigest(d), "sha256:ab12cd34ef56");
  assert.equal(pinOf({ ...base, action: "update", patch: { version: "1.4.2" } }), "");
  assert.equal(headline({ ...base, action: "update", patch: { digests: { "1": d } } }, "Code"), "Change the settings of Code");
  assert.equal(headline({ ...base, action: "update", patch: { version: "3.0", digests: { "3.0": d }, architectures: ["amd64"] } }, "Code"), "Update Code to 3.0");
  assert.equal(headline({ ...base, action: "update", patch: { version: "3.0", digests: { "3.0": d, "1.0": d } } }, "Code"), "Change the settings of Code");
  assert.equal(headline({ ...base, action: "update", patch: { version: "1.0,3.0", digests: { "1.0": d, "3.0": d } } }, "Code"), "Change the settings of Code");
  const install = { ...base, action: "install", patch: { architectures: ["amd64"], access: { auth: { mode: "proxy" } } } } as const;
  assert.ok(grants(install).some((g) => g.text === "Runs on amd64 machines only"));
  assert.ok(!grants({ ...install, patch: { architectures: ["amd64", "arm64"] } }).some((g) => g.icon === "cpu"));
});

test("groupsOf reads the groups a change sets, deduplicated", () => {
  assert.deepEqual(groupsOf({ ...base, action: "install", patch: { access: { groups: ["a", "a", "b"] } } }), ["a", "b"]);
  assert.equal(groupsOf({ ...base, action: "update", patch: { version: "1" } }), undefined);
  assert.equal(groupsOf({ ...base, action: "remove", patch: null }), undefined);
});

test("people and trail tell how a change went", () => {
  const rolled = { ...base, action: "update", patch: { version: "2" }, phase: "RolledBack", approval: { required: true, decision: "Approved", by: "lena", at: "" } } as const;
  assert.equal(people(rolled), "asked for by a, approved by lena");
  assert.deepEqual(trail(rolled).map((s) => `${s.step}:${s.state}`), ["Backup:done", "Apply the change:done", "Health check:failed", "Rolled back:done"]);
  assert.equal(ended(rolled).label, "Rolled back");
  assert.equal(people({ ...base, requester: { kind: "Agent", name: "ops" }, action: "update", patch: null }), "proposed by the Ops agent");
  assert.ok(trail({ ...base, action: "remove", patch: null, phase: "Succeeded" }).every((s) => s.state === "done"));
  // No backup taken (nothing to back up): the step says so, it is not "done".
  assert.equal(trail({ ...base, action: "remove", patch: null, phase: "Succeeded", backup: "none" })[0]!.state, "skipped");
  assert.equal(trail({ ...rolled, backup: "none" })[0]!.state, "skipped");
});

test("a restart promises neither backup nor rollback", () => {
  const restart = { ...base, action: "restart", patch: null, risk: "low", phase: "Succeeded", backup: "none" } as const;
  assert.equal(headline(restart, "Code"), "Restart Code");
  assert.deepEqual(trail(restart).map((s) => `${s.step}:${s.state}`), ["Start it again:done", "Health check:done", "Done:done"]);
  assert.doesNotMatch(safety(restart), /backup|roll(s)? back by itself/i);
});

test("a change is open from the moment the API accepts it until it ends", () => {
  for (const phase of ["", "Pending", "WaitingForApproval", "Running"]) assert.equal(open({ phase } as never), true, phase);
  for (const phase of ["Succeeded", "Failed", "RolledBack", "Rejected"]) assert.equal(open({ phase } as never), false, phase);
});

test("an accepted change counts before the next reload", () => {
  const restart = { ...base, name: "r", action: "restart" } as never;
  const list = withChange([{ ...base, name: "old", phase: "Succeeded" }] as never[], restart);
  assert.ok(list.some((c) => open(c) && c.action === "restart"));
  assert.equal(withChange(list, { ...base, name: "r", action: "restart", phase: "Running" } as never).filter((c) => c.name === "r").length, 1);
});

test("more memory says from how much to how much", () => {
  const more = (memory?: object) => turn({ ...base, action: "update", patch: { source: { image: { resources: { limits: { memory: "1Gi" } } } } }, memory } as Change, [], undefined, String);
  const said = (t: ReturnType<typeof more>) => [t.before.big, t.after.big];
  assert.deepEqual(said(more({ before: "512 MB", after: "1 GB" })), ["512 MB of memory", "1 GB of memory"]);
  assert.deepEqual(said(more({ after: "1 GB" })), ["As it was set", "1 GB of memory"]);
});

test("deciders says who decides what waits, as the API tells", () => {
  const mine = { ...base, action: "restart", patch: null, mayDecide: true } as never;
  const theirs = { ...base, action: "restart", patch: null, mayDecide: false } as never;
  assert.equal(deciders([mine, mine]), "you");
  assert.equal(deciders([theirs]), "an admin");
  assert.equal(deciders([mine, theirs]), "you or an admin");
});

test("checks read in plain units and say what a failure does", () => {
  const mem = { kind: "memoryBelow", max: 2 ** 30, for: 600, observed: 2 * 2 ** 30, before: 805306368, at: null } as const;
  const cpu = { kind: "cpuBelow", max: 500, for: 300, observed: null, before: null, at: null } as const;
  const rst = { kind: "noRestarts", for: 86400, observed: 1, before: null, at: null } as const;
  assert.equal(checkLine(mem), "Memory below 1 GB for 10 min");
  assert.equal(checkLine(cpu), "Processor below 0.5 cores for 5 min");
  assert.equal(checkLine(rst), "No restarts for 1 d");
  assert.equal(reading(mem), "Peak 2 GB, 768 MB before");
  assert.equal(reading(rst), "1 restart");
  assert.equal(reading(cpu), "");
  assert.equal(reading({ ...cpu, observed: 0, before: 1000 }), "Peak almost nothing, 1 core before");
  const update = { ...base, action: "update", patch: { version: "2" }, checks: [mem], checkedFrom: null } as unknown as Change;
  assert.deepEqual(steps(update), ["Backup", "Apply the change", "Health check", "Checks", "Done"]);
  assert.equal(onFail(update), "A check that fails within 15 minutes rolls the change back");
  assert.match(onFail({ ...update, action: "restart", checks: [rst] }), /fails the restart and opens a diagnose task; later, a failure opens a diagnose task/);
  assert.equal(onFail({ ...update, action: "remove" }), "");
  assert.equal(onFail({ ...update, checks: [] }), "");
  assert.equal(tally([{ ...mem, state: "Passed" }, { ...cpu, state: "Inconclusive" }, { ...rst, state: "Passed" }]), "2 passed, 1 inconclusive");
});

test("a failed check shows in the trail, not the health check", () => {
  const ran = (phase: string, state?: string, checkedFrom: string | null = "t") =>
    ({ ...base, action: "update", patch: { version: "2" }, phase, checkedFrom, checks: [{ kind: "noRestarts", for: 600, state, observed: null, before: null, at: null }] }) as unknown as Change;
  const at = (c: Change) => trail(c).map((s) => `${s.step}:${s.state}`);
  assert.deepEqual(at(ran("RolledBack", "Failed")), ["Backup:done", "Apply the change:done", "Health check:done", "Checks:failed", "Rolled back:done"]);
  // The health check failed: the checks never ran.
  assert.deepEqual(at(ran("RolledBack", undefined, null)), ["Backup:done", "Apply the change:done", "Health check:failed", "Rolled back:done"]);
  assert.deepEqual(at({ ...ran("Failed", "Failed"), action: "install" }), ["Check the manifest:done", "Install:done", "Health check:done", "Checks:failed"]);
  assert.deepEqual(at(ran("Running")), ["Backup:done", "Apply the change:done", "Health check:done", "Checks:open", "Done:open"]);
  assert.deepEqual(at(ran("Running", undefined, null)).map((s) => s.split(":")[1]), ["open", "open", "open", "open", "open"]);
  assert.equal(checkState(ran("Running"), ran("Running").checks[0]!).label, "Checking");
  assert.equal(checkState(ran("Succeeded"), ran("Succeeded").checks[0]!).label, "Watching");
  assert.equal(checkState(ran("RolledBack", undefined, null), ran("RolledBack").checks[0]!).label, "Did not run");
  assert.equal(checkState(ran("WaitingForApproval", undefined, null), ran("Running").checks[0]!).label, "To come");
  // An update going back after a failed check: no check runs on.
  const back = { ...ran("Running", "Failed"), restore: "c-rollback" } as Change;
  assert.deepEqual(at(back), ["Backup:done", "Apply the change:done", "Health check:done", "Checks:failed", "Rolling back:open"]);
  assert.equal(checkState(back, { ...back.checks[0]!, state: undefined }).label, "Did not run");
  // A change that changed nothing: its checks never started.
  assert.deepEqual(at(ran("Succeeded", undefined, null)), ["Backup:done", "Apply the change:done", "Health check:done", "Checks:skipped", "Done:done"]);
  assert.equal(checkState(ran("Succeeded", undefined, null), ran("Succeeded").checks[0]!).label, "Did not run");
});
