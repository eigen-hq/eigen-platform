<script lang="ts" generics="T extends string">
  // By what a list is sorted and parted, as over Office's files: what is picked,
  // and a menu with the others. On a phone and in a column its sign alone.
  import MoreIcon from "phosphor-svelte/lib/CaretDownIcon";
  import SortIcon from "phosphor-svelte/lib/SortAscendingIcon";
  import { Button } from "$lib/components/ui/button";
  import * as Menu from "$lib/components/ui/dropdown-menu";
  import type { Choice } from "../shell/look.svelte";

  let { order, names, small = false }: { order: Choice<T>; names: Record<T, string>; small?: boolean } = $props();
</script>

<Menu.Root>
  <Menu.Trigger>
    {#snippet child({ props })}
      {#if small}
        <Button {...props} variant="ghost" size="icon" title="Sort by" class="pointer-coarse:size-9"><span class="sr-only">Sort by {names[order.value]}</span><SortIcon /></Button>
      {:else}
        <Button {...props} variant="ghost" title="Sort by" class="shrink-0 max-sm:size-8 max-sm:px-0 pointer-coarse:h-9 max-sm:pointer-coarse:w-9">
          <span class="sr-only">Sort by</span>
          <span class="max-sm:sr-only">{names[order.value]}</span>
          <MoreIcon data-icon="inline-end" class="max-sm:hidden" />
          <SortIcon class="sm:hidden" />
        </Button>
      {/if}
    {/snippet}
  </Menu.Trigger>
  <Menu.Content align="end" class="w-auto">
    <Menu.RadioGroup bind:value={() => order.value, (v) => (order.value = v as T)} aria-label="Sort by">
      {#each order.all as by (by)}
        <Menu.RadioItem value={by} closeOnSelect class="cursor-pointer pointer-coarse:min-h-9">{names[by]}</Menu.RadioItem>
      {/each}
    </Menu.RadioGroup>
  </Menu.Content>
</Menu.Root>
