<script lang="ts">
  // "Waits for you" at the top of a view (E-552): what only the person
  // can decide here, before anything else.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Fence from "./Fence.svelte";
  import { phone } from "../phone.svelte";

  let { title = "Waits for you", more = 0, fits: room = 3, onall, children }: { /** How many are drawn on a computer before "All": three, or five. */ fits?: 3 | 5; title?: string; /** What waits as well and is not drawn yet; onall draws it. */ more?: number; onall?: () => void; children: Snippet } = $props();

  // On a phone one at a time, on a computer three (E-1613): the others are behind one press.
  const ONE = ":is(.prow, .hold, .way)";
  let n = $state(0);
  let all = $state(false);
  const fits = $derived(phone.current ? 1 : room);
  function count(box: HTMLElement) {
    const look = () => (n = box.querySelectorAll(`:scope > ${ONE}, :scope > :is(.asks, .rs) > *`).length);
    const seen = new MutationObserver(look);
    seen.observe(box, { childList: true, subtree: true });
    look();
    return () => seen.disconnect();
  }
</script>

<div class="dwrap dtop">
  <section class="dsec need"><Fence>
    <div class="ch"><span class="ct"><Icon name="todo" /><h2>{title}</h2></span>{#if n > fits}<button type="button" class="lk" aria-expanded={all} onclick={() => ((all = !all), all && onall?.())}>{all ? "Show less" : `All ${n + more}`}</button>{/if}</div>
    <div class="dn-b" class:one={n > fits && !all && fits === 1} class:three={n > fits && !all && fits === 3} class:five={n > fits && !all && fits === 5} {@attach count}>{@render children()}</div>
  </Fence></section>
</div>

<style>
  .one > :global(:is(.prow, .hold, .way) ~ :is(.prow, .hold, .way)),
  .one > :global(:is(.prow, .hold, .way) ~ :is(.prow, .hold, .way) ~ *),
  .one > :global(:is(.asks, .rs) > * + *),
  .one > :global(:is(.asks, .rs) ~ *),
  .three > :global(:is(.prow, .hold, .way) ~ :is(.prow, .hold, .way) ~ :is(.prow, .hold, .way) ~ :is(.prow, .hold, .way)),
  .three > :global(:is(.prow, .hold, .way) ~ :is(.prow, .hold, .way) ~ :is(.prow, .hold, .way) ~ :is(.prow, .hold, .way) ~ *),
  .three > :global(:is(.asks, .rs) > :nth-child(n + 4)),
  .five > :global(:nth-child(n + 6)) {
    display: none;
  }
</style>
