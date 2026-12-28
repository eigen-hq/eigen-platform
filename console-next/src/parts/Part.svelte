<script lang="ts">
  // A part of a panel or a page under a line that names it, one row high.
  import type { Snippet } from "svelte";
  let { title, count, children }: { title: string; count?: number; children: Snippet } = $props();
</script>

<section aria-label={title} class="flex flex-col gap-1">
  <h3 class="flex h-8 items-center gap-2 px-1 text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
    {title}
    {#if count !== undefined}<span class="font-mono text-xs">{count}</span>{/if}
  </h3>
  {@render children()}
</section>
