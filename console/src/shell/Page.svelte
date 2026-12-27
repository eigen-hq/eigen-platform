<script lang="ts" generics="C extends Component<any>">
  // A page whose code may still be on its way (Part.svelte). One that
  // breaks while it is drawn says so, instead of what stood there before.
  import type { Component, Snippet } from "svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { ApiError } from "../lib/api/client";
  import Failure from "../lib/ui/Failure.svelte";
  import type { Code } from "./code.svelte";
  import { placeOf } from "./nav";
  import Part from "./Part.svelte";

  let { of, children: page }: { of: Code<C>; children: Snippet<[C]> } = $props();
</script>

<Part {of}>
  {#snippet children(P)}
    <svelte:boundary onerror={(e) => console.error(e)}>
      {@render page(P)}
      {#snippet failed(e, reset)}
        <div class="dwrap dtop"><Failure error={new ApiError({ error: "I could not draw this page.", code: "", detail: "The mistake is in the console. Your cell and your data are fine.", raw: e instanceof Error ? e.message : String(e) })} doing="showing the page {placeOf(location.pathname)?.label ?? ''}" onretry={reset} /></div>
      {/snippet}
    </svelte:boundary>
  {/snippet}
  {#snippet lost()}
    <div class="notice" role="alert">
      <Mascot mood="worry" size={48} />
      <h1>This page did not load.</h1>
      <p>The cell did not send it. Your work is safe; try again in a moment.</p>
      <button class="b p" onclick={() => location.reload()}>Try again</button>
    </div>
  {/snippet}
</Part>
