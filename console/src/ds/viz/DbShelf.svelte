<script lang="ts">
  // Databases side by side, each a stack of lit discs (E-552, E-587): as
  // many as it is large, what it grew by as the bright one on top. One
  // whose size nobody reads is a single empty disc.
  import type { Snippet } from "svelte";
  import Discs from "./Discs.svelte";

  type Item = { key: string; title: string; size: number | null; grew?: number; text: string; };
  let { items, onopen, lead, label }: { items: Item[]; onopen: (key: string) => void; lead: Snippet<[string]>; label: string } = $props();
  const top = $derived(Math.max(1, ...items.map((i) => i.size ?? 0)));
  const TALL = 14, stack = (v: number | null) => Math.max(1, Math.round(((v ?? 0) / top) * TALL));
</script>

<div class="sh" role="group" aria-label={label}>
  {#each items as x, i (x.key)}
    <button type="button" class="db" aria-label="{x.title}, {x.text}: open" onclick={() => onopen(x.key)}>
      <span class="can"><Discs flat n={stack(x.size)} fresh={!!x.grew && !!x.size} hollow={x.size === null} p={i / Math.max(1, items.length - 1)} /></span>
      <span class="nm">{@render lead(x.key)}<b>{x.title}</b></span>
      <small>{x.text}</small>
    </button>
  {/each}
</div>

<style>
  .sh {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(5.5rem, 1fr));
    gap: var(--s5) var(--s3);
    align-items: end;
    /* Room for the tallest stack to open. */
    margin-top: calc(var(--s4) + 20px);
  }
  .db {
    container: db / inline-size;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    justify-items: center;
    align-content: end;
    gap: 2px;
    min-width: 0;
    padding: 0 0 2px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .can {
    width: min(88px, 88%);
    margin-bottom: 10px;
    transition: translate var(--d2) var(--ease);
  }
  .db:hover .can,
  .db:focus-visible .can {
    translate: 0 -4px;
  }
  .nm {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 7px;
    max-width: 100%;
  }
  /* Narrow: the logo above the name, so that the name keeps its room. */
  @container db (max-width: 118px) {
    .nm {
      flex-direction: column;
      gap: 4px;
    }
  }
  b {
    min-width: 0;
    max-width: 100%;
    text-align: center;
    font-size: var(--t-sm);
    font-weight: 600;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: break-word;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
</style>
