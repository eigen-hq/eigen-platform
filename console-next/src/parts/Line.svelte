<script lang="ts">
  // A row of a part: a mark, its words, what else it says at the end.
  import type { Snippet } from "svelte";
  let { mark, text, more }: { mark?: Snippet; text: string; more?: string } = $props();
</script>

<div class="flex min-h-8 items-center gap-3 px-1">
  {#if mark}<span class="flex w-6 shrink-0 items-center justify-center">{@render mark()}</span>{/if}
  <span class="min-w-0 flex-1 py-1.5">{text}</span>
  {#if more}<span class="shrink-0 text-xs text-muted-foreground">{more}</span>{/if}
</div>
