<script lang="ts" generics="T">
  // A list where each has more to say than a line: three rows of the page's grid, at
  // least as wide as the side bar's entries, as many side by side as there is room
  // for. Its picture is two of them high; beside it its name and what one can do with it,
  // then what it is for; below what it is. All but the button opens it beside the list.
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
      <li class={["entry @container relative flex min-w-0 flex-col gap-1 rounded-lg text-sm has-[a:focus-visible]:bg-foreground/12", here ? "is-open" : "bg-muted/50 hover:bg-muted"]}>
        <span class="flex gap-3 pl-1">
          <span class="mt-1 flex shrink-0 self-start">{@render picture(item)}</span>
          <span class="flex min-w-0 flex-1 flex-col gap-1">
            <span class="row gap-2">
              <a href={here ? closed() : opened(key(item))} onclick={follow} aria-current={here ? "true" : undefined} title={name(item)} class="min-w-0 flex-1 truncate font-medium outline-none after:absolute after:inset-0">{name(item)}</a>
              {#if side}<span class="relative flex shrink-0 pr-1">{@render side(item)}</span>{/if}
            </span>
            <span class="row second pr-2 text-muted-foreground"><span class="truncate">{line(item)}</span></span>
          </span>
        </span>
        <span class="row px-2 text-muted-foreground"><span class="truncate" title={text(item)}>{text(item)}</span></span>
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
  /* Out of sight it costs nothing. */
  .entry {
    content-visibility: auto;
    contain-intrinsic-height: 6.5rem;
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
    .second {
      display: none;
    }
    .entry {
      --tile-logo: calc(var(--line) - 0.75rem);
    }
  }
</style>
