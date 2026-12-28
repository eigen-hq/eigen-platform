<script lang="ts">
  // A row of a panel: what it is, and what this one has. Nothing to say: no row.
  import type { Snippet } from "svelte";
  let { label, text, children }: { label: string; text?: string; children?: Snippet } = $props();
</script>

{#if text || children}
  <div class="flex min-h-8 items-start gap-3 px-1 py-1.5">
    <span class="w-28 shrink-0 text-muted-foreground">{label}</span>
    <span class="min-w-0 flex-1 break-words">{#if children}{@render children()}{:else}{text}{/if}</span>
  </div>
{/if}
