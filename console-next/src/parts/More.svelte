<script lang="ts" module>
  import type { Component } from "svelte";
  /** One thing to do. It is told where it was asked for, for a question there. */
  export type Deed = { label: string; icon: Component; bad?: boolean; does: (at: HTMLElement) => unknown };
</script>

<script lang="ts">
  // What else one can do with what is open, behind three dots; what takes something
  // away comes last, under a line.
  import DotsIcon from "phosphor-svelte/lib/DotsThreeVerticalIcon";
  import { Button } from "$lib/components/ui/button";
  import * as Menu from "$lib/components/ui/dropdown-menu";
  let { deeds, label = "More", icon: Icon = DotsIcon }: { deeds: Deed[]; label?: string; icon?: Component<{ weight?: "bold" | "regular" }> } = $props();
  let button = $state<HTMLElement | null>(null);
  const sorts = $derived([deeds.filter((d) => !d.bad), deeds.filter((d) => d.bad)].filter((s) => s.length));
</script>

<Menu.Root>
  <Menu.Trigger bind:ref={button}>
    {#snippet child({ props })}<Button {...props} variant="ghost" size="icon" aria-label={label} title={label} class="pointer-coarse:size-9"><Icon weight={Icon === DotsIcon ? "bold" : "regular"} /></Button>{/snippet}
  </Menu.Trigger>
  <Menu.Content align="end" class="w-auto min-w-48">
    {#each sorts as s, i (i)}
      {#if i}<Menu.Separator />{/if}
      {#each s as d (d.label)}
        <Menu.Item variant={d.bad ? "destructive" : "default"} class="cursor-pointer pointer-coarse:min-h-9" onSelect={() => d.does(button!)}><d.icon />{d.label}</Menu.Item>
      {/each}
    {/each}
  </Menu.Content>
</Menu.Root>
