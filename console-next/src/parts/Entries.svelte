<script lang="ts" generics="T">
  // A list of what one can get: two rows of the page's grid, at least as wide as the
  // side bar's entries, as many side by side as there is room for. Its picture is as
  // high as both; beside it its name and what one can do with it, then what it is for.
  // All but the button opens it beside the list. A free row above each, the first ones
  // too; a ground only under the pointer and on the open one, as in the other lists.
  import type { Snippet } from "svelte";
  import { closed, follow, opened, router } from "../shell/router.svelte";
  import Nothing from "./Nothing.svelte";

  let {
    items,
    key,
    name,
    line,
    picture,
    side,
    empty = "Nothing here",
    emptyText,
  }: { items: T[]; key: (item: T) => string; name: (item: T) => string; /** What it is for. */ line: (item: T) => string | undefined; picture: Snippet<[T]>; side?: Snippet<[T]>; empty?: string; emptyText?: string } = $props();
</script>

{#if items.length}
  <ul class="grid gap-x-4">
    {#each items as item (key(item))}
      {@const here = router.open === key(item)}
      <li class={["entry @container relative min-w-0 rounded-lg text-sm has-[a:focus-visible]:bg-foreground/12", here ? "is-open" : "hover:bg-muted"]}>
        <span class="flex gap-3 pl-1">
          <span class="mt-1 flex shrink-0 self-start">{@render picture(item)}</span>
          <span class="flex min-w-0 flex-1 flex-col gap-1">
            <span class="row gap-2">
              <a href={here ? closed() : opened(key(item))} onclick={follow} aria-current={here ? "true" : undefined} title={name(item)} class="min-w-0 flex-1 truncate font-medium outline-none after:absolute after:inset-0">{name(item)}</a>
              {#if side}<span class="relative flex shrink-0 pr-1">{@render side(item)}</span>{/if}
            </span>
            <span class="row second pr-2 text-muted-foreground"><span class="truncate" title={line(item)}>{line(item)}</span></span>
          </span>
        </span>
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
    /* A row and what always stands between two. */
    row-gap: calc(var(--line) + 0.25rem);
    /* The same above the first: the page has its 4px there already. */
    padding-top: var(--line);
  }
  /* Out of sight it costs nothing. */
  .entry {
    content-visibility: auto;
    contain-intrinsic-height: 4.25rem;
  }
  .row {
    display: flex;
    height: calc(var(--line) - 0.25rem);
    align-items: center;
  }
  /* The picture is two rows high, 4px from every edge of them, as all that stands in a row. */
  .entry {
    --tile-logo: calc(2 * var(--line) - 0.75rem);
  }
  :global(:root[data-tiles="small"]) {
    ul {
      row-gap: 0.25rem;
      padding-top: 0;
    }
    .second {
      display: none;
    }
    .entry {
      --tile-logo: calc(var(--line) - 0.75rem);
    }
  }
</style>
