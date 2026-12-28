<script lang="ts">
  // One setting: its name, and at the right what one sets; on a phone under it.
  import type { Snippet } from "svelte";
  let { label, sample, children }: { label: string; sample?: Snippet; children: Snippet } = $props();
</script>

<div class={["flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-1", !sample && "mb-9 pointer-coarse:mb-10"]}>
  <span class="flex h-8 items-center pointer-coarse:h-9 max-sm:basis-full">{label}</span>
  <div class="flex h-8 min-w-0 items-center pointer-coarse:h-9 max-sm:w-full max-sm:justify-end">{@render children()}</div>
  {@render sample?.()}
</div>
