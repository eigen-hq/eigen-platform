<script lang="ts">
  // The agent at the end of an area page (E-552, E-561): asked here, it
  // answers here, in the same band, with what it needs from you right under
  // its words. The first question becomes a task about this place; the next
  // ones go on in it.
  import Talk from "../talk/Talk.svelte";
  import { boundTo } from "../../lib/item";
  import { ask } from "../../shell/ask.svelte";
  import { placeOf } from "../../shell/nav";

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
  // The page's item, or the area under the name the console gives it.
  const item = $derived(boundTo(ask.path, about) ?? boundTo(ask.path, placeOf(ask.path)?.label ?? about, true));
  $effect(() => {
    ask.here = about;
    return () => (ask.here = "");
  });
</script>

{#if ask.can}
  <section class="dsec dask" class:open={!!task}>
    <div class="da-h"><b>{title}</b>{#if sub}<small>{sub}</small>{/if}</div>
    <Talk bind:task at="band" admin face {placeholder} {suggest} about={`the console page ${about}`} {item} />
  </section>
{/if}
