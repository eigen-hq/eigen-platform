<script lang="ts">
  // Placeholder while the page is rebuilt.
  import Old from "../../views/DeployPage.svelte";
  import type { PageProps } from "../page";
  let { open, me, onnavigate }: PageProps = $props();
</script>

{#if open}{#key open}<Old name={open} me={me.username} {onnavigate} />{/key}{/if}
