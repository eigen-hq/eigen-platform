<script lang="ts">
  // Databases as what they are drawn as everywhere: cylinders side by side,
  // each as tall as it is large, what it grew by as the lighter part on top
  // (E-552, E-577). One whose size nobody reads stands dashed.
  import type { Snippet } from "svelte";

  type Item = { key: string; title: string; size: number | null; grew?: number; text: string; };
  let { items, onopen, lead, label }: { items: Item[]; onopen: (key: string) => void; lead: Snippet<[string]>; label: string } = $props();
  const top = $derived(Math.max(1, ...items.map((i) => i.size ?? 0)));
  const tall = (v: number) => (v / top) * 150;
</script>

<div class="sh" role="group" aria-label={label}>
  {#each items as x, i (x.key)}
    <button type="button" class="db hue" class:un={x.size === null} style:--p={i / Math.max(1, items.length - 1)} aria-label="{x.title}, {x.text}: open" onclick={() => onopen(x.key)}>
      <span class="can" style:height="{(34 + tall(x.size ?? 0)).toFixed(0)}px">
        <i class="lid"></i>
        {#if x.grew && x.size}<i class="new" style:height="{Math.max(4, tall(Math.min(x.grew, x.size))).toFixed(0)}px"></i>{/if}
      </span>
      <span class="nm">{@render lead(x.key)}<b>{x.title}</b></span>
      <small>{x.text}</small>
    </button>
  {/each}
</div>

<style>
  .sh {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(88px, 1fr));
    gap: var(--s5) var(--s3);
    align-items: end;
    margin-top: var(--s4);
  }
  .db {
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
    position: relative;
    width: min(84px, 88%);
    margin-bottom: 10px;
    border-radius: 42px / 11px;
    /* The chart ink, or the hue under the pointer, behind a veil of the card. */
    background: linear-gradient(var(--veil), var(--veil)), var(--vizg);
    --veil: color-mix(in oklch, var(--surface) 76%, transparent);
    transform-origin: 50% 100%;
    transition: translate var(--d2) var(--ease);
  }
  .lid,
  .new {
    position: absolute;
    left: 0;
    right: 0;
    top: 0;
  }
  .lid {
    z-index: 1;
    height: 22px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--viz) 52%, var(--surface));
  }
  /* What it grew by: from the lid down, closed by the same curve. */
  .new {
    box-sizing: content-box;
    padding-bottom: 22px;
    border-radius: 42px / 11px;
    background: color-mix(in oklch, var(--viz) 16%, transparent);
  }
  .un .can,
  .un .lid {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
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
  b {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  @media (prefers-reduced-motion: no-preference) {
    .can {
      animation: growy 0.7s calc(0.1s + var(--p) * 0.4s) var(--ease) backwards;
    }
  }
</style>
