<script lang="ts" generics="T">
  // A list as `Rows`, where each has more to say than a line: three rows high, its
  // picture and beside it the name, what it is for and what it is. What one can do
  // with it stands at its right; all the rest of it opens it beside the list.
  import type { Snippet } from "svelte";
  import { closed, follow, opened, router } from "../shell/router.svelte";
  import Nothing from "./Nothing.svelte";

  let {
    items,
    key,
    name,
    line,
    text,
    picture,
    side,
    empty = "Nothing here",
    emptyText,
  }: { items: T[]; key: (item: T) => string; name: (item: T) => string; /** What it is for, in a word or two. */ line: (item: T) => string | undefined; /** What it is, in a sentence. */ text: (item: T) => string | undefined; picture: Snippet<[T]>; side?: Snippet<[T]>; empty?: string; emptyText?: string } = $props();
</script>

{#if items.length}
  <ul class="flex flex-col gap-1">
    {#each items as item (key(item))}
      {@const here = router.open === key(item)}
      <li class={["entry @container relative flex items-center gap-3 rounded-lg pr-2 text-sm has-[a:focus-visible]:bg-foreground/12", here ? "is-open" : "hover:bg-muted"]}>
        <span class="flex h-(--tile-height) shrink-0 items-center self-start pl-(--tile-gap)">{@render picture(item)}</span>
        <span class="flex h-full min-w-0 flex-1 flex-col">
          <span class="flex h-(--tile-height) shrink-0 flex-col justify-center">
            <a href={here ? closed() : opened(key(item))} onclick={follow} aria-current={here ? "true" : undefined} class="truncate font-medium outline-none after:absolute after:inset-0">{name(item)}</a>
            <span class="line truncate text-xs text-muted-foreground">{line(item)}</span>
          </span>
          <span class="flex h-8 items-center pointer-coarse:h-9"><span class="truncate text-muted-foreground">{text(item)}</span></span>
        </span>
        {#if side}<span class="relative shrink-0">{@render side(item)}</span>{/if}
      </li>
    {/each}
  </ul>
{:else}
  <Nothing title={empty} text={emptyText} />
{/if}

<style>
  /* Three rows of the page's grid and the room between them. Out of sight it costs nothing. */
  .entry {
    height: calc(var(--tile-height) + var(--line));
    content-visibility: auto;
  }
  :global(:root[data-tiles="small"]) .line {
    display: none;
  }
</style>
