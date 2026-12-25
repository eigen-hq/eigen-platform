<script lang="ts">
  // The agent at the end of an area page (E-552, E-561): asked here, it
  // answers here, in the same band, with what it needs from you right under
  // its words. The first question becomes a task about this place; the next
  // ones go on in it.
  import type { Followed } from "../talk/follow.svelte";
  import Where from "../talk/Where.svelte";
  import Talk from "../talk/Talk.svelte";
  import { boundTo } from "../../lib/item";
  import { ask } from "../../shell/ask.svelte";
  import { placeOf } from "../../shell/nav";
  import Fence from "./Fence.svelte";

  let {
    title,
    sub = "",
    placeholder,
    about,
    suggest = [],
  }: {
    title: string;
    /** Only what the title and the placeholder do not say. */
    sub?: string;
    placeholder: string;
    /** What the questions here are about, for the agent. */
    about: string;
    /** Questions people often ask here, one tap each. */
    suggest?: string[];
  } = $props();

  let task = $state("");
  let followed = $state.raw<Followed | null>(null);
  // The page's item, or the area under the name the console gives it.
  const item = $derived(boundTo(ask.path, about) ?? boundTo(ask.path, placeOf(ask.path)?.label ?? about, true));
  $effect(() => {
    ask.here = about;
    return () => (ask.here = "");
  });
</script>

{#if ask.can}
  <section class="dsec dask" class:open={!!task}><Fence>
    <div class="da-h"><h2>{title}</h2>{#if sub}<small>{sub}</small>{/if}</div>
    {#if task && followed?.t}
      <div class="da-w"><Where f={followed} small /><button type="button" class="lk" onclick={() => (task = "")}>Ask something else</button><a class="lk" href="/agents/{encodeURIComponent(task)}">Open as a page ›</a></div>
    {/if}
    <Talk bind:task bind:followed at="band" face {placeholder} {suggest} about={`the console page ${about}`} {item} />
  </Fence></section>
{/if}

<style>
  .da-w {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 16px;
    margin-bottom: var(--s3);
    font-size: var(--t-cap);
  }
  .da-w > :global(.wh) {
    flex: 1;
    min-width: 200px;
  }
</style>
