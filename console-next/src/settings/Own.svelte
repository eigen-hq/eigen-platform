<script lang="ts">
  // A row of one's profile: what it is, and at the right what one has, which is
  // itself the control where one can change it.
  import type { Snippet } from "svelte";
  let { label, text, children }: { label: string; text?: string; children?: Snippet } = $props();
</script>

{#if text || children}
  <div class="flex min-h-8 items-start justify-between gap-4 px-1 pointer-coarse:min-h-9">
    <span class="shrink-0 py-1.5">{label}</span>
    <!-- The sign of a menu or a field ends where the other values do. -->
    <div class="flex min-w-0 items-center justify-end text-right text-muted-foreground *:ml-0 has-[button[aria-haspopup]]:-mr-[11px] has-[input]:-mr-[11px] [&_input]:text-right">
      {#if children}{@render children()}{:else}<span class="py-1.5 wrap-anywhere">{text}</span>{/if}
    </div>
  </div>
{/if}
