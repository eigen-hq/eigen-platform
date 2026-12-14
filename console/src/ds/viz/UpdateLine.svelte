<script lang="ts">
  // The week of updates as a line of slots (E-552): the days before, today,
  // the next window and what waits for a person, each update an app's
  // tile. A tile picks the update the detail below the line shows.
  import type { Mark } from "../../lib/logos";
  import type { Slot } from "../../lib/updates";
  import AppIcon from "../AppIcon.svelte";

  let { slots, selected = $bindable(), app }: { slots: Slot[]; selected?: string; app: (name: string) => { title: string; mark?: Mark } } = $props();
  const WORD = { done: "updated", failed: "did not work, back as it was", run: "running now", plan: "planned", wait: "waits for you" } as const;
</script>

<div class="ul" style:--n={slots.length} role="group" aria-label="Updates of this week">
  {#each slots as s (s.key)}
    <div class="ul-s {s.when}">
      <span class="ul-l">{s.label}</span>
      <div class="ul-c">
        {#each s.items as it (it.id)}
          {@const a = app(it.app)}
          <button type="button" class="ul-i {it.kind}" class:on={selected === it.id} aria-pressed={selected === it.id} title="{a.title} {it.version}: {WORD[it.kind]}" onclick={() => (selected = it.id)}>
            <AppIcon title={a.title} mark={a.mark} state={it.kind === "run" ? "upd" : it.kind === "wait" ? "need" : ""} size={34} />
            <small>{a.title}{#if it.kind === "run"}<em>now</em>{:else if it.kind === "failed"}<em>back</em>{/if}</small>
          </button>
        {/each}
      </div>
    </div>
  {/each}
</div>
<div class="ul-k"><span><i></i>updated</span><span><i class="plan"></i>planned</span><span><i class="failed"></i>did not work</span></div>

<style>
  .ul {
    display: grid;
    grid-template-columns: repeat(var(--n, 7), minmax(0, 1fr));
    grid-auto-flow: column;
    gap: 4px;
    margin: var(--s4) 0 8px;
  }
  .ul-s {
    display: grid;
    grid-template-rows: auto 1fr;
    gap: 6px;
    padding: 12px 4px 8px;
    border-radius: var(--r-md);
    min-height: 118px;
    background: var(--bg-page);
    min-width: 0;
  }
  .ul-s.past {
    background: var(--tint);
  }
  .ul-s.now {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .ul-l {
    font-size: var(--t-micro);
    font-weight: 500;
    color: var(--mute);
    text-align: center;
    line-height: 1.2;
  }
  .now .ul-l {
    color: var(--ink);
    font-weight: 600;
  }
  .ul-c {
    display: grid;
    gap: 2px;
    align-content: start;
    justify-items: center;
  }
  .ul-i {
    display: grid;
    justify-items: center;
    gap: 4px;
    width: 100%;
    padding: 8px 2px 6px;
    border: 0;
    border-radius: var(--r-md);
    background: transparent;
    font: inherit;
    color: inherit;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .ul-i:hover,
  .ul-i:focus-visible {
    background: var(--tint2);
  }
  .ul-i.on {
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .ul-i.plan :global(.tile) {
    outline: 1.5px dashed color-mix(in oklch, var(--ink) 40%, transparent);
    outline-offset: 2.5px;
    opacity: 0.72;
  }
  .ul-i.failed :global(.tile) {
    outline: 1.5px solid var(--warn);
    outline-offset: 2.5px;
  }
  .ul-i small {
    font-size: var(--t-micro);
    color: var(--mute);
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ul-i.on small {
    color: var(--ink);
  }
  .ul-i small em {
    display: block;
    font-style: normal;
    opacity: 0.8;
    text-align: center;
  }
  .ul-k {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    font-size: var(--t-cap);
    color: var(--mute);
    margin-bottom: var(--s3);
  }
  .ul-k span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .ul-k i {
    width: 10px;
    height: 10px;
    border-radius: var(--r-xs);
    background: var(--ink);
  }
  .ul-k i.plan {
    background: transparent;
    outline: 1.5px dashed color-mix(in oklch, var(--ink) 40%, transparent);
    outline-offset: 1px;
    width: 8px;
    height: 8px;
  }
  .ul-k i.failed {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--warn);
  }
  /* Narrow: one slot a line, the empty ones left out. */
  @container sec (max-width: 600px) {
    .ul {
      grid-template-columns: minmax(0, 1fr);
      grid-auto-flow: row;
    }
    .ul-s {
      grid-template-columns: 86px minmax(0, 1fr);
      grid-template-rows: auto;
      min-height: 0;
      align-items: center;
      padding: 6px 8px;
    }
    .ul-s:has(.ul-c:empty):not(.now) {
      display: none;
    }
    .ul-l {
      text-align: left;
    }
    .ul-c {
      display: flex;
      flex-wrap: wrap;
      gap: 4px;
    }
    .ul-i {
      width: auto;
      grid-template-columns: auto auto;
      align-items: center;
      padding: 4px 12px 4px 4px;
      gap: 8px;
    }
    .ul-i small em {
      display: inline;
      margin-left: 6px;
    }
  }
</style>
