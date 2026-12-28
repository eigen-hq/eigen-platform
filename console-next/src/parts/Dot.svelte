<script lang="ts">
  // Marks what is not finished yet, at a place, a tab or the settings (places.ts): full,
  // where nothing is there so far, a ring, where something still lacks. It has the ink
  // of the words beside it: color says that something is wrong. Under the pointer it says
  // what is to come: on the page that stands below the list, often far down.
  import type { Coming } from "../shell/places";
  let { of, class: more = "" }: { of: Coming; class?: string } = $props();
  const says = $derived(of.soon ? "Not there yet" : "Partly there");
</script>

{#if of.soon || of.lacks}
  <span class={["size-[7px] shrink-0 rounded-full", of.soon ? "bg-current" : "border-[1.5px] border-current", more]} role="img" aria-label={says} title={[says, ...(of.soon ?? of.lacks ?? []).map((l) => `– ${l}`)].join("\n")}></span>
{/if}
