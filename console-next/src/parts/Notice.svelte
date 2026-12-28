<script lang="ts">
  // What one has to know first about what is open: what is wrong, what that means,
  // and what one can do about it.
  import type { Snippet } from "svelte";
  import WarnIcon from "phosphor-svelte/lib/WarningCircleIcon";
  let { title, text, bad = false, children }: { title?: string; text?: string; bad?: boolean; children?: Snippet } = $props();
</script>

<div class="flex min-h-8 gap-3 px-1">
  <span class="flex h-8 w-6 shrink-0 items-center justify-center"><WarnIcon class={["size-5", bad ? "text-destructive" : "text-amber-500"]} /></span>
  <div class="min-w-0 flex-1 py-1.5">
    {#if title}<p class="font-medium">{title}</p>{/if}
    {#if text}<p class={title ? "text-muted-foreground" : ""}>{text}</p>{/if}
    {#if children}<div class="flex flex-wrap gap-2 pt-2">{@render children()}</div>{/if}
  </div>
</div>
