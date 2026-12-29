<script lang="ts">
  // One store of data as the thing it is (E-1760): a database as a drum, files
  // as a box, as large as its room and filled as far as it is full. All of one
  // picture share one scale, so twice the room is twice the area; the lines on
  // its back are that scale, one square the same amount everywhere.
  import Tank from "./Tank.svelte";

  let { w, h, pct, cell, round = false, bad = false, label }: { /** As drawn, in pixels. */ w: number; h: number; /** How full, 0 to 100; undefined where nobody measures it. */ pct?: number; /** One square of the scale, in pixels. */ cell: number; /** A drum: a database. */ round?: boolean; bad?: boolean; label: string } = $props();
  const lid = $derived(round ? Math.min(22, h * 0.16) : 0);
</script>

<span class="brl" class:round class:none={pct === undefined} style:width="{w}px" style:height="{h}px" style:--lid="{lid}px" style:--c="{cell}px">
  <span class="in">
    {#if cell >= 7}<i aria-hidden="true"></i>{/if}
    {#if pct !== undefined}<Tank {pct} {bad} height={h - lid / 2} {label} />{:else}<span role="img" aria-label={label}></span>{/if}
  </span>
  {#if round}<span class="lid" aria-hidden="true"></span>{/if}
</span>

<style>
  .brl {
    --edge: color-mix(in oklch, var(--ink) 34%, transparent);
    position: relative;
    display: block;
    flex: none;
  }
  .in {
    position: absolute;
    inset: calc(var(--lid) / 2) 0 0;
    overflow: hidden;
    border-radius: 5px;
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--edge);
  }
  .round .in {
    border-radius: 0 0 50% 50% / 0 0 calc(var(--lid) / 2 + 2px) calc(var(--lid) / 2 + 2px);
  }
  .in :global(.tk) {
    border-radius: 0;
    background: none;
  }
  i {
    position: absolute;
    inset: 0;
    background-image: linear-gradient(to top, var(--hl) 1px, transparent 1px), linear-gradient(to right, var(--hl) 1px, transparent 1px);
    background-size: var(--c) var(--c);
    background-position: 0 100%;
  }
  .lid {
    position: absolute;
    inset: 0 0 auto;
    height: var(--lid);
    border-radius: 50%;
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--edge);
  }
  /* Over the liquid the wall is still there. */
  .in::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: inherit;
    box-shadow: inset 0 0 0 1.5px var(--edge);
    pointer-events: none;
  }
  .none .in::after,
  .none .in {
    box-shadow: none;
  }
  .none .in {
    border: 1.5px dashed var(--edge);
  }
</style>
