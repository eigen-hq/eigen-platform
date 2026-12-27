<script lang="ts" generics="C extends Component<any>">
  // What is drawn by code of its own (code.svelte.ts): a page, or what a page
  // opens one click deeper. It may still be on its way.
  import type { Component, Snippet } from "svelte";
  import Waiting from "../ds/page/Waiting.svelte";
  import { ApiError } from "../lib/api/client";
  import Failure from "../lib/ui/Failure.svelte";
  import { renew, type Code } from "./code.svelte";

  let { of, height, children, lost }: { of: Code<C>; /** How much room it takes while it waits. */ height?: number; children: Snippet<[C]>; /** What stands here when it does not come. */ lost?: Snippet } = $props();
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
{:else if !stuck}
  <Waiting {height} />
{:else if lost}
  {@render lost()}
{:else}
  <Failure error={new ApiError({ error: "I could not open this.", code: "", detail: "Your cell did not send all of it. Nothing is lost.", raw: of.why })} doing="opening a part of this page" onretry={() => ((stuck = false), of.bring())} />
{/if}
