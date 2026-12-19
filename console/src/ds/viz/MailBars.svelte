<script lang="ts">
  // Who sent how much today against their usual day (E-552, E-587): a string
  // of lights each, the mark where their usual day ends. A row opens the sender.
  import Bar from "./Bar.svelte";

  type Row = { key: string; face: string; label: string; pct: number; num: string; usual: number };
  let { rows, label, onopen }: { rows: Row[]; label: string; onopen: (key: string) => void } = $props();
</script>

<div class="brs" role="group" aria-label={label}>
  {#each rows as r (r.key)}
    <button type="button" class="br" onclick={() => onopen(r.key)} aria-label="{r.label}, {r.num}: open">
      <span class="fa" data-i={r.face}></span>
      <span class="lb">{r.label}</span>
      <Bar pct={r.pct} mark={r.usual} label="" />
      <span class="num">{r.num}</span>
    </button>
  {/each}
</div>

<style>
  .brs {
    display: grid;
    gap: 2px;
    margin-top: var(--s4);
  }
  .br {
    display: grid;
    grid-template-columns: 24px minmax(60px, 120px) minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
    padding: 4px 6px;
    margin: 0 -6px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-cap);
    text-align: left;
    cursor: pointer;
  }
  .br:hover,
  .br:focus-visible {
    outline: 0;
    background: var(--tint-ink);
  }
  .lb {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .fa {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--bg-page);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .num {
    min-width: 4.6em;
    text-align: right;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
</style>
