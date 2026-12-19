<script lang="ts" generics="C extends Component<any>">
  // A page whose code may still be on its way (code.svelte.ts).
  import type { Component, Snippet } from "svelte";
  import Mascot from "../ds/Mascot.svelte";
  import Waiting from "../ds/page/Waiting.svelte";
  import { renew, type Code } from "./code.svelte";

  let { of, children }: { of: Code<C>; children: Snippet<[C]> } = $props();
  let stuck = $state(false);
  $effect(() => {
    if (!of.page) of.bring();
  });
  $effect(() => {
    if (of.why) renew().then((yes) => (stuck = !yes));
  });
</script>

{#if of.page}
  {@render children(of.page)}
{:else if stuck}
  <div class="notice" role="alert">
    <Mascot mood="worry" size={48} />
    <h1>This page did not load.</h1>
    <p>The cell did not send it. Your work is safe; try again in a moment.</p>
    <button class="b p" onclick={() => location.reload()}>Try again</button>
  </div>
{:else}
  <Waiting />
{/if}
