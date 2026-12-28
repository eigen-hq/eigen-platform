<script lang="ts" generics="T">
  // Apps as tiles, each two rows high and at least as wide as the side bar, its
  // columns as far apart as those of Office's task board: the picture at the left,
  // beside it the name and a line about it. They stand side by side and share the
  // width. A part with more than three rows of them stays three rows high and goes
  // on to the right, its tiles as wide as the side bar. The parts follow each other
  // without an empty row: their titles part them.
  import type { Snippet } from "svelte";
  import { tiles } from "../shell/look.svelte";
  import { closed, opened, router } from "../shell/router.svelte";
  import Nothing from "./Nothing.svelte";
  import Tile from "./Tile.svelte";

  let {
    parts,
    key,
    picture,
    name,
    line,
    side,
    empty = "Nothing here",
    emptyText,
  }: { parts: { title: string; items: T[] }[]; key: (item: T) => string; picture: Snippet<[T]>; name: (item: T) => string; line: Snippet<[T]>; /** What one can do with it, at the tile's right. */ side?: Snippet<[T]>; empty?: string; emptyText?: string } = $props();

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
  /** Whether it has more than three rows hold. */
  const on = (items: T[]) => items.length > columns * HIGH;
</script>

<div bind:clientWidth={width}>
  {#each parts as part (part.title)}
    <section aria-label={part.title} class="mb-1 flex flex-col gap-1">
      <h2 class="flex h-8 items-center gap-2 pl-2.5 text-sm font-medium pointer-coarse:h-9">{part.title}<span class="font-normal text-muted-foreground">{part.items.length}</span></h2>
      <ul class={["grid gap-x-4 gap-y-1", on(part.items) && "shelf"]} style:--columns={columns} style:--column="{least}px" style:--high={HIGH}>
        {#each part.items as item (key(item))}
          {@const here = router.open === key(item)}
          <li class="min-w-0">
            {#snippet beside()}{@render side?.(item)}{/snippet}
            <Tile href={here ? closed() : opened(key(item))} {here} name={name(item)} side={side && beside}>
              {#snippet picture()}{@render pictureOf(item)}{/snippet}
              {#snippet line()}{@render lineOf(item)}{/snippet}
            </Tile>
          </li>
        {/each}
      </ul>
    </section>
  {:else}
    <Nothing title={empty} text={emptyText} />
  {/each}
</div>

{#snippet pictureOf(item: T)}{@render picture(item)}{/snippet}
{#snippet lineOf(item: T)}{@render line(item)}{/snippet}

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
</style>
