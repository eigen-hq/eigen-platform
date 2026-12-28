<script lang="ts">
  // In a list's place when there is nothing to show, and why.
  import type { Snippet } from "svelte";
  import { Button } from "$lib/components/ui/button";
  let { title, text, again, children }: { title: string; text?: string; again?: () => void; /** What one can do about it. */ children?: Snippet } = $props();
</script>

<div class="flex min-h-64 flex-col items-center justify-center gap-1 p-4 text-center text-sm" role={again ? "alert" : undefined}>
  <p class="font-medium">{title}</p>
  {#if text}<p class="max-w-md text-balance text-muted-foreground">{text}</p>{/if}
  {#if again}<Button class="mt-3" onclick={again}>Try again</Button>{/if}
  {#if children}<div class="mt-3">{@render children()}</div>{/if}
</div>
