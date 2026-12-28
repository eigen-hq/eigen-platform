<script lang="ts">
  // What one has to know first about what is open: what is wrong, and what that means.
  import WarnIcon from "phosphor-svelte/lib/WarningCircleIcon";
  let { title, text, bad = false }: { title?: string; text?: string; bad?: boolean } = $props();
</script>

<div class="flex min-h-8 gap-3 px-1">
  <span class="flex h-8 w-6 shrink-0 items-center justify-center"><WarnIcon class={["size-5", bad ? "text-destructive" : "text-amber-500"]} /></span>
  <div class="min-w-0 flex-1 py-1.5">
    {#if title}<p class="font-medium">{title}</p>{/if}
    {#if text}<p class={title ? "text-muted-foreground" : ""}>{text}</p>{/if}
  </div>
</div>
