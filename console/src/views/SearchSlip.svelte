<script lang="ts">
  // The one choice of the knowledge search that waits for an admin (E-483),
  // as one row: no machine has the memory for its model, and a provider
  // could read the texts. Whatever they choose, it goes.
  import Tile from "../lib/ui/Tile.svelte";
  import LinkSlip from "./LinkSlip.svelte";

  let { provider }: { provider: string } = $props();
</script>

<LinkSlip
  href="/knowledge#/search"
  title="The search of your knowledge finds words only"
  text="To also find what means the same, something has to read the texts, and no machine has the memory to spare. {provider} could do it."
  go="Decide"
>
  {#snippet pic()}<Tile icon="search" size={36} />{/snippet}
</LinkSlip>
