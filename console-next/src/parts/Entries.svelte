<script lang="ts" generics="T">
  // A list where each has more to say than a line: three rows high and at least as
  // wide as the side bar's entries, as many side by side as there is room for. Its
  // picture, beside it the name and what it is for, below what it is. What one can
  // do with it stands at its right; all the rest of it opens it beside the list.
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
  <ul class="grid gap-x-4 gap-y-1">
    {#each items as item (key(item))}
      {@const here = router.open === key(item)}
      <li class={["entry @container relative min-w-0 rounded-lg px-(--tile-gap) text-sm has-[a:focus-visible]:bg-foreground/12", here ? "is-open" : "bg-muted/50 hover:bg-muted"]}>
        <span class="flex h-(--tile-height) items-center gap-(--tile-gap)">
          {@render picture(item)}
          <span class="flex min-w-0 flex-1 flex-col">
            <a href={here ? closed() : opened(key(item))} onclick={follow} aria-current={here ? "true" : undefined} title={name(item)} class="truncate font-medium outline-none after:absolute after:inset-0">{name(item)}</a>
            <span class="line truncate text-xs text-muted-foreground">{line(item)}</span>
          </span>
          {#if side}<span class="relative shrink-0">{@render side(item)}</span>{/if}
        </span>
        <span class="flex h-8 items-center pointer-coarse:h-9"><span class="truncate text-xs text-muted-foreground" title={text(item)}>{text(item)}</span></span>
      </li>
    {/each}
  </ul>
{:else}
  <Nothing title={empty} text={emptyText} />
{/if}

<style>
  /* One alone is no wider than one of many. */
  ul {
    grid-template-columns: repeat(auto-fill, minmax(min(var(--tile-width), 100%), 1fr));
  }
  /* Three rows of the page's grid and the room between them. Out of sight it costs nothing. */
  .entry {
    height: calc(var(--tile-height) + var(--line));
    content-visibility: auto;
  }
  :global(:root[data-tiles="small"]) .line {
    display: none;
  }
</style>
