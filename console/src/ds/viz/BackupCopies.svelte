<script lang="ts">
  // Where the copies are (E-552, E-565): on the left what stands with the
  // company (the cell, where the apps and their data live, and places on its
  // own network), on the right every place outside, each joined by the line
  // the copy takes. A place with onpick opens on a click.
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";

  type Place = { icon: IconName; title: string; note: string; tag: string; bad?: boolean; warn?: boolean; onpick?: () => void };
  let { here, away }: { here: Place[]; away: Place[] } = $props();

  // One curve per place, from the cell's middle to the place's.
  const curves = $derived(away.map((_, i) => ((i + 0.5) / away.length) * 100).map((y) => `M0 50C55 50 45 ${y} 100 ${y}`));
</script>

{#snippet inner(p: Place)}
  <span class="mt neu"><Icon name={p.icon} /></span>
  <span class="nm">{p.title}<small>{p.note}</small></span>
  <span class="okm" class:bad={p.bad} class:warn={p.warn}><Icon name={p.bad || p.warn ? "warn" : "check"} size={14} />{p.tag}</span>
{/snippet}
{#snippet node(p: Place)}
  {#if p.onpick}<button type="button" class="cm-n" onclick={p.onpick} aria-label="{p.title}: {p.tag}">{@render inner(p)}</button>
  {:else}<div class="cm-n">{@render inner(p)}</div>{/if}
{/snippet}

<div class="cmap">
  <span class="cap2 c1">With you</span>
  <div class="cm-l">{#each here as p, i (i)}{@render node(p)}{/each}</div>
  <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
    {#each curves as d, i (i)}<path {d} vector-effect="non-scaling-stroke" />{:else}<path d="M0 50 100 50" vector-effect="non-scaling-stroke" class="none" />{/each}
  </svg>
  <span class="cap2 c3">Outside, encrypted</span>
  <div class="cm-r">
    {#each away as p, i (i)}{@render node(p)}{:else}<span class="zero">No place yet: every copy stays in the cell.</span>{/each}
  </div>
</div>

<style>
  .cmap {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 44px minmax(0, 1.1fr);
    grid-template-rows: auto 1fr;
    gap: 6px 0;
    margin-top: var(--s4);
  }
  .c1 {
    grid-column: 1;
    grid-row: 1;
  }
  .c3 {
    grid-column: 3;
    grid-row: 1;
    padding-left: 12px;
  }
  .cm-l {
    grid-column: 1;
    grid-row: 2;
    align-self: center;
    padding: 8px;
    border-radius: var(--r-lg);
    border: 1.5px solid var(--ink);
    display: grid;
    gap: 8px;
  }
  svg {
    grid-column: 2;
    grid-row: 2;
    width: 100%;
    height: 100%;
    min-height: 0;
  }
  path {
    fill: none;
    stroke: var(--hl3);
    stroke-width: 1.5;
  }
  path.none {
    stroke-dasharray: 3 4;
  }
  .cm-r {
    grid-column: 3;
    grid-row: 2;
    display: grid;
    gap: 8px;
    padding: 8px;
    border-radius: var(--r-lg);
    border: 1.5px dashed var(--hl3);
  }
  .cm-n {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
    min-width: 0;
  }
  button.cm-n {
    width: 100%;
    border: 0;
    font: inherit;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }
  button.cm-n:hover {
    background: var(--raised);
  }
  button.cm-n:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .nm {
    flex: 1;
    min-width: 0;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .nm small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .mt.neu {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    background: var(--surface);
    flex: none;
  }
  .okm.bad {
    color: var(--bad);
  }
  .okm.warn {
    color: var(--warn);
  }
  .zero {
    padding: 12px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  @container sec (max-width: 520px) {
    .cmap {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: none;
    }
    .cmap > * {
      grid-column: 1 !important;
      grid-row: auto !important;
      padding-left: 0 !important;
    }
    svg {
      display: none;
    }
    .c3 {
      margin-top: var(--s3);
    }
    .c1 {
      order: 1;
    }
    .cm-l {
      order: 2;
    }
    .c3 {
      order: 3;
    }
    .cm-r {
      order: 4;
    }
  }
</style>
