<script lang="ts">
  // What there is to say, side by side where there is room for two.
  import { grid } from "$lib/grid";
  import type { Snippet } from "svelte";
  let { children, more }: { children: Snippet; more?: Snippet } = $props();
</script>

<div class="grid items-start gap-x-12 gap-y-1 @3xl:grid-cols-2">
  <div {@attach grid} class="flex min-w-0 flex-col gap-1">{@render children()}</div>
  {#if more}<div {@attach grid} class="flex min-w-0 flex-col gap-1">{@render more()}</div>{/if}
</div>
