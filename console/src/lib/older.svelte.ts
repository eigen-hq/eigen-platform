// What the lists of changes and tasks leave out because it is long over
// (E-1057): read a page at a time, back to the first day of the cell.
import { api, must } from "./api/client";
import type { Change } from "./change";
import type { Task } from "./task";

const DAY = 864e5;
/** The list of tasks without a time holds everything of the last 30 days, that of changes at least 7 (E-1069). */
const LISTED = 30 * DAY;

type Row = { name: string; createdAt: string };

export class Older<T extends Row> {
  rows = $state.raw<T[]>([]);
  /** Nothing is older than the rows. */
  end = $state(false);
  busy = $state(false);
  failed = $state<unknown>(null);

  constructor(
    private read: (before: string) => Promise<T[]>,
    /** How far back what the page shows already goes, in ms. */
    private shown = LISTED,
  ) {}

  more = async () => {
    if (this.busy || this.end) return;
    this.busy = true;
    try {
      const page = await this.read(this.rows.at(-1)?.createdAt ?? new Date(Date.now() - this.shown).toISOString());
      const have = new Set(this.rows.map((r) => r.name));
      const fresh = page.filter((r) => !have.has(r.name));
      this.rows = [...this.rows, ...fresh];
      this.end = !fresh.length;
      this.failed = null;
    } catch (e) {
      this.failed = e;
    } finally {
      this.busy = false;
    }
  };
}

export const olderChanges = (shown: number) => new Older<Change>(async (before) => must(await api.GET("/v0/changes", { params: { query: { before } } })), shown);
export const olderTasks = () => new Older<Task>(async (before) => must(await api.GET("/v0/tasks", { params: { query: { before } } })));

/** The list and what is older, each once: the list knows how things stand now. */
export const together = <T extends Row>(list: T[], older: T[]): T[] => {
  const have = new Set(list.map((r) => r.name));
  return [...list, ...older.filter((r) => !have.has(r.name))];
};

/** The changes, and those of a conversation the list has no more. */
export async function withItsChanges(t: Task, changes: Change[]): Promise<Change[]> {
  const have = new Set(changes.map((c) => c.name));
  const own = await Promise.all((t.changes ?? []).filter((n) => !have.has(n)).map(async (name) => (await api.GET("/v0/changes/{name}", { params: { path: { name } } })).data));
  return [...changes, ...own.filter((c) => !!c)];
}
