<script lang="ts">
  // A part of a panel or a page under a line that names it, one row high.
  import { grid } from "$lib/grid";
  import type { Snippet } from "svelte";
  let { title, count, tools, children }: { title: string; count?: number; /** What one does with all of it, at the end of its line. */ tools?: Snippet; children: Snippet } = $props();
</script>

<section {@attach grid} aria-label={title} class="flex flex-col gap-1">
  <div class="flex min-h-8 items-center gap-1">
    <h3 class="flex h-8 min-w-0 flex-1 items-center gap-2 px-1 text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
      {title}
      {#if count !== undefined}<span class="font-mono text-xs">{count}</span>{/if}
    </h3>
    {@render tools?.()}
  </div>
  {@render children()}
</section>
