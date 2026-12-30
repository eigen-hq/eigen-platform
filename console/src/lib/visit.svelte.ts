// How a page stays up to date while it is open: it reads when it opens,
// every so often, and when the cell says that something moved.
import { untrack } from "svelte";
import { api } from "./api/client";
import { shared, type CellEvent } from "./live";
import { visit } from "./visit";

/** Hears what moves on the cell, over the one stream that all of the console shares. */
export const onCell = shared((signal) => api.GET("/v0/events", { parseAs: "stream", signal }));

type Rhythm = {
  /** Milliseconds from one look to the next; a function where it depends on what the page shows. Left out, only events have it read again. */
  every?: number | (() => number);
  /** Reads again when something moved: with any event, or those it says yes to. */
  on?: true | ((e: CellEvent) => boolean);
  /** Events that come together count once: it reads this long after the last (300 ms). */
  wait?: number;
  /** Hears each step of a running task too. */
  tasks?: boolean;
  /** Reads only while this says yes. */
  when?: () => boolean;
};

const open = new Set<() => unknown>();
/** Something outside the cell moved, which no event tells: every open page reads again. */
export const moved = () => open.forEach((run) => void run());

/**
 * Keeps what load reads up to date for as long as the component is there; run
 * reads it at once. The first run may answer from memory (visit). What load
 * looks at never starts it again: that would end its own reload.
 */
export function upToDate(load: Parameters<typeof visit>[0], { every = 0, on, wait = 300, tasks = false, when = () => true }: Rhythm = {}) {
  let page: ReturnType<typeof visit> | undefined;
  $effect(() => {
    if (!when()) return;
    const mine = (page = visit(load));
    void untrack(mine.run);
    open.add(mine.run);
    const deaf = on && onCell(mine.run, { on: on === true ? undefined : on, wait, tasks });
    return () => {
      open.delete(mine.run);
      if (deaf) deaf();
      mine.stop();
    };
  });
  $effect(() => {
    const ms = when() && (typeof every === "function" ? every() : every);
    if (!ms) return;
    const t = setInterval(() => void page?.run(), ms);
    return () => clearInterval(t);
  });
  return { run: () => page?.run() ?? Promise.resolve() };
}
