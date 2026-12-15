<script lang="ts">
  // Databases as areas (E-552): each box one database, its size its share
  // of all; a box opens the database. A small box shows its logo alone.
  import type { Snippet } from "svelte";
  import { treemap } from "../../lib/treemap";

  type Item = { key: string; title: string; size: number; text: string; color?: string };
  let { items, onopen, lead, label }: { items: Item[]; onopen: (key: string) => void; lead: Snippet<[string]>; label: string } = $props();
  const W = 100, H = 38;
  const boxes = $derived(treemap(items.map((i) => ({ key: i.key, value: i.size })), W, H).map((b) => ({ ...b, item: items.find((i) => i.key === b.key)! })));
</script>

<div class="tm" role="group" aria-label={label}>
  {#each boxes as b, i (b.key)}
    <button
      type="button"
      class="tm-b"
      style:left="{((b.x / W) * 100).toFixed(2)}%"
      style:top="{((b.y / H) * 100).toFixed(2)}%"
      style:width="{((b.w / W) * 100).toFixed(2)}%"
      style:height="{((b.h / H) * 100).toFixed(2)}%"
      style:--c={b.item.color ?? "var(--accent)"}
      style:--j={i}
      title="{b.item.title}: {b.item.text}"
      aria-label="Database of {b.item.title}, {b.item.text}: open"
      onclick={() => onopen(b.key)}
    >
      <span>{@render lead(b.key)}<b>{b.item.title}</b><small>{b.item.text}</small></span>
    </button>
  {/each}
</div>

<style>
  .tm {
    position: relative;
    aspect-ratio: 100 / 38;
    margin-bottom: var(--s3);
  }
  .tm-b {
    position: absolute;
    padding: 2px;
    border: 0;
    background: transparent;
    color: inherit;
    font: inherit;
    outline: 0;
    container-type: size;
    text-align: left;
    cursor: pointer;
    animation: rise 0.4s calc(var(--j) * 30ms) var(--ease) both;
  }
  .tm-b > span {
    position: relative;
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    gap: 1px;
    width: 100%;
    height: 100%;
    padding: 12px;
    border-radius: var(--r-md);
    overflow: hidden;
    background: color-mix(in oklch, var(--c) 15%, var(--bg-page));
    transition: box-shadow var(--d1) var(--ease);
  }
  :global(:root[data-tone="night"]) .tm-b > span {
    background: color-mix(in oklch, var(--c) 30%, color-mix(in oklch, var(--ink) 10%, var(--bg-page)));
  }
  .tm-b:hover > span,
  .tm-b:focus-visible > span {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .tm-b > span > :global(:first-child) {
    position: absolute;
    top: 10px;
    left: 12px;
  }
  b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  @media (max-width: 720px) {
    .tm {
      aspect-ratio: 100 / 64;
    }
  }
  @container (max-width: 96px) {
    .tm-b > span {
      padding: 0;
      align-items: center;
      justify-content: center;
    }
    .tm-b > span b,
    .tm-b > span small {
      display: none;
    }
    .tm-b > span > :global(:first-child) {
      position: static;
    }
  }
  @container (max-height: 78px) {
    .tm-b > span {
      padding: 0;
      align-items: center;
      justify-content: center;
    }
    .tm-b > span b,
    .tm-b > span small {
      display: none;
    }
    .tm-b > span > :global(:first-child) {
      position: static;
    }
  }
</style>
