<script lang="ts" generics="T">
  // Apps as tiles, each two rows high and at least as wide as the side bar, its
  // columns as far apart as those of Office's task board: the picture at the left,
  // beside it the name and a line about it. As shelves each part is three tiles
  // high and goes on to the right; else all of a part is in sight.
  import type { Snippet } from "svelte";
  import { tiles } from "../shell/look.svelte";
  import { follow, opened, router } from "../shell/router.svelte";
  import Nothing from "./Nothing.svelte";

  let {
    parts,
    key,
    picture,
    name,
    line,
    shelves = false,
    empty = "Nothing here",
    emptyText,
  }: { parts: { title: string; items: T[] }[]; key: (item: T) => string; picture: Snippet<[T]>; name: (item: T) => string; line: Snippet<[T]>; shelves?: boolean; empty?: string; emptyText?: string } = $props();

  const HIGH = 3;
  const GAP = 16;
  let width = $state(0);
  // What a tile is wide at least stands in app.css, by the size one picked.
  const least = $derived.by(() => {
    void tiles.value;
    const root = getComputedStyle(document.documentElement);
    return parseFloat(root.getPropertyValue("--tile-width")) * parseFloat(root.fontSize);
  });
  const columns = $derived(Math.max(1, Math.floor((width + GAP) / (least + GAP))));
  // Where a shelf goes on, the next column looks out at the edge: on all of them, so they stay in line.
  const on = $derived(shelves && parts.some((p) => p.items.length > columns * HIGH));
  const column = $derived((width - (columns - 1) * GAP - (on ? GAP + 32 : 0)) / columns);
</script>

<div bind:clientWidth={width}>
  {#each parts as part (part.title)}
    <section aria-label={part.title} class="mb-9 flex flex-col gap-1">
      <h2 class="flex h-8 items-center gap-2 pl-2.5 text-sm font-medium pointer-coarse:h-9">{part.title}<span class="font-normal text-muted-foreground">{part.items.length}</span></h2>
      <ul class={["grid gap-x-4 gap-y-1", shelves && "shelf"]} style:--column="{column}px" style:--columns={columns} style:--high={Math.min(HIGH, part.items.length)}>
        {#each part.items as item (key(item))}
          {@const here = router.open === key(item)}
          <li class="min-w-0">
            <a
              href={opened(here ? undefined : key(item))}
              onclick={follow}
              aria-current={here ? "true" : undefined}
              title={name(item)}
              class={["flex h-(--tile-height) items-center gap-(--tile-gap) rounded-lg bg-muted/50 px-(--tile-gap) text-sm ring-inset outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring/50", here && "bg-muted ring-2 ring-foreground!"]}
            >
              {@render picture(item)}
              <span class="flex min-w-0 flex-1 flex-col">
                <span class="truncate font-medium">{name(item)}</span>
                <span class="tile-line truncate text-xs text-muted-foreground">{@render line(item)}</span>
              </span>
            </a>
          </li>
        {/each}
      </ul>
    </section>
  {:else}
    <Nothing title={empty} text={emptyText} />
  {/each}
</div>

<style>
  ul {
    grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
  }
  .shelf {
    grid-template: repeat(var(--high), auto) / none;
    grid-auto-flow: column;
    grid-auto-columns: var(--column);
    overflow-x: auto;
    scroll-snap-type: x proximity;
    & > li {
      scroll-snap-align: start;
    }
  }
  /* One row high there is room for the name alone. */
  :global(:root[data-tiles="small"]) .tile-line {
    display: none;
  }
</style>
