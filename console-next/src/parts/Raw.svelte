<script lang="ts">
  // What only IT reads, one click deeper.
  import MoreIcon from "phosphor-svelte/lib/CaretRightIcon";
  let { text, label = "Details" }: { text?: string; label?: string } = $props();
</script>

{#if text}
  <details class="group px-1 text-muted-foreground">
    <summary class="flex h-8 w-fit cursor-pointer items-center rounded-md outline-none hover:text-foreground focus-visible:text-foreground">{label}<MoreIcon class="ml-1 size-3.5 transition-transform group-open:rotate-90" /></summary>
    <p class="font-mono text-xs leading-5 break-words whitespace-pre-wrap">{text}</p>
  </details>
{/if}
