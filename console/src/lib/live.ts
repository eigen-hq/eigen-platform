// Live events of the cell (GET /v0/events) and of a task (GET
// /v0/tasks/{name}/stream), server-sent events. A stream needs the login's
// token, which EventSource cannot send, so it is read with fetch. It ends
// whenever a watch on the server ends: reconnect, with a growing pause
// while the API is away.
import { changed } from "./api/memory.ts";
import type { components } from "./api/schema";

export type CellEvent = components["schemas"]["Event"];
export type RunEvent = components["schemas"]["RunEvent"];

/** What the model says in its turn as it comes (E-248); done once the turn ended. */
type Said = { text: string; reasoning: string; done: boolean };
export const quiet: Said = { text: "", reasoning: "", done: false };

/**
 * Folds an event of a task's stream into what its model says now. A turn
 * that ended stays until the transcript holds it (settled) or the next one
 * starts. Steps show from the transcript, which records each at once.
 */
export function hear(s: Said, e: RunEvent): Said {
  switch (e.type) {
    case "RUN_STARTED":
    case "RUN_FINISHED":
    case "RUN_ERROR":
      return quiet;
    case "TEXT_MESSAGE_START":
      return { ...(s.done ? quiet : s), text: "" };
    case "REASONING_MESSAGE_START":
      return { ...(s.done ? quiet : s), reasoning: "" };
    case "TEXT_MESSAGE_CONTENT":
      return { ...s, text: s.text + (e.delta ?? "") };
    case "REASONING_MESSAGE_CONTENT":
      return { ...s, reasoning: s.reasoning + (e.delta ?? "") };
    case "TEXT_MESSAGE_END":
    case "REASONING_MESSAGE_END":
      return { ...s, done: true };
  }
  return s;
}

/** What still shows once the transcript was read again: an ended turn is in it. */
export const settled = (s: Said): Said => (s.done ? quiet : s);

/** Splits a stream buffer into the data of complete events and the rest. */
export function parseSSE(buffer: string): { data: string[]; rest: string } {
  const blocks = buffer.replace(/\r\n/g, "\n").split("\n\n");
  const rest = blocks.pop() ?? "";
  const data = blocks
    .map((b) =>
      b
        .split("\n")
        .filter((l) => l.startsWith("data:"))
        .map((l) => l.slice(5).replace(/^ /, ""))
        .join("\n"),
    )
    .filter((d) => d !== ""); // comments (": keepalive") carry no data
  return { data, rest };
}

// The server beats every 20 seconds: a stream without a byte for this long
// is dead, though nothing closed it (a machine that left, a laptop that slept).
const SILENT = 60_000;

/** The pause before the next try: doubles from one second up to thirty. */
export const backoff = (tries: number) => Math.min(1000 * 2 ** tries, 30_000);

/**
 * Follows the stream until stop() is called. open() answers the stream
 * (the API client's GET with parseAs "stream"); onState says whether the
 * stream is up, and why not. Task events come only with tasks: a running
 * task moves at each step, which a page without tasks need not hear.
 */
export function follow<E = CellEvent>(
  open: (signal: AbortSignal) => Promise<{ data?: ReadableStream<Uint8Array> | null; response: Response }>,
  onEvent: (e: E) => void,
  onState: (up: boolean, why?: string) => void,
  tasks = false,
): () => void {
  const ctrl = new AbortController();
  (async () => {
    let late = false;
    for (let tries = 0; !ctrl.signal.aborted; tries++) {
      const silent = new AbortController();
      let watch: ReturnType<typeof setTimeout> | undefined;
      const heard = () => {
        clearTimeout(watch);
        watch = setTimeout(() => silent.abort(new Error("The event stream went silent; reconnecting.")), SILENT);
      };
      try {
        heard();
        const over = AbortSignal.any([ctrl.signal, silent.signal]);
        const r = await open(over);
        if (!r.response.ok || !r.data) throw new Error(`The event stream answered HTTP ${r.response.status}.`);
        onState(true);
        // A stream tells what moves from now on and what moved seconds
        // before (E-585), not what it missed while it was away or would not
        // open: the page reads again. A task's own stream passes over it.
        if (late) {
          changed();
          onEvent({ type: "MODIFIED", kind: "ChangeRequest", name: "" } as E);
        }
        late = true;
        tries = 0;
        const reader = r.data.getReader();
        // Also a stream that does not listen to its signal ends here.
        over.addEventListener("abort", () => void reader.cancel().catch(() => {}));
        const text = new TextDecoder();
        let buffer = "";
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          heard();
          const p = parseSSE(buffer + text.decode(value, { stream: true }));
          buffer = p.rest;
          if (p.data.length) changed();
          for (const d of p.data) {
            const e = JSON.parse(d) as E;
            if (tasks || (e as { kind?: string }).kind !== "Task") onEvent(e);
          }
        }
        if (ctrl.signal.aborted) return;
        onState(false, "The stream ended; reconnecting.");
      } catch (e) {
        if (ctrl.signal.aborted) return;
        late = true;
        onState(false, e instanceof Error ? e.message : String(e));
      } finally {
        clearTimeout(watch);
      }
      await new Promise((r) => setTimeout(r, backoff(tries)));
    }
  })();
  return () => ctrl.abort();
}

/** How long the shared stream stays open with nobody listening: one page leaves before the next one is there. */
const LINGER = 5_000;

/**
 * One stream for everyone who listens. Each says which events count (all of
 * them unless on says so) and is run once for those that come together, wait
 * milliseconds after the last. Like follow, it passes over task events
 * unless someone asks for them.
 */
export function shared(open: Parameters<typeof follow>[0]) {
  const ears = new Set<(e: CellEvent) => void>();
  let close: (() => void) | undefined;
  let bye: ReturnType<typeof setTimeout> | undefined;
  return (run: () => unknown, { on = () => true, wait = 300, tasks = false }: { on?: (e: CellEvent) => boolean; wait?: number; tasks?: boolean } = {}) => {
    let soon: ReturnType<typeof setTimeout> | undefined;
    const ear = (e: CellEvent) => {
      if ((e.kind === "Task" && !tasks) || !on(e)) return;
      clearTimeout(soon);
      if (wait) soon = setTimeout(run, wait);
      else run();
    };
    ears.add(ear);
    clearTimeout(bye);
    close ??= follow(open, (e: CellEvent) => ears.forEach((hear) => hear(e)), () => {}, true);
    return () => {
      clearTimeout(soon);
      if (!ears.delete(ear) || ears.size) return;
      bye = setTimeout(() => {
        close?.();
        close = undefined;
      }, LINGER);
    };
  };
}
