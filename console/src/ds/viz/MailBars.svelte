<script lang="ts">
  // Bars to compare at a glance (E-552): who sent the most today against
  // their usual day, how full each mailbox is. A row that opens something
  // is a button.
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";

  type Bar = { key: string; face?: string; icon?: IconName; label: string; pct: number; num: string; usual?: number; off?: boolean };
  let { rows, label, cap = "", onopen }: { rows: Bar[]; label: string; cap?: string; onopen?: (key: string) => void } = $props();
</script>

{#snippet body(r: Bar)}
  {#if r.face}<span class="fa">{r.face}</span>{:else}<span class="mt neu"><Icon name={r.icon ?? "mail"} size={13} /></span>{/if}
  <span class="lb">{r.label}</span>
  <span class="bar"><i style:width="{Math.max(r.pct ? 2 : 0, Math.min(100, r.pct)).toFixed(0)}%"></i>{#if r.usual !== undefined}<em style:left="{Math.min(100, r.usual).toFixed(0)}%" title="a usual day"></em>{/if}</span>
  <span class="num">{r.num}</span>
{/snippet}

<div class="brs" role="group" aria-label={label}>
  {#if cap}<span class="cap2">{cap}</span>{/if}
  {#each rows as r (r.key)}
    {#if onopen}
      <button type="button" class="br" class:off={r.off} onclick={() => onopen(r.key)} aria-label="{r.label}, {r.num}: open">{@render body(r)}</button>
    {:else}
      <div class="br" class:off={r.off}>{@render body(r)}</div>
    {/if}
  {/each}
</div>

<style>
  .brs {
    display: grid;
    gap: 2px;
    margin-top: var(--s4);
  }
  .cap2 {
    margin-bottom: 4px;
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
  }
  button.br {
    cursor: pointer;
  }
  button.br:hover,
  button.br:focus-visible {
    outline: 0;
    background: var(--tint-ink);
  }
  .br.off {
    color: var(--mute);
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
  .mt {
    width: 24px;
    height: 24px;
  }
  .bar {
    position: relative;
    height: 8px;
    border-radius: var(--r-xs);
    background: var(--raised);
  }
  .bar i {
    display: block;
    height: 100%;
    border-radius: var(--r-xs);
    background: var(--viz);
  }
  .off .bar i {
    background: var(--mute);
  }
  .bar em {
    position: absolute;
    top: -3px;
    bottom: -3px;
    width: 2px;
    margin-left: -1px;
    border-radius: 1px;
    background: var(--ink);
  }
  .num {
    min-width: 4.6em;
    text-align: right;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
</style>
