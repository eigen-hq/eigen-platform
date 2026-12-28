<script lang="ts" generics="V extends string">
  // One of a few values, all in sight as icons, the picked one underlined as a tab.
  import type { Component } from "svelte";
  let { value = $bindable(), options, label }: { value: V; options: { value: V; label: string; icon: Component }[]; label: string } = $props();
  const name = $props.id();
</script>

<div role="radiogroup" aria-label={label} class="line-tabs">
  {#each options as o (o.value)}
    <label title={o.label} class="line-tab cursor-pointer" data-picked={o.value === value ? "" : undefined}>
      <input type="radio" {name} class="sr-only" value={o.value} bind:group={value} aria-label={o.label} />
      <o.icon aria-hidden="true" />
    </label>
  {/each}
</div>
