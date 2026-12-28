<script lang="ts">
  // What is shown once all it needs is there; until then nothing, or what did not load.
  // What is not theirs to see stays so, however often one tries.
  import type { Snippet } from "svelte";
  import type { Failure } from "$lib/api/read.svelte";
  import Nothing from "./Nothing.svelte";
  let { of, children }: { of: { value: unknown; failure?: Failure; again: () => void }[]; children: Snippet } = $props();
  const missing = $derived(of.filter((r) => r.value === undefined));
  const failed = $derived(missing.find((r) => r.failure)?.failure);
</script>

{#if failed}
  <Nothing title={failed.error} text={failed.detail} again={failed.code === "forbidden" ? undefined : () => missing.forEach((r) => r.again())} />
{:else if !missing.length}
  {@render children()}
{/if}
