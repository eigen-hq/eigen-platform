<script lang="ts">
  // Installs (E-186, E-410): all of them on one line at the bare address,
  // and one on its own page. The address names it, so another install starts
  // the page anew.
  import type { PageProps } from "../page";
  import List from "./List.svelte";
  import View from "./View.svelte";

  let { open, me, onnavigate }: PageProps = $props();
</script>

{#if open}{#key open}<View name={open} me={me.username} {onnavigate} />{/key}{:else}<List {onnavigate} />{/if}
