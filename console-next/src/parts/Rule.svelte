<script lang="ts">
  // What holds for the whole place, in a page of rules: what it is, what it means
  // for people, and at its right how it is set.
  import type { Snippet } from "svelte";
  let { title, text, long = false, children }: { title: string; text?: string; /** What it holds may be long: it stands under its words. */ long?: boolean; children: Snippet } = $props();
</script>

<div class={["flex min-h-8 px-1", long ? "flex-col" : "items-start gap-4"]}>
  <div class={["min-w-0 flex-1", long ? "pt-1.5" : "py-1.5"]}>
    <p>{title}</p>
    {#if text}<p class="text-muted-foreground">{text}</p>{/if}
  </div>
  <!-- The sign of a menu or a field ends where the switches do. -->
  <div class={long ? "min-w-0" : "max-w-3/5 shrink-0 *:ml-0 has-[button[aria-haspopup]]:-mr-[11px] has-[input]:-mr-[11px]"}>{@render children()}</div>
</div>
