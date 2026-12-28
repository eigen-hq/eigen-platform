<script lang="ts" generics="V extends string">
  // One of a few values, all in sight: the picked one raised.
  import type { Component } from "svelte";
  let { value = $bindable(), options, label, iconOnly = false }: { value: V; options: { value: V; label: string; icon: Component }[]; label: string; iconOnly?: boolean } = $props();
</script>

<div role="radiogroup" aria-label={label} class="inline-flex h-8 w-fit items-center rounded-lg bg-muted p-[3px] pointer-coarse:h-9">
  {#each options as o (o.value)}
    <label title={iconOnly ? o.label : undefined} class="flex h-full cursor-pointer items-center gap-1.5 rounded-md px-2 text-sm font-medium text-foreground/60 hover:text-foreground has-checked:bg-background has-checked:text-foreground has-checked:shadow-sm has-focus-visible:ring-2 has-focus-visible:ring-ring/50 dark:has-checked:bg-input/60 [&_svg]:size-4">
      <input type="radio" class="sr-only" value={o.value} bind:group={value} />
      <o.icon aria-hidden="true" />
      <span class={iconOnly ? "sr-only" : ""}>{o.label}</span>
    </label>
  {/each}
</div>
