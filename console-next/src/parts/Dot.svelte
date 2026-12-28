<script lang="ts">
  // Marks a tab where something is still to come (places.ts): the dot of the side bar's
  // icons (IconDot.svelte), in one's own color. What is to come stands on the page.
  import type { Coming } from "../shell/places";
  let { of }: { of: Coming } = $props();
  const says = $derived(of.soon ? "Not there yet" : "Partly there");
</script>

{#if of.soon || of.lacks}
  <span class="size-2 shrink-0 rounded-full bg-(--own)" role="img" aria-label={says} title={says}></span>
{/if}
