<script lang="ts">
  // A processor as its cores (E-1760): one square each, lit as far as they
  // are busy. A square is as large in every machine of a picture, so eight
  // cores are twice the size of four.
  import { across } from "../../lib/scale";

  let { n, busy, side, gap = 3, bad = false, label }: { n: number; /** Cores in use; undefined where nobody measures it. */ busy?: number; /** One core as drawn, in pixels. */ side: number; gap?: number; bad?: boolean; label: string } = $props();
  const all = $derived(Math.max(1, Math.ceil(n)));
</script>

<span class="c" class:bad class:none={busy === undefined} role="img" aria-label={label} style:grid-template-columns="repeat({across(all)}, {side}px)" style:gap="{gap}px">
  {#each { length: all } as _, i (i)}<i style:height="{side}px" style:--f="{Math.max(0, Math.min(1, (busy ?? 0) - i)) * 100}%"></i>{/each}
</span>

<style>
  .c {
    display: grid;
    justify-content: center;
    align-content: end;
  }
  i {
    border-radius: 3px;
    background: linear-gradient(to top, var(--g1) var(--f), var(--bg-page) var(--f));
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 34%, transparent);
  }
  .bad i {
    background: linear-gradient(to top, var(--bad) var(--f), var(--bg-page) var(--f));
  }
  .none i {
    background: none;
    box-shadow: none;
    border: 1.5px dashed color-mix(in oklch, var(--ink) 34%, transparent);
  }
</style>
