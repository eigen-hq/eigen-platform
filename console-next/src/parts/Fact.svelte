<script lang="ts">
  // A row of a panel: what it is, and what this one has, a mark before it where it
  // has one. Nothing to say: no row. What one can set is itself the control (`Pick`,
  // `Word`, `Flip`), its words level with those of the other rows.
  import type { Snippet } from "svelte";
  let { label, text, mark, children, control }: { label: string; text?: string; mark?: Snippet; children?: Snippet; control?: Snippet } = $props();
</script>

{#if control}
  <div class="flex min-h-8 items-start gap-3 px-1">
    <span class="w-28 shrink-0 py-1.5 text-muted-foreground">{label}</span>
    <div class="flex min-w-0 flex-1 flex-wrap items-center">{@render control()}</div>
  </div>
{:else if text || children}
  <div class="flex min-h-8 items-start gap-3 px-1 py-1.5">
    <span class="w-28 shrink-0 text-muted-foreground">{label}</span>
    {#if mark}<span class="-my-0.5 -mr-1 flex size-6 shrink-0 items-center justify-center">{@render mark()}</span>{/if}
    <span class="min-w-0 flex-1 wrap-anywhere">{#if children}{@render children()}{:else}{text}{/if}</span>
  </div>
{/if}
