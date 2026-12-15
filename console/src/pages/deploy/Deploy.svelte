<script lang="ts">
  // A deploy on its own page (E-186, E-410), one page per deploy: the
  // address names it, so another deploy starts the page anew.
  import type { PageProps } from "../page";
  import View from "./View.svelte";

  let { open, me, onnavigate }: PageProps = $props();
  // The deploys live on Your apps; the bare address leads there.
  $effect(() => {
    if (!open) onnavigate("/apps");
  });
</script>

{#if open}{#key open}<View name={open} me={me.username} {onnavigate} />{/key}{/if}
