<script lang="ts">
  // Things as areas (E-552): each box one database or one app's data, its
  // size its share of all; a box opens it. A small box shows its logo
  // alone. A dashed box is what could go, a quiet one the rest.
  import type { Snippet } from "svelte";
  import { treemap } from "../../lib/treemap";

  type Item = { key: string; title: string; size: number; text: string; color?: string; tone?: "rest" | "spare"; /** Its parts side by side as a line at the foot, the first one solid. */ parts?: [number, number] };
  let { items, onopen, lead, label, w: W = 100, h: H = 38, fill = false }: { items: Item[]; onopen: (key: string) => void; lead: Snippet<[string]>; label: string; /** The shape the boxes are laid out for. */ w?: number; h?: number; /** Takes the height of what it stands in. */ fill?: boolean } = $props();
  const boxes = $derived(treemap(items.map((i) => ({ key: i.key, value: i.size })), W, H).map((b) => ({ ...b, item: items.find((i) => i.key === b.key)! })));
</script>

<div class="tm" class:fill role="group" aria-label={label}>
  {#each boxes as b, i (b.key)}
    <button
      type="button"
      class="tm-b {b.item.tone ?? ''}"
      style:left="{((b.x / W) * 100).toFixed(2)}%"
      style:top="{((b.y / H) * 100).toFixed(2)}%"
      style:width="{((b.w / W) * 100).toFixed(2)}%"
      style:height="{((b.h / H) * 100).toFixed(2)}%"
      style:--c={b.item.color ?? "var(--accent)"}
      style:--j={i}
      title="{b.item.title}: {b.item.text}"
      aria-label="{b.item.title}, {b.item.text}: open"
      onclick={() => onopen(b.key)}
    >
      <span><span class="ld">{@render lead(b.key)}</span><b>{b.item.title}</b><small>{b.item.text}</small>{#if b.item.parts}<i class="pts"><i style:flex={b.item.parts[0]}></i><i class="o" style:flex={b.item.parts[1]}></i></i>{/if}</span>
    </button>
  {/each}
</div>

<style>
  .tm {
    position: relative;
    aspect-ratio: 100 / 38;
    margin-bottom: var(--s3);
  }
  .tm.fill {
    aspect-ratio: auto;
    height: 100%;
    margin: 0;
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
  .tm-b.rest > span {
    background: repeating-linear-gradient(135deg, var(--tint2) 0 1px, transparent 1px 7px), var(--bg-page) !important;
  }
  .tm-b.spare > span {
    background: transparent !important;
    outline: 1.5px dashed var(--ink);
    outline-offset: -1.5px;
  }
  .pts {
    display: flex;
    gap: 2px;
    height: 4px;
    margin-top: 6px;
  }
  .pts i {
    border-radius: 2px;
    background: var(--ink);
  }
  .pts .o {
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--ink);
  }
  .tm-b:hover > span,
  .tm-b:focus-visible > span {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .ld {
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
    .tm:not(.fill) {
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
    .tm-b > span small,
    .tm-b > span .pts {
      display: none;
    }
    .ld {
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
    .tm-b > span small,
    .tm-b > span .pts {
      display: none;
    }
    .ld {
      position: static;
    }
  }
  /* Too small for a logo: the area itself still opens. */
  @container (max-width: 33px) or (max-height: 33px) {
    .ld {
      display: none;
    }
  }
</style>
