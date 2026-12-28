<script lang="ts">
  // One of a list as a tile, two rows high: its picture at the left, beside it the
  // name and a line about it. With a cover it is one row higher, as an area of
  // Eigen Office: the page's picture on top, running out into the tile's ground,
  // with how it stands on it where there is
  // something to say; then the line about it, and a small mark and the name at the foot.
  import type { Snippet } from "svelte";
  import Stand, { type Standing } from "./Stand.svelte";
  import { follow } from "../shell/router.svelte";
  import { coverOf, coverUrls } from "../shell/covers.svelte";
  let {
    href,
    here,
    name,
    picture,
    line,
    cover,
    stands,
  }: { href: string; /** It stands open. */ here: boolean; name: string; picture: Snippet; line: Snippet; /** The place whose picture it wears. */ cover?: string; /** How it stands, for one with a cover: "Runs" goes without saying. */ stands?: Standing } = $props();
  const urls = $derived(cover ? coverUrls(coverOf(cover)) : []);
  /** Each shows a part of the picture of its own, always the same one. */
  const part = $derived(([...name].reduce((n, c) => (n * 31 + c.charCodeAt(0)) % 101, 7) * 37) % 101);
</script>

<a
  {href}
  onclick={follow}
  aria-current={here ? "true" : undefined}
  title={name}
  class={[
    "rounded-lg text-sm",
    cover ? "covered relative isolate flex flex-col justify-end gap-1 overflow-hidden px-1" : "flex h-(--tile-height) items-center gap-(--tile-gap) px-(--tile-gap)",
    here ? "is-open outline-none" : "keyed bg-muted/50 hover:bg-muted",
  ]}
>
  {#if cover}
    {#each urls as url, i (url)}
      <img src={url} alt="" draggable="false" style:object-position="{part}% 25%" class={["worn pointer-events-none absolute inset-0 -z-10 size-full object-cover", urls.length > 1 && (i ? "opacity-0 dark:opacity-100" : "dark:opacity-0")]} />
    {/each}
    {#if stands}<span class="absolute inset-x-1 top-0 flex h-8 items-center"><span class="min-w-0 rounded-md bg-background/85 px-1.5 leading-6 text-foreground"><Stand {...stands} /></span></span>{/if}
    <span class="tile-line flex h-8 items-center text-muted-foreground"><span class="min-w-0 truncate">{@render line()}</span></span>
    <span class="flex h-8 items-center gap-3"><span class="flex w-6 shrink-0 justify-center">{@render picture()}</span><span class="min-w-0 flex-1 truncate font-medium">{name}</span></span>
  {:else}
    {@render picture()}
    <span class="flex min-w-0 flex-1 flex-col">
      <span class="truncate font-medium">{name}</span>
      <span class="tile-line truncate text-xs text-muted-foreground">{@render line()}</span>
    </span>
  {/if}
</a>

<style>
  /* Three rows of the page's grid and the room between them, whatever stands in it. */
  .covered {
    height: 6.5rem;
  }
  :global(:root[data-tiles="large"]) .covered {
    height: 8.75rem;
  }
  /* One row less there is room for the name alone. */
  :global(:root[data-tiles="small"]) .covered {
    height: 4.25rem;
  }
  :global(:root[data-tiles="small"]) .tile-line {
    display: none;
  }
  /* It has run out where the words are, so they are read on any picture. */
  .worn {
    mask-image: linear-gradient(to bottom, #000 10%, rgb(0 0 0 / 0.85) 18%, rgb(0 0 0 / 0.6) 26%, rgb(0 0 0 / 0.32) 34%, rgb(0 0 0 / 0.12) 43%, transparent 54%);
  }
</style>
