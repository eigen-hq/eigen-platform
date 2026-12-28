<script lang="ts">
  // What is still to come at the place one is on (places.ts), below what is there.
  import SoonIcon from "phosphor-svelte/lib/CircleDashedIcon";
  import type { Coming } from "../shell/places";
  import Line from "./Line.svelte";
  import Part from "./Part.svelte";
  let { of }: { of?: Coming } = $props();
  const lines = $derived(of?.soon ?? of?.lacks);
</script>

{#if lines}
  <div class="text-sm">
    <Part title="Still to come" count={lines.length}>
      {#each lines as text (text)}<Line {text}>{#snippet mark()}<SoonIcon class="size-4 text-muted-foreground" />{/snippet}</Line>{/each}
    </Part>
  </div>
{/if}
