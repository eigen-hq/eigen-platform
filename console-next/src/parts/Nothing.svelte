<script lang="ts">
  // In a list's place when there is nothing to show, and why.
  import { Button } from "$lib/components/ui/button";
  let { title, text, again }: { title: string; text?: string; again?: () => void } = $props();
</script>

<div class="flex min-h-64 flex-col items-center justify-center gap-1 p-4 text-center text-sm" role={again ? "alert" : undefined}>
  <p class="font-medium">{title}</p>
  {#if text}<p class="text-balance text-muted-foreground">{text}</p>{/if}
  {#if again}<Button class="mt-3" onclick={again}>Try again</Button>{/if}
</div>
