<script lang="ts">
  // The cell's first AI over the page (E-1870), for what needs one to go on:
  // a button, a form, something that failed. Then that goes on by itself.
  import Sheet from "../ds/Sheet.svelte";
  import { ask } from "./ask.svelte";
  import { CONNECT } from "./code.svelte";

  const wanted = $derived(ask.wanted);
  $effect(() => {
    if (wanted) void CONNECT.bring();
  });
  function ready() {
    const then = wanted?.then;
    ask.leave();
    then?.();
  }
</script>

{#if wanted && CONNECT.page}
  <Sheet title="Connect an AI" icon="ai" mid asks={false} onclose={ask.leave}>
    <CONNECT.page onready={ready} />
  </Sheet>
{/if}
