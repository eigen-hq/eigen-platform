<script lang="ts">
  // One of a list as a tile, two rows high: its picture at the left, beside it the
  // name and a line about it.
  import type { Snippet } from "svelte";
  import { follow } from "../shell/router.svelte";
  let { href, here, name, picture, line }: { href: string; /** It stands open. */ here: boolean; name: string; picture: Snippet; line: Snippet } = $props();
</script>

<a
  {href}
  onclick={follow}
  aria-current={here ? "true" : undefined}
  title={name}
  class={["flex h-(--tile-height) items-center gap-(--tile-gap) rounded-lg px-(--tile-gap) text-sm", here ? "is-open outline-none" : "keyed bg-muted/50 hover:bg-muted"]}
>
  {@render picture()}
  <span class="flex min-w-0 flex-1 flex-col">
    <span class="truncate font-medium">{name}</span>
    <span class="tile-line truncate text-xs text-muted-foreground">{@render line()}</span>
  </span>
</a>

<style>
  /* One row high there is room for the name alone. */
  :global(:root[data-tiles="small"]) .tile-line {
    display: none;
  }
</style>
