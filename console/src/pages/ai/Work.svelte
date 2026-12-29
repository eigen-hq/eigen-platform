<script lang="ts">
  // Everything the agents did (E-577), by what it was for: an app, your
  // questions, new apps, each with how it stands in words. A shelf opens to its tasks;
  // the search reads them all.
  import { byWhom } from "../../lib/who";
  import { logoKeys, mark } from "../../lib/logos";
  import { plain } from "../../lib/prose";
  import { inWords } from "../../lib/failure";
  import { needsYou } from "../../lib/rights";
  import { agentName, asksAgent, task as line, taskState, type Task } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import type { components } from "../../lib/api/schema";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { failed, shelves, when, type Shelf } from "./team";
  import { cap } from "./words";

  let { tasks, all, apps, title, flat = false, older }: { /** What is long over, read when asked for. */ older?: { more: () => Promise<void>; end: boolean; busy: boolean; failed: unknown }; /** One shelf's tasks, as rows at once. */ flat?: boolean; /** What shows, the newest first. */ tasks: Task[]; /** Every task, for whose question waits for whom. */ all: Task[]; apps: components["schemas"]["App"][]; title: (app: string) => string } = $props();
  const SHOWN = 8;
  const ROWS = 6;
  let q = $state("");
  let open = $state("");
  let every = $state(false);
  let rows = $state(ROWS);

  const list = $derived(shelves(tasks, title));
  const shown = $derived(every ? list : list.slice(0, SHOWN));
  const shelf = $derived(list.find((s) => s.key === open));
  const says = (x: Task) => plain(x.answer?.summary || inWords(x.result) || "").split("\n")[0]!;
  const hits = $derived.by(() => {
    const w = q.trim().toLowerCase().split(/\s+/).filter(Boolean);
    return w.length ? tasks.filter((x) => { const t = `${line(x, title(x.app))} ${x.name} ${x.input} ${says(x)} ${agentName(x) ?? ""}`.toLowerCase(); return w.every((y) => t.includes(y)); }) : null;
  });
  const icon = (app: string) => {
    const a = apps.find((x) => x.name === app);
    return a ? mark(logoKeys(a)) : mark([app]);
  };
  const open1 = (s: Shelf) => ((open = open === s.key ? "" : s.key), (rows = ROWS));
  const waits = (x: Task) => !x.replyClosed && ((x.phase === "WaitingForInput" && !asksAgent(x, all)) || needsYou(x));
  const busy = (x: Task) => x.phase === "Pending" || x.phase === "Running" || asksAgent(x, all);
  // How a shelf stands: what waits for a person, else what runs, else what did not work, and what is done.
  const stands = (of: Task[]) => {
    const asks = of.filter(waits).length, runs = of.filter((x) => !waits(x) && busy(x)).length, bad = of.filter((x) => !waits(x) && failed(x)).length, done = of.length - asks - runs - bad;
    return [
      asks ? { tone: "asks", say: `${asks} for you` } : null,
      runs ? { tone: "", say: `${runs} under way` } : null,
      bad ? { tone: "warn", say: `${bad} not finished` } : null,
      done ? { tone: "", say: `${done} done` } : null,
    ].filter((x) => !!x).slice(0, 2);
  };
</script>

{#snippet row(x: Task)}
  <a class="tr" href="/agents/{encodeURIComponent(x.name)}">
    <i class="m" class:asks={waits(x)} class:warn={failed(x)} class:live={busy(x) && !x.waits}></i>
    <span class="tx"><b class:agentv={busy(x) && !x.waits}>{line(x, title(x.app), false)}</b><small>{busy(x) ? taskState(x, asksAgent(x, all)).label : says(x) || (x.withheld ? "Only they read what we wrote" : x.stopped?.why ? cap(x.stopped.why) : x.stopped ? `Stopped by ${byWhom(x.stopped.by)}` : "No answer")}</small></span>
    <span class="by"><time class:asks={waits(x)} class:warn={failed(x)}>{waits(x) ? (x.phase === "WaitingForInput" ? "Asks you" : "Action required") : x.stopped ? "Stopped" : failed(x) ? "Could not finish" : x.waits ? "Waits" : ago(when(x))}</time><small>{cap(agentName(x) ?? "An agent")}</small></span>
  </a>
{/snippet}

{#if flat}
  <div class="rows first">
    {#each tasks.slice(0, rows) as x (x.name)}{@render row(x)}{/each}
    {#if tasks.length > rows}<p class="small more"><button type="button" class="lk" onclick={() => (rows += 20)}>{tasks.length - rows} more</button></p>{/if}
  </div>
{:else}
{#if tasks.length}<label class="find"><Icon name="search" size={15} /><input type="search" bind:value={q} placeholder="Find a task" aria-label="Find something the agents did" /></label>{/if}

{#if hits}
  <div class="rows first">
    {#each hits.slice(0, 20) as x (x.name)}{@render row(x)}{:else}<p class="small">Nothing about "{q.trim()}". Ask the agents below; they read what is older, too.</p>{/each}
    {#if hits.length > 20}<p class="small">And {hits.length - 20} more. Another word narrows it.</p>{/if}
  </div>
{:else}
  <div class="sh">
    {#each shown as s, i (s.key)}
      <button type="button" class:on={open === s.key} aria-expanded={open === s.key} style:--i={i} onclick={() => open1(s)}>
        {#if s.app}<AppIcon title={s.title} mark={icon(s.app)} size={40} />{:else}<span class="ic"><Icon name={s.icon} size={19} /></span>{/if}
        <span class="nm"><b>{s.title}</b><small>{#each stands(s.tasks) as x, k (k)}{#if k}{", "}{/if}<span class={x.tone}>{x.say}</span>{/each}</small></span>
      </button>
    {/each}
  </div>
  {#if list.length > SHOWN && !shelf}<p class="small more"><button type="button" class="lk" onclick={() => (every = !every)}>{every ? "Show fewer" : `${list.length - SHOWN} more`}</button></p>{/if}
  {#if shelf}
    <div class="rows">
      <h3 class="lg-d">{shelf.title}</h3>
      {#each shelf.tasks.slice(0, rows) as x (x.name)}{@render row(x)}{/each}
      {#if shelf.tasks.length > rows}<p class="small more"><button type="button" class="lk" onclick={() => (rows += 20)}>{shelf.tasks.length - rows} more</button></p>{/if}
      {#if shelf.app}<p class="small more"><a class="lk" href="/apps/{encodeURIComponent(shelf.app)}">Open {shelf.title} ›</a></p>{/if}
    </div>
  {/if}
{/if}
{#if older && !older.end}<p class="small more"><button type="button" class="lk" disabled={older.busy} onclick={older.more}>{older.busy ? "Loading …" : "Look further back"}</button></p>{/if}
{#if older?.failed}<Failure error={older.failed} doing="loading what is older" onretry={older.more} />{/if}
{/if}
{#if !tasks.length}<div class="none"><Mascot mood="hello" size={36} /><p class="small">{ask.brain || ask.duty ? "Nothing yet." : "What they do shows up here, once they can think."}</p></div>{/if}

<style>
  .find {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    max-width: 420px;
    margin: 4px 0 var(--s4);
    padding: 0 16px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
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
  .sh {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(216px, 1fr));
    gap: 8px;
  }
  .sh button {
    position: relative;
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    align-items: center;
    gap: 0 12px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .sh button:hover {
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .sh button.on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .ic {
    width: 40px;
    height: 40px;
    border-radius: 9px;
    display: grid;
    place-items: center;
    background: var(--surface);
  }
  .nm b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .sh small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .nm small {
    display: block;
    margin-top: 2px;
    line-height: 1.35;
  }
  .nm .asks {
    color: var(--ink);
    font-weight: 600;
  }
  .nm .warn {
    color: var(--warn-ink);
  }
  .rows .lg-d {
    padding-top: var(--s5);
  }
  .tr {
    display: grid;
    grid-template-columns: 8px minmax(0, 1fr) auto;
    gap: 14px;
    align-items: baseline;
    margin: 0 -12px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    animation: rise 0.25s var(--ease) both;
  }
  .tr:hover {
    background: var(--tint-ink);
  }
  .m {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ink);
    align-self: start;
    margin-top: 6px;
  }
  .m.warn {
    background: var(--warn);
  }
  .m.asks {
    background: var(--ink);
  }
  .m.live {
    background: var(--grad);
  }
  .tx {
    min-width: 0;
  }
  .tx b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .tx small {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .by {
    display: grid;
    justify-items: end;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .by small {
    font-size: var(--t-cap);
  }
  time.asks {
    color: var(--ink);
    font-weight: 600;
  }
  time.warn {
    color: var(--warn-ink);
  }
  .more {
    margin-top: var(--s3) !important;
  }
  .none {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .sh button {
      animation: rise 0.4s var(--ease) calc(var(--i) * 35ms) backwards;
    }
  }
  @container sec (max-width: 480px) {
    .sh {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .sh button {
      grid-template-columns: minmax(0, 1fr);
      gap: 8px;
    }
    .by small {
      display: none;
    }
  }
</style>
