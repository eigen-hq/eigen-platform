<script lang="ts">
  // An assistant's mark (E-412): its own drawing on a tile, else the spark.
  import type { Client } from "../clients";
  import Tile from "./Tile.svelte";

  let { client, size = 30 }: { client: Client; size?: number } = $props();
</script>

{#if client.mark}
  <span class="mark" style:--s="{size}px"><svg viewBox="0 0 24 24" aria-hidden="true"><path d={client.mark.path} fill="#{client.mark.hex}" /></svg></span>
{:else}
  <Tile icon="spark" {size} />
{/if}

<style>
  .mark {
    flex: none;
    display: grid;
    place-items: center;
    width: var(--s);
    height: var(--s);
    border-radius: calc(var(--s) * 0.3);
    background: var(--color-logo);
  }
  .mark svg {
    width: 62%;
    height: 62%;
  }
</style>
