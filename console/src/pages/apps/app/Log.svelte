<script lang="ts">
  // A container's log as it grows: the last lines first, then each line as
  // the app prints it. It stays at the newest line until the reader scrolls
  // up. The run before a restart has ended, so it is read once.
  import { untrack } from "svelte";
  import { api } from "../../../lib/api/client";
  import { addPiece, lineOf } from "../../../lib/logtail";
  import { plural, textOf } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { toClipboard } from "../../../lib/clipboard";

  let {
    app,
    pod,
    container,
    previous = false,
    restarts = 0,
  }: { app: string; pod: string; container: string; previous?: boolean; restarts?: number } = $props();

  let lines = $state.raw<string[]>([]);
  let phase = $state<"opening" | "live" | "ended" | "failed">("opening");
  let failed = $state<unknown>("");
  let again = $state(0);
  let filter = $state("");
  let copied = $state("");
  let pinned = $state(true);
  let box = $state<HTMLDivElement>();
  // Set when the API ended a long stream: the next opening goes on from the
  // last line instead of starting over.
  let resuming = false;

  // Opens again for another container, another run, a restart, or a click.
  // The API ends a followed log after a while: a stream that lived long
  // opens again by itself; a short one says so and waits for a click.
  // The page's poll hands in new objects with the same names: only a real
  // change of a name or the run opens the log again.
  const key = $derived(JSON.stringify([app, pod, container, previous, restarts]));
  $effect(() => {
    void key;
    void again;
    const [name, p, c, before] = untrack(() => [app, pod, container, previous] as const);
    const ctrl = new AbortController();
    const resume = resuming;
    resuming = false;
    // The last line comes again when the log opens again: drop it once.
    let rest = "",
      pending = "",
      frame = 0,
      skip = resume ? untrack(() => lines.at(-1)) : undefined;
    const flush = () => {
      frame = 0;
      if (skip !== undefined) {
        const i = pending.indexOf("\n");
        if (i < 0) return;
        if (pending.slice(0, i) === skip) pending = pending.slice(i + 1);
        skip = undefined;
      }
      const s = addPiece(lines, rest, pending);
      pending = "";
      rest = s.rest;
      lines = s.lines;
    };
    if (!resume) {
      lines = [];
      phase = "opening";
      pinned = true;
    }
    failed = "";
    (async () => {
      const opened = Date.now();
      try {
        const r = await api.GET("/v0/apps/{name}/logs", {
          params: { path: { name }, query: { pod: p, container: c, previous: before, follow: !before, tail: before ? 1000 : resume ? 1 : 300 } },
          parseAs: "stream",
          signal: ctrl.signal,
        });
        if (!r.response.ok) textOf({ error: r.error, response: r.response }); // throws the API's message
        if (!before) phase = "live";
        if (r.data) {
          const reader = r.data.getReader();
          const text = new TextDecoder();
          for (;;) {
            const { value, done } = await reader.read();
            if (done) break;
            pending += text.decode(value, { stream: true });
            frame ||= requestAnimationFrame(flush);
          }
          pending += text.decode();
        }
        cancelAnimationFrame(frame);
        flush();
        if (rest) lines = addPiece(lines, rest, "\n").lines;
        if (ctrl.signal.aborted) return;
        if (!before && Date.now() - opened > 60_000) {
          resuming = true;
          again++;
        } else phase = "ended";
      } catch (e) {
        if (ctrl.signal.aborted) return;
        failed = e;
        phase = "failed";
      }
    })();
    return () => {
      ctrl.abort();
      cancelAnimationFrame(frame);
    };
  });

  const needle = $derived(filter.trim().toLowerCase());
  const shown = $derived(needle ? lines.filter((l) => l.toLowerCase().includes(needle)) : lines);
  $effect(() => {
    void shown;
    if (pinned && box) box.scrollTop = box.scrollHeight;
  });
  const onscroll = () => box && (pinned = box.scrollTop + box.clientHeight >= box.scrollHeight - 24);
  function newest() {
    pinned = true;
    box?.scrollTo({ top: box.scrollHeight });
  }
  async function copy() {
    try {
      await toClipboard(shown.join("\n"));
      copied = "Copied";
    } catch (e) {
      copied = `Not copied: ${e instanceof Error ? e.message : String(e)}`;
    }
    setTimeout(() => (copied = ""), 2000);
  }

  const said = $derived(
    phase === "opening" ? "Opening the log" : phase === "live" ? "Live" : phase === "failed" ? "No log" : previous ? "Before the restart, the last 1000 lines" : "The log stopped",
  );
</script>

<div class="cl">
  <div class="cl-bar">
    <span class="zs {phase === 'live' ? 'ok' : phase === 'failed' ? 'bad' : 'none'}"><i></i>{said}</span>
    {#if phase === "ended" && !previous}<button class="lk" onclick={() => again++}>Follow again</button>{/if}
    <span class="cl-n">{needle ? `${shown.length} of ${plural(lines.length, "line")}` : plural(lines.length, "line")}</span>
    <input class="cl-find" type="search" placeholder="Filter lines" aria-label="Filter the log" bind:value={filter} autocomplete="off" spellcheck="false" />
    <button class="b" onclick={copy} disabled={!shown.length}><Icon name="copy" size={13} />{copied || "Copy"}</button>
  </div>
  {#if failed}<Failure error={failed} doing="reading the log of {container}" onretry={() => again++} />{/if}
  <div class="cl-frame">
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="cl-body ax-mono" role="log" aria-label="Log of {container}" tabindex="0" bind:this={box} {onscroll}>
      {#each shown as l, i (i)}
        {@const x = lineOf(l)}
        <div class="cl-ln" class:warn={x.warn}><time>{x.time}</time><span>{x.text || " "}</span></div>
      {:else}
        <p class="cl-none">{phase === "opening" ? "Reading the log." : needle ? "No line matches." : phase === "failed" ? "" : "The log is empty."}</p>
      {/each}
    </div>
    {#if !pinned}<button class="cl-new" onclick={newest}><Icon name="arrow" size={13} />Jump to newest</button>{/if}
  </div>
</div>

<style>
  .cl {
    display: grid;
    gap: 10px;
    min-width: 0;
  }
  .cl-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
    font-size: var(--t-sm);
  }
  .cl-bar .b {
    gap: 6px;
  }
  .cl-n {
    margin-left: auto;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .cl-find {
    width: 150px;
    height: 30px;
    padding: 0 12px;
    border: 1px solid var(--edge);
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  .cl-frame {
    position: relative;
  }
  .cl-body {
    height: clamp(280px, calc(100vh - 420px), 720px);
    padding: 10px 0;
    overflow: auto;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    line-height: 1.65;
    overscroll-behavior: contain;
  }
  .cl-ln {
    display: grid;
    grid-template-columns: 76px minmax(0, 1fr);
    padding-right: 14px;
  }
  .cl-ln:hover {
    background: var(--tint-ink);
  }
  .cl-ln time {
    padding-left: 14px;
    color: var(--mute);
    user-select: none;
  }
  .cl-ln span {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--ink);
  }
  /* A line that warns or fails: a bar at its edge. */
  .cl-ln.warn {
    background: color-mix(in oklch, var(--warn) 12%, transparent);
    box-shadow: inset 2px 0 0 var(--warn);
  }
  .cl-none {
    margin: 0;
    padding: 6px 14px;
    color: var(--mute);
    font-family: var(--font);
  }
  .cl-new {
    position: absolute;
    right: 14px;
    bottom: 14px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 30px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--ink);
    color: var(--bg-page);
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
    box-shadow: var(--shadow-sm);
    cursor: pointer;
  }
  .cl-new :global(svg) {
    transform: rotate(90deg);
  }
  @container sheet (max-width: 560px) {
    .cl-find {
      flex: 1;
      width: auto;
    }
    .cl-ln {
      grid-template-columns: 66px minmax(0, 1fr);
    }
    .cl-ln time {
      padding-left: 10px;
    }
  }
</style>
