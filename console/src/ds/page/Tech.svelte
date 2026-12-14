<script lang="ts">
  // "Show for technicians" (E-552): the technical facts of a thing, one
  // click deeper. People who chose to see technical detail see them open.
  import { prefs } from "../../lib/prefs.svelte";

  let { cells }: { cells: [string, string][] } = $props();
  let open = $state<boolean>();
  const shown = $derived(open ?? prefs.tech);
</script>

<div class="ap-f"><button type="button" class="lk2" aria-expanded={shown} onclick={() => (open = !shown)}>{shown ? "Hide technical detail" : "Show for technicians"}</button></div>
{#if shown}
  <div class="ap-t">
    {#each cells as [l, v] (l)}<div><span>{l}</span><b>{v}</b></div>{/each}
  </div>
{/if}

<style>
  button {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
  }
</style>
