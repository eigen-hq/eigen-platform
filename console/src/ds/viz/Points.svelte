<script lang="ts">
  // Days in a row of a list as points of light (E-587), each as large as its
  // amount; the last is today, and orange when it is far over the usual one,
  // so the others take only the cool half of the gradient. They stand still. The pointer can read a day where the list says it.
  import { theme } from "../../lib/theme/theme.svelte";
  let { of, hot = false, on = -1, height = 24, onover }: { of: number[]; /** The last one stands out. */ hot?: boolean; /** The one being read. */ on?: number; height?: number; onover?: (i: number) => void } = $props();
  const top = $derived(Math.max(1, ...of));
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class="pts" style:height="{height}px" aria-hidden="true" onpointerleave={onover && (() => onover(-1))}>
  {#each of as v, i (i)}<i class:on={on < 0 ? i === of.length - 1 : i === on} class:hot={hot && i === of.length - 1} class:z={v <= 0} onpointerenter={onover && (() => onover(i))}><em style:--s={Math.sqrt(Math.max(0, v) / top)} style:--c={theme.ramp((i / Math.max(1, of.length - 1)) * 0.46)}></em></i>{/each}
</span>

<style>
  .pts {
    display: flex;
    align-items: stretch;
    width: 100%;
  }
  i {
    flex: 1 1 0;
    min-width: 0;
    display: grid;
    place-items: center;
  }
  /* The area is the amount; one of nothing is still a day. */
  em {
    --p: var(--ink);
    width: max(2.5px, calc(var(--s) * 100%));
    max-width: 22px;
    aspect-ratio: 1;
    border-radius: 50%;
    background: radial-gradient(circle, var(--p) 25%, color-mix(in oklch, var(--p) 45%, transparent) 70%);
    opacity: 0.6;
    transition: opacity var(--d1) var(--ease), scale var(--d1) var(--ease);
  }
  :global(:root[data-lv]) em {
    --p: var(--c);
    box-shadow: 0 0 8px color-mix(in oklch, var(--p) 40%, transparent);
  }
  .on em {
    opacity: 1;
  }
  :global(:root) i.hot em {
    --p: var(--warn);
    opacity: 1;
  }
  :global(:root) i.z em {
    background: color-mix(in oklch, var(--ink) 30%, transparent);
    box-shadow: none;
  }
</style>
