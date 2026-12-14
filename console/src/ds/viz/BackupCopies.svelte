<script lang="ts">
  // Where the copies are (E-552): the cell on the left, where the apps and
  // their data live, and the place outside it the backups go to, joined by
  // the line the nightly copy takes.
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";

  type Place = { icon: IconName; title: string; note: string; tag: string; bad?: boolean };
  let { here, away }: { here: Place; away?: Place } = $props();
</script>

{#snippet node(p: Place)}
  <div class="cm-n">
    <span class="mt neu"><Icon name={p.icon} /></span>
    <span class="nm">{p.title}<small>{p.note}</small></span>
    <span class="okm" class:bad={p.bad}><Icon name={p.bad ? "warn" : "check"} size={14} />{p.tag}</span>
  </div>
{/snippet}

<div class="cmap">
  <span class="cap2 c1">In the cell</span>
  <div class="cm-l">{@render node(here)}</div>
  <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><path d="M0 50C55 50 45 50 100 50" vector-effect="non-scaling-stroke" class:none={!away} /></svg>
  <span class="cap2 c3">Outside the cell</span>
  <div class="cm-r">
    {#if away}{@render node(away)}{:else}<span class="zero">No place yet: every copy stays in the cell.</span>{/if}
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
    gap: 6px;
    padding: 6px;
    border-radius: var(--r-md);
    border: 1.5px dashed var(--line);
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
    .cm-n {
      flex-wrap: wrap;
    }
  }
</style>
