// One task as the conversation follows it (E-561): the task, its transcript,
// what its model says right now, the changes it proposed and the names its
// answer may link. It reads again when the cell's events say the task or a
// change moved (a burst counts once), and while the task runs it hears its
// model's words as they come (E-248). The slow poll is for a stream that
// hangs.
import { api, must } from "../../lib/api/client";
import type { components } from "../../lib/api/schema";
import type { Change } from "../../lib/change";
import { follow, hear, quiet, settled, type RunEvent } from "../../lib/live";
import { coalesce, newest, STALE } from "../../lib/newest";
import { asksAgent, transcriptHolds, withTranscript, type Task } from "../../lib/task";

type Entry = components["schemas"]["TranscriptEntry"];
type App = components["schemas"]["App"];

export const running = (t: Task) => t.phase === "Pending" || t.phase === "Running";

export class Followed {
  t = $state<Task | null>(null);
  entries = $state<Entry[] | null>(null);
  heard = $state(quiet);
  failed = $state<unknown>(null);
  entriesFailed = $state("");
  changes = $state<Change[]>([]);
  apps = $state<App[]>([]);
  titles = $state<Map<string, string>>(new Map());
  // The parent of a child that asks back: whether it still answers (E-170).
  parents = $state<Task[]>([]);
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
          Promise.all([api.GET("/v0/changes"), api.GET("/v0/apps"), api.GET("/v0/catalog")]),
        ]),
      );
      if (got === STALE) return;
      const [x, [c, a, k]] = got;
      this.parents = x.parents;
      this.t = x.task;
      this.entries = x.items;
      this.entriesFailed = x.err;
      this.heard = settled(this.heard);
      this.changes = must(c);
      this.apps = must(a);
      this.titles = new Map([...must(k).map((e) => [e.name, e.title] as const), ...this.apps.map((e) => [e.name, e.title || e.name] as const)]);
      this.failed = null;
    } catch (e) {
      this.failed = e;
    }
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
