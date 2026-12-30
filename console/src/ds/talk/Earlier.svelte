<script lang="ts">
  // The conversations a person had (E-790), right where they talk: what they
  // asked in their own words, what came of it, and one tap to go on with it.
  // What waits for them and what still runs comes first.
  import { needsYou } from "../../lib/rights";
  import { plain } from "../../lib/prose";
  import { inWords } from "../../lib/failure";
  import { said } from "../../lib/said";
  import { waitsFor, type Task } from "../../lib/task";
  import { ask } from "../../shell/ask.svelte";
  import { ago, byDay } from "../../lib/time";
  import Icon from "@cell/ui/Icon.svelte";
  import { running } from "./follow.svelte";

  let { tasks, title, brief = false, older, onpick }: {
    /** The person's own questions, newest first. */
    tasks: Task[];
    title: (app: string) => string;
    /** Only what one may want to go on with now. */
    brief?: boolean;
    /** What is long over, read when asked for. */
    older?: { more: () => Promise<void>; end: boolean; busy: boolean };
    onpick: (task: string) => void;
  } = $props();

  const PAGE = 20;
  let q = $state("");
  let shown = $state(PAGE);
  const when = (t: Task) => t.finishedAt ?? t.startedAt ?? t.createdAt;
  const waits = (t: Task) => !t.replyClosed && (t.phase === "WaitingForInput" || needsYou(t));
  const words = (t: Task) => said(t.input).text.split("\n")[0]!;
  const came = (t: Task) => (t.waits ? waitsFor(t) : t.phase === "Pending" && !ask.brain ? "Waits for an AI" : running(t) ? "At work on it" : waits(t) ? plain(t.todos.find((d) => d.state === "open")?.title ?? t.rights.find((r) => r.state === "open")?.what ?? t.result) : plain(t.answer?.summary || inWords(t.result)) || t.stopped?.why || (t.stopped ? "Stopped" : "No answer")).split("\n")[0]!;

  const hits = $derived.by(() => {
    const w = q.trim().toLowerCase().split(/\s+/).filter(Boolean);
    return w.length ? tasks.filter((t) => { const all = `${t.input} ${came(t)} ${t.name} ${t.app && title(t.app)}`.toLowerCase(); return w.every((x) => all.includes(x)); }) : tasks;
  });
  const DAY = 86_400_000;
  const open = $derived([...tasks.filter(waits), ...tasks.filter(running), ...tasks.filter((t) => !waits(t) && !running(t) && Date.now() - new Date(when(t)).getTime() < DAY)].slice(0, 2));
  const days = $derived(byDay(hits.slice(0, shown), when));
</script>

{#snippet row(t: Task)}
  <button type="button" class="row" onclick={() => onpick(t.name)}>
    <i class:asks={waits(t)} class:live={running(t) && !t.waits} class:warn={t.phase === "Failed" && !t.stopped}></i>
    <span class="tx"><b>{words(t)}</b><small>{t.app ? `${title(t.app)}: ` : ""}{came(t)}</small></span>
    <time class:asks={waits(t)}>{waits(t) ? "Asks you" : t.waits ? "Waits" : running(t) ? "Now" : ago(when(t))}</time>
  </button>
{/snippet}

{#if brief}
  {#if open.length}<div class="list"><span class="cap2">Continue with</span>{#each open as t (t.name)}{@render row(t)}{/each}</div>{/if}
{:else}
  {#if tasks.length > 6}
    <label class="find"><Icon name="search" size={15} /><input type="search" bind:value={q} data-first placeholder="A word or a number" aria-label="Find a conversation" /></label>
  {/if}
  {#each days as d (d.key)}
    <div class="list"><span class="cap2">{d.day}</span>{#each d.items as t (t.name)}{@render row(t)}{/each}</div>
  {:else}
    <p class="none">{q.trim() ? `Nothing about "${q.trim()}".` : "No conversations yet."}</p>
  {/each}
  {#if hits.length > shown}<button type="button" class="lk more" onclick={() => (shown += PAGE)}>{hits.length - shown} more</button>
  {:else if older && !older.end}<button type="button" class="lk more" disabled={older.busy} onclick={() => older.more().then(() => (shown += PAGE))}>{older.busy ? "Loading …" : "Look further back"}</button>{/if}
{/if}

<style>
  .list {
    display: grid;
    gap: 2px;
  }
  .cap2 {
    padding-bottom: 2px;
  }
  .row {
    display: grid;
    grid-template-columns: 8px minmax(0, 1fr) auto;
    gap: 12px;
    align-items: baseline;
    margin: 0 -10px;
    padding: 8px 10px;
    border: 0;
    border-radius: var(--r-md);
    background: transparent;
    color: var(--ink);
    text-align: left;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .row:hover {
    background: var(--tint-ink);
  }
  i {
    align-self: start;
    width: 8px;
    height: 8px;
    margin-top: 6px;
    border-radius: 50%;
    background: var(--line);
  }
  i.warn {
    background: var(--warn);
  }
  i.asks {
    background: var(--ink);
  }
  i.live {
    background: var(--grad);
  }
  b,
  small {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.4;
  }
  small,
  time {
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  time {
    white-space: nowrap;
  }
  time.asks {
    color: var(--ink);
    font-weight: 600;
  }
  .find {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    padding: 0 14px;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .find:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .find input {
    flex: 1;
    min-width: 0;
    height: 100%;
    border: 0;
    outline: 0;
    background: none;
    color: var(--ink);
    font-size: var(--t-sm);
  }
  .none {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--mute);
  }
  .more {
    justify-self: start;
    font-size: var(--t-sm);
  }
</style>
