<script lang="ts" generics="V extends string">
  // Sets a value: all it can be on one ground, the picked one raised. What only
  // switches the view is a Choice, underlined as a tab.
  import type { Component } from "svelte";
  type Option = { value: V; label: string; icon?: Component<{ class?: string }>; ink?: string };
  let { value = $bindable(), options, label, standard }: { value: V; options: Option[]; label: string; /** As it comes: its name is bold. */ standard?: V } = $props();
  const name = $props.id();
</script>

<div role="radiogroup" aria-label={label} class="value-tabs no-scrollbar max-w-full overflow-x-auto overflow-y-hidden">
  {#each options as o (o.value)}
    <label class="line-tab cursor-pointer" data-picked={o.value === value ? "" : undefined}>
      <input type="radio" {name} class="sr-only" value={o.value} bind:group={value} />
      {#if o.icon}<o.icon class={o.ink} />{/if}
      <span class={o.value === standard ? "font-bold" : ""}>{o.label}</span>
    </label>
  {/each}
</div>
