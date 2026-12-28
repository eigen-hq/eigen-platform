<script lang="ts">
  // A part of a panel or a page under a line that names it, one row high. Where a panel
  // is made of a few such parts alone, each has its name as a picked tab has it.
  import { grid } from "$lib/grid";
  import type { Snippet } from "svelte";
  let { title, count, tab = false, tools, children }: { title: string; tab?: boolean; count?: number; /** What one does with all of it, at the end of its line. */ tools?: Snippet; children: Snippet } = $props();
</script>

<section {@attach grid} aria-label={title} class="flex flex-col gap-1">
  <div class="flex min-h-8 items-center gap-1 {tab ? "justify-between pointer-coarse:h-9" : ""}">
    {#if tab}
      <h3 class="line-tabs h-8 pointer-coarse:h-9"><span data-picked class="line-tab">{title}</span></h3>
    {:else}
      <h3 class="flex h-8 min-w-0 flex-1 items-center gap-2 px-1 text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
        {title}
        {#if count !== undefined}<span class="font-mono text-xs">{count}</span>{/if}
      </h3>
    {/if}
    {@render tools?.()}
  </div>
  {@render children()}
</section>
