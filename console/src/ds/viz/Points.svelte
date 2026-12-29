<script lang="ts">
  // Days in a row of a list as small bars (E-1690), each as high as its
  // amount; the last is today, and orange when it is far over the usual one,
  // so the others take only the cool half of the gradient. They stand still. The pointer can read a day where the list says it.
  import { theme } from "@cell/ui/theme";
  let { of, hot = false, on = -1, height = 24, onover }: { of: number[]; /** The last one stands out. */ hot?: boolean; /** The one being read. */ on?: number; height?: number; onover?: (i: number) => void } = $props();
  const top = $derived(Math.max(1, ...of));
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class="pts" style:height="{height}px" aria-hidden="true" onpointerleave={onover && (() => onover(-1))}>
  {#each of as v, i (i)}<i class:on={on < 0 ? i === of.length - 1 : i === on} class:hot={hot && i === of.length - 1} class:z={v <= 0} onpointerenter={onover && (() => onover(i))}><em style:--s={Math.max(0, v) / top} style:--c={theme.ramp((i / Math.max(1, of.length - 1)) * 0.46)}></em></i>{/each}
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
    place-items: end center;
  }
  /* One of nothing is still a day. */
  em {
    --p: var(--ink);
    width: min(60%, 12px);
    min-width: 3px;
    height: max(3px, calc(var(--s) * 100%));
    border-radius: 3px;
    background: var(--p);
    opacity: 0.6;
    transition: opacity var(--d1) var(--ease);
  }
  :global(:root[data-lv]) em {
    --p: var(--c);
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
  }
</style>
