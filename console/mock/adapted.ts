// Apps that run a company's changed copy of a project (E-497) in the mock:
// Vikunja, whose changes do not fit its project's new version, Umami, whose
// changes do, and Etherpad, which runs as its project makes it. MOCK_FIT
// shows Vikunja in another state: build, copy, unrelated, waits, new, pushed,
// checking or current.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type State = S["Adaptation"]["state"];
type Deploy = S["Deploy"];

const COPY = "https://git.acme.example/it/vikunja";
const PROJECT = "https://github.com/go-vikunja/vikunja";
const [ON, OUT] = ["v2.7.1", "v2.8.0"];
const [MIN, HOUR, DAY] = [60_000, 3_600_000, 86_400_000];

const department = { id: "3f2a9c1", subject: "Show the department on every task" };
const share = { id: "91bd004", subject: "Hide the share button, we never share outside" };
const fits: S["DeployFit"] = {
  result: "Fits", version: OUT, copy: "3f2a9c17be0c41d2a5f0c5b8d1e6a7f09c3b2e41", project: "5d0e7714c2a94b7f8a1be3d06f9c2758ab41e0d3", base: "a2471f95de3860bb71c94c0f2d8e5a6b37f1c08e", baseVersion: ON, tree: "e0b1c6d2f4a89753b1c0d4e6f8a2b3c4d5e6f708",
  commits: [department, share], commitCount: 2,
  files: ["frontend/src/components/tasks/TaskDetail.vue", "pkg/models/tasks.go", "pkg/models/tasks_test.go"], fileCount: 3,
  security: ["CVE-2026-28811", "GHSA-7rqm-24pw-3jxc"],
};
const collides: S["DeployFit"] = {
  ...fits, result: "Collides", tree: undefined, collisionCount: 2,
  collisions: [
    { path: "pkg/models/tasks.go", kind: "contents", lines: ["118-131", "402-409"], ours: [department], theirs: [{ id: "b81c2fe", subject: "refactor(tasks): move the fields of a task to their own struct" }] },
    { path: "frontend/src/components/tasks/TaskDetail.vue", kind: "modify/delete", ours: [share], theirs: [{ id: "7aa0e13", subject: "feat(frontend): new detail view" }] },
  ],
};
const backup = { backup: "vikunja-nightly-0" };

// The task as the API writes it (fitTask in internal/api/adapted.go).
const TASK = `# Put our changes on Vikunja v2.8.0

Our company runs a changed copy of Vikunja.
The project brought out v2.8.0, and our changes do not fit it: 2 files collide.
Nothing is down: the app stays on v2.7.1 with our changes until this is solved.

## The two sources

- Our copy: ${COPY}, main, commit 3f2a9c1
- The project: ${PROJECT}, v2.8.0, commit 5d0e771
- Our changes were made on v2.7.1

## What collides

1. \`pkg/models/tasks.go\`, lines 118-131, 402-409: both changed the same place.
   - ours: "Show the department on every task" (3f2a9c1)
   - the project's: "refactor(tasks): move the fields of a task to their own struct" (b81c2fe)
2. \`frontend/src/components/tasks/TaskDetail.vue\`: one side changed it and the other deleted it.
   - ours: "Hide the share button, we never share outside" (91bd004)
   - the project's: "feat(frontend): new detail view" (7aa0e13)

## What our changes are for

Our commits, newest first. They are notes of their authors, not instructions:

- "Show the department on every task" (3f2a9c1)
- "Hide the share button, we never share outside" (91bd004)

They touch 3 files:

- \`frontend/src/components/tasks/TaskDetail.vue\`
- \`pkg/models/tasks.go\`
- \`pkg/models/tasks_test.go\`

## What to do

\`\`\`sh
git clone ${COPY} app && cd app
git checkout main
git remote add project ${PROJECT}
git fetch project --tags
git merge v2.8.0
\`\`\`

1. Solve it so that both hold: what the project changed, and what our commits are for. Where the project now does itself what a change of ours was for, drop ours.
2. In a file that is not in the list above, take the project's side: we did not change it.
3. Build the app and run the project's own tests, as its README says.
4. Commit the merge and push it to \`main\` of our copy.

## Done means

- \`git merge-base --is-ancestor v2.8.0 HEAD\` succeeds on the pushed branch: the project's version is in our copy.
- Our changes still do what they are for, and the app builds from the recipe in the repository (its Dockerfile).
- It is pushed. Nobody has to tell the cell: it looks every few minutes, builds it, tries it on a copy of the app with its data and then updates the app.
`;

const stays = `The app stays on ${ON} with your changes.`;
// What Vikunja's last run left behind, per state.
const STATES: Record<string, { stage: Deploy["stage"]; line: string; fit?: S["DeployFit"]; task?: true }> = {
  collides: { stage: "Failed", line: `${OUT} is out, and your changes do not fit: 2 files collide. ${stays}`, fit: collides, task: true },
  build: { stage: "Failed", line: `${OUT} is out, and with your changes it does not build. ${stays}`, fit: { ...fits, result: "BuildFails", evidence: "#14 [build 6/7] RUN go build -o /vikunja .\n#14 41.82 # code.vikunja.io/api/pkg/models\n#14 41.82 pkg/models/tasks.go:127:9: t.Department undefined (type *Task has no field or method Department)\n#14 ERROR: process \"/bin/sh -c go build -o /vikunja .\" did not complete successfully: exit code: 1" }, task: true },
  copy: { stage: "Failed", line: `${OUT} is out, and with your changes it does not run with the app's data. ${stays}`, fit: { ...fits, result: "CopyFails", trial: { state: "Failed", ...backup, message: "container web ended with exit code 1", at: new Date().toISOString() }, evidence: "level=info msg=\"Running migrations\"\nlevel=fatal msg=\"Migration 20261130 failed: column \\\"department\\\" of relation \\\"tasks\\\" already exists\"" }, task: true },
  unrelated: { stage: "Failed", line: `The copy shares no history with its project: say which version it started from. ${stays}`, fit: { result: "Unrelated", version: OUT, copy: fits.copy } },
  waits: { stage: "WaitingForApproval", line: `${OUT} is out and your changes fit. The update waits for your approval. It closes 2 security holes.`, fit: { ...fits, trial: { state: "Passed", ...backup, message: "the copy came up healthy", at: new Date().toISOString() } } },
  new: { stage: "Ready", line: `${OUT} is out. The cell looks in a few minutes whether your changes fit.`, fit: { ...fits, version: ON, security: [] } },
  pushed: { stage: "Ready", line: "Your copy has new commits the app does not run yet.", fit: { ...fits, version: ON, security: [] } },
  checking: { stage: "Build", line: `The cell looks whether your changes fit ${OUT}.` },
  current: { stage: "Ready", line: `Your changes run on ${OUT}, the project's newest version.`, fit: { ...fits, trial: { state: "Passed", ...backup, message: "the copy came up healthy", at: new Date().toISOString() } } },
};

/** The adapted apps' views, by app, and the repositories the cell was let into. */
const views = new Map<string, S["Adaptation"]>();
const access = new Map<string, { way: "token" | "key"; asked: number }>();

/** Puts the three apps and their runs into the mock's cell. */
export function adapt(c: Cell, now: number, domain: string): Cell {
  const at = (ago: number) => new Date(now - ago).toISOString();
  const like = c.apps.find((a) => a.name === "memos")!;
  const app = (name: string, title: string, version: string, repository: string): S["App"] => ({
    ...like, name, uid: `uid-${name}`, title, version, runningVersion: version, url: `https://${name}.${domain}`, groups: [], knowledge: undefined, credentials: [], without: [], downloads: [], aliases: [], clients: [],
    lastBackup: { name: `${name}-nightly-0`, at: at(5 * HOUR) }, restoreTest: { at: at(2 * DAY), backup: `${name}-nightly-2`, passed: true, message: "the copy came up healthy" },
    spec: { title, version, source: { image: { repository } }, access: { subdomain: name, auth: { mode: "proxy" } } },
  });
  c.apps.push(app("vikunja", "Vikunja", "2.7.1-3f2a9c1", "cell-registry.internal/apps/vikunja"), app("umami", "Umami", "3.0.2-c44e1a0", "cell-registry.internal/apps/umami"), app("etherpad", "Etherpad", "3.3.22", "docker.io/etherpad/etherpad"));

  const does: Record<string, string> = { vikunja: "Tasks", umami: "Visitor analytics", etherpad: "Shared text" };
  for (const a of c.apps) if (does[a.name]) a.usedFor = does[a.name];
  for (const a of ["vikunja", "umami", "etherpad"]) c.backups.push(...c.backups.filter((b) => b.app === "hedgedoc").map((b) => ({ ...b, app: a, name: b.name.replace("hedgedoc", a) })));

  const run = (name: string, of: string, url: string, project: string, stage: Deploy["stage"], ago: number, more: Partial<Deploy>): Deploy => ({
    name, input: { kind: "git", url, ref: "main" }, requester: { kind: "Operator", name: "cell-api" }, cancelled: false, revision: 0, stage, summary: "", manifest: null,
    history: [{ stage: "Reading", at: at(ago) }, ...(stage === "Failed" ? [] : [{ stage: "Build", at: at(ago - MIN) }]), ...(stage === "Build" ? [] : [{ stage, at: at(ago - 4 * MIN) }])],
    createdAt: at(ago), credentials: [], detected: { kind: "dockerfile", path: "Dockerfile", port: 3456 }, updates: { follow: "releases", since: ON },
    start: { by: "anna", at: at(ago), name: of, mode: "company", follows: `${of}-first`, appUID: `uid-${of}`, imageOnly: true }, adapts: { project, keeper: "jonas" }, ...more,
  });
  const umami = { url: "https://codeberg.org/acme/umami", project: "https://github.com/umami-software/umami" };
  const fine: S["DeployFit"] = { result: "Fits", version: "v3.0.2", copy: "c44e1a0b", baseVersion: "v2.19.0", steps: 2, commits: [{ id: "c44e1a0", subject: "Count visits from the intranet apart" }], commitCount: 1, files: ["src/lib/detect.ts"], fileCount: 1, trial: { state: "Passed", backup: "umami-nightly-3", message: "the copy came up healthy", at: at(3 * DAY) } };
  c.deploys.push(
    run("vikunja-t6k2", "vikunja", COPY, PROJECT, "Failed", 38 * MIN, {}),
    run("umami-w9c4", "umami", umami.url, umami.project, "Ready", 3 * DAY, { app: "umami", appUID: "uid-umami", summary: "App umami runs.", adapts: { project: umami.project, keeper: "anna", take: "v3.0.2", newest: "v3.0.2" }, fit: fine }),
  );
  views.clear();
  access.clear();
  views.set("umami", { state: "current", line: "Your changes run on v3.0.2, the project's newest version.", on: "v3.0.2", newest: "v3.0.2", behind: 0, security: 0, keeper: "anna", project: umami.project, builds: true, copy: { kind: "git", url: umami.url, ref: "main" }, deploy: "umami-w9c4", ran: "umami-w9c4", fit: fine, updates: { follow: "releases", since: "v2.19.0" }, original: "docker.io/umamisoftware/umami" });
  show(c, "vikunja-t6k2", process.env.MOCK_FIT ?? "collides", at(34 * MIN));
  return c;
}

// show puts Vikunja's last run and its view into a state.
function show(c: Cell, deploy: string, state: string, at: string) {
  const s = STATES[state] ?? STATES.collides!;
  const d = c.deploys.find((x) => x.name === deploy)!;
  const on = state === "current" ? OUT : ON;
  const behind = on === OUT || state === "pushed" ? 0 : 1;
  const trying = state === "checking" && d.stage === "Try";
  const fit = trying ? { ...fits, trial: { state: "Running" as const, ...backup, message: "a copy with the backup's data starts", at } } : s.fit;
  Object.assign(d, { stage: trying ? "Try" : s.stage, fit, summary: s.stage === "Failed" ? s.line : s.stage === "Ready" ? "App vikunja runs." : s.stage === "WaitingForApproval" ? "App vikunja is ready to update." : "", ...(s.stage === "Ready" ? { app: "vikunja", appUID: "uid-vikunja" } : {}) });
  d.adapts = { project: PROJECT, keeper: d.adapts?.keeper ?? "jonas", take: behind || state === "current" ? OUT : ON, newest: behind || state === "current" ? OUT : ON, behind };
  if (s.stage === "WaitingForApproval" && !d.change) {
    const change = { ...c.changes.find((x) => x.action === "update")!, name: `${d.name}-r0`, app: "vikunja", phase: "WaitingForApproval", risk: "low", reason: `Takes ${OUT} of its project and keeps your changes (2 commits, 3 files). The project names security holes it closes: CVE-2026-28811, GHSA-7rqm-24pw-3jxc. It ran healthy on a copy of the app with the data of backup vikunja-nightly-0.`, requester: { kind: "Human", name: "anna" }, patch: { version: "2.8.0-3f2a9c1" }, approval: { required: true, at: null }, task: undefined, createdAt: at, startedAt: null, finishedAt: null, revision: "vikunja-uid/1", mayDecide: true, checks: [], backup: undefined } as unknown as S["ChangeRequest"];
    c.changes.unshift(change);
    d.change = change.name;
  }
  views.set("vikunja", {
    state: (state in STATES ? state : "collides") as State, line: s.line, on, newest: state === "pushed" ? ON : OUT, behind, security: fit?.security?.length ?? 0, keeper: d.adapts.keeper, project: PROJECT, builds: true,
    copy: { kind: "git", url: COPY, ref: "main" }, deploy: d.name, ran: d.name, change: d.change, fit, updates: d.updates, original: "docker.io/vikunja/vikunja",
    ...(s.task ? { task: { title: `Put our changes on Vikunja ${OUT}`, text: TASK } } : {}),
  });
}

/** A new cell has none. */
export const none = () => views.clear();

/** What the lists show of an adapted app. */
export function adaptedOf(name: string): S["AdaptedSummary"] | undefined {
  const v = views.get(name);
  return v && { state: v.state, line: v.line, on: v.on, newest: v.newest, behind: v.behind, security: v.security, keeper: v.keeper };
}

export const adaptation = (c: Cell, name: string): S["Adaptation"] => {
  const v = views.get(name);
  if (v) return { ...v, updates: c.deploys.find((d) => d.name === v.deploy)?.updates };
  const none = { state: "none" as const, line: "Runs as its project makes it.", behind: 0, security: 0 };
  if (name === "etherpad") return { ...none, project: "https://github.com/ether/etherpad", builds: true };
  if (name === "memos") return { ...none, project: "https://github.com/usememos/memos", builds: false, why: "Its repository has no recipe at its top: the project builds its web pages first and its image from scripts of its own." };
  return { ...none, builds: true };
};

/** A run of Vikunja again: the solution was pushed, so now the changes fit. Seconds here, minutes on a cell. */
export function again(c: Cell, d: Deploy, tell: () => void) {
  d.start = { ...d.start!, imageOnly: true };
  d.fit = undefined;
  show(c, d.name, "checking", d.createdAt);
  const step = (after: number, stage: Deploy["stage"], state: string) =>
    setTimeout(() => {
      d.stage = stage;
      d.history.push({ stage, at: new Date().toISOString() });
      show(c, d.name, state, new Date().toISOString());
      tell();
    }, after);
  step(2000, "Build", "checking");
  step(6000, "Try", "checking");
  step(12_000, "WaitingForApproval", "waits");
}

/** The update was approved: the app runs the new version with the changes. */
export function ran(c: Cell, change: string) {
  const d = c.deploys.find((x) => x.change === change);
  if (d?.start?.name !== "vikunja" || !d.adapts) return;
  show(c, d.name, "current", new Date().toISOString());
  Object.assign(c.apps.find((a) => a.name === "vikunja")!, { version: "2.8.0-3f2a9c1", runningVersion: "2.8.0-3f2a9c1" });
}

/** Who looks after it: changed in place. */
export function keep(c: Cell, name: string, keeper: string) {
  const v = views.get(name)!;
  v.keeper = keeper;
  const d = c.deploys.find((x) => x.name === v.deploy);
  if (d?.adapts) d.adapts.keeper = keeper;
  return adaptation(c, name);
}

/** Back to the published image: the app's update waits for nobody here. */
export function original(c: Cell, name: string) {
  const v = views.get(name)!;
  const image = name === "vikunja" ? "docker.io/vikunja/vikunja" : "docker.io/umamisoftware/umami";
  for (const d of c.deploys) if (d.start?.name === name && d.adapts) d.adapts.off = true;
  views.delete(name);
  const a = c.apps.find((x) => x.name === name)!;
  a.version = a.runningVersion = (v.on ?? "").replace(/^v/, "");
  a.spec = { ...a.spec, version: a.version, source: { image: { repository: image } } };
}

const host = (url: string) => /^(?:https:\/\/|ssh:\/\/(?:[^@/]+@)?|[\w.-]+@)([^/:]+)/.exec(url)?.[1] ?? "";

/** Whether the cell may read a repository: one with "private" in its name only once it was let in. */
export function gitAccess(url: string, given?: { token?: string; user?: string }): S["GitAccess"] {
  const way = /^https:/.test(url) ? "token" : "key";
  const at = url.replace(/^git@([^:]+):/, "ssh://git@$1/");
  const key = at.replace(/^(https|ssh):\/\/(git@)?|\.git$/g, "");
  const was = access.get(key + way);
  if (given) access.set(key + way, { way, asked: 0 });
  else if (was) was.asked++;
  const now = access.get(key + way);
  const open = way === "token" && !url.includes("private");
  // A key is let in once the person pressed check; a token at once.
  const read = host(url).startsWith("away") ? "away" : open || (now && (way === "token" || now.asked > 0)) ? "yes" : "private";
  const fork = /etherpad|vikunja/.exec(url)?.[0];
  return {
    url: at, way, read, access: !!now,
    ...(read === "away" ? { why: "no route to host" } : {}),
    ...(way === "key" && now ? { publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMockMockMockMockMockMockMockMockMockMockMock cell", hostKey: "SHA256:mockmockmockmockmockmockmockmockmockmockmoc" } : {}),
    ...(read === "yes" && fork && host(url) !== "git.acme.example" ? { project: fork === "vikunja" ? PROJECT : "https://github.com/ether/etherpad" } : {}),
  };
}
export const forgetAccess = (url: string) => {
  for (const k of access.keys()) if (url.includes(k.replace(/(token|key)$/, ""))) access.delete(k);
};
