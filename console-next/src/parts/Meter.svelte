<script lang="ts">
  // How full something is.
  let { of, label }: { of?: number; label: string } = $props();
  const share = $derived(of === undefined ? undefined : Math.min(100, Math.round(of * 100)));
</script>

{#if share === undefined}
  <span class="text-muted-foreground">Not measured</span>
{:else}
  <span class="flex w-full items-center gap-2" role="img" aria-label="{label}: {share} %">
    <svg viewBox="0 0 100 4" preserveAspectRatio="none" class="h-1 min-w-0 flex-1 overflow-hidden rounded-full bg-muted-foreground/20" aria-hidden="true">
      <rect width={share} height="4" class={share >= 90 ? "fill-destructive" : share >= 75 ? "fill-amber-500" : "fill-foreground/70"} />
    </svg>
    <span class="w-9 shrink-0 text-right text-xs tabular-nums">{share} %</span>
  </span>
{/if}
