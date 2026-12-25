// One task as the conversation follows it (E-561): the task, its transcript,
// what its model says right now, the changes it proposed and the names its
// answer may link. It reads again when the cell's events say the task or a
// change moved (a burst counts once), and while the task runs it hears its
// model's words as they come (E-248). The slow poll is for a stream that
// hangs.
import { api, must, signedIn } from "../../lib/api/client";
import type { components } from "../../lib/api/schema";
import type { Change } from "../../lib/change";
import { goes } from "../../lib/deed";
import { follow, hear, quiet, settled, type RunEvent } from "../../lib/live";
import { coalesce, newest, STALE } from "@cell/ui/newest";
import { withItsChanges } from "../../lib/older.svelte";
import type { Known } from "../../lib/prose";
import { asksAgent, transcriptHolds, withTranscript, type Task } from "../../lib/task";
import { lookAgain } from "../../lib/visit";

type Entry = components["schemas"]["TranscriptEntry"];
type App = components["schemas"]["App"];
type Action = components["schemas"]["Action"];

export const running = (t: Task) => t.phase === "Pending" || t.phase === "Running";

/** Whether someone's own apps are all they see of the cell (E-892): the
 * console has no page of an app or a change for them. */
export const onlyOwn = () => signedIn()?.role === "none";

/** What the record says was done in a task. Without it the answer stands for itself. */
async function done(task: string): Promise<Action[]> {
  if (signedIn()?.role !== "admin") return [];
  const r = await api.GET("/v0/actions", { params: { query: { task } } });
  if (!r.data) console.error("what the task changed did not load", r.error);
  return (r.data?.actions ?? []).filter((a) => a.parts?.length).reverse();
}

/** The changes, the apps and what they are called, as far as the person sees them. */
async function around(): Promise<{ changes: Change[]; apps: App[]; titles: Map<string, string> }> {
  if (onlyOwn()) {
    const [c, a] = await Promise.all([api.GET("/v0/changes").then(must), api.GET("/v0/me/apps").then(must)]);
    return { changes: c, apps: [], titles: new Map(a.map((e) => [e.name, e.title])) };
  }
  const [c, a, k] = await Promise.all([api.GET("/v0/changes").then(must), api.GET("/v0/apps").then(must), api.GET("/v0/catalog").then(must)]);
  return { changes: c, apps: a, titles: new Map([...k.map((e) => [e.name, e.title] as const), ...a.map((e) => [e.name, e.title || e.name] as const)]) };
}

export class Followed {
  t = $state<Task | null>(null);
  entries = $state<Entry[] | null>(null);
  heard = $state(quiet);
  failed = $state<unknown>(null);
  entriesFailed = $state("");
  changes = $state<Change[]>([]);
  apps = $state<App[]>([]);
  /** What was done in it that is told thing by thing (E-1033), the first first; only admins read the record. */
  did = $state<Action[]>([]);
  titles = $state<Map<string, string>>(new Map());
  // The parent of a child that asks back: whether it still answers (E-170).
  parents = $state<Task[]>([]);
  /** What a text of the agent's may link: the apps by their names, and the changes. */
  known = $derived<Known[]>([
    ...this.apps.map((a) => ({ text: this.title(a.name), kind: "app" as const, name: a.name })),
    ...(onlyOwn() ? [] : this.changes).map((c) => ({ text: c.name, kind: "change" as const, name: c.name })),
  ]);
  byName = $derived(new Map(this.apps.map((a) => [a.name, a])));
  private guard = newest();

  constructor(readonly name: string) {}

  title = (app: string) => this.titles.get(app) ?? app;
  get toAgent() {
    return !!this.t && asksAgent(this.t, this.parents);
  }

  async load() {
    const name = this.name;
    try {
      const got = await this.guard(
        Promise.all([
          withTranscript(
            () => api.GET("/v0/tasks/{name}", { params: { path: { name } } }).then(must),
            // A settled task keeps the transcript it showed until it moves.
            (now) => (this.entries && !this.entriesFailed && transcriptHolds(this.t, now) ? Promise.resolve(this.entries) : api.GET("/v0/tasks/{name}/items", { params: { path: { name } } }).then(must)),
          ).then(async (x) => {
            const up = x.task.phase === "WaitingForInput" ? x.task.parent : undefined;
            const p = up ? await api.GET("/v0/tasks/{name}", { params: { path: { name: up } } }) : null;
            return { ...x, parents: !p || p.response.status === 404 ? [] : [must(p)] };
          }),
          around(),
          done(name),
        ]).then(async ([x, a, did]) => [x, { ...a, did, changes: await withItsChanges(x.task, a.changes) }] as const),
      );
      if (got === STALE) return;
      const [x, { changes, apps, titles, did }] = got;
      // What it did shows on the page it was asked on as soon as it says so.
      if (this.t && running(this.t) && !running(x.task)) lookAgain();
      this.parents = x.parents;
      this.t = x.task;
      this.entries = x.items;
      this.entriesFailed = x.err;
      this.heard = settled(this.heard);
      this.changes = changes;
      this.did = did;
      this.apps = apps;
      this.titles = titles;
      this.failed = null;
    } catch (e) {
      this.failed = e;
    }
  }

  /** What was done in a turn, go by go: one belongs to the turn its last step was in. */
  didIn(from: string, to?: string): Action[][] {
    return goes(this.did).filter((g) => {
      const last = Date.parse(g.at(-1)!.startedAt);
      return last >= Date.parse(from) && !(to && last >= Date.parse(to));
    });
  }

  /** Follows the task until the returned function is called. */
  start(): () => void {
    const reload = coalesce(() => this.load());
    reload.run();
    const poll = setInterval(reload.run, 30000);
    let soon: ReturnType<typeof setTimeout> | undefined;
    const later = () => {
      clearTimeout(soon);
      soon = setTimeout(reload.run, 300);
    };
    let opened = 0;
    const events = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      (e) => {
        if (e.kind === "ChangeRequest" || (e.kind === "Task" && (e.name === this.name || this.parents.some((p) => p.name === e.name)))) later();
      },
      (up) => {
        if (up && opened++) later();
      },
      true,
    );
    return () => {
      clearInterval(poll);
      clearTimeout(soon);
      reload.stop();
      events();
    };
  }

  /** Hears the model while the task runs; call again when the task moved. */
  listen(): () => void {
    const stop = follow<RunEvent>(
      (signal) => api.GET("/v0/tasks/{name}/stream", { params: { path: { name: this.name } }, parseAs: "stream", signal }),
      (e) => (this.heard = hear(this.heard, e)),
      () => {},
      true,
    );
    return () => {
      stop();
      this.heard = quiet;
    };
  }
}
