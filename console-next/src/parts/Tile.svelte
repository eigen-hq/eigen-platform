<script lang="ts">
  // One of a list as a tile, two rows high: its picture at the left, beside it the
  // name and a line about it. With a cover it is one row higher, as an area of
  // Eigen Office: the page's picture on top, running out into the tile's ground,
  // with how it stands on it where there is something to say; then the line about it,
  // and a small mark and the name at the foot. A tall one without a cover has the same
  // three rows the other way round: picture, name and line in the upper two, how it
  // stands in the last. One of two rows may have a button of its own at the right:
  // then its name is the link, and reaches over all the rest of it.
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
    tall = false,
    stands,
    side,
  }: { href: string; /** It stands open. */ here: boolean; name: string; picture: Snippet; line: Snippet; /** The place whose picture it wears. */ cover?: string; /** As high as one with a cover. */ tall?: boolean; /** How it stands, for one three rows high: "Runs" goes without saying. */ stands?: Standing; /** What one can do with it right there. */ side?: Snippet } = $props();
  const urls = $derived(cover ? coverUrls(coverOf(cover)) : []);
  /** Each shows a part of the picture of its own, always the same one. */
  const part = $derived(([...name].reduce((n, c) => (n * 31 + c.charCodeAt(0)) % 101, 7) * 37) % 101);
</script>

{#if side}
  <div class={["@container relative rounded-lg text-sm has-[a.over:focus-visible]:bg-foreground/12", here ? "is-open" : "bg-muted/50 hover:bg-muted"]}>
    <div class="flex h-(--tile-height) items-center gap-(--tile-gap) px-(--tile-gap)">
      {@render picture()}
      <span class="flex min-w-0 flex-1 flex-col">
        <a {href} onclick={follow} aria-current={here ? "true" : undefined} title={name} class="over truncate font-medium outline-none after:absolute after:inset-0">{name}</a>
        <span class="tile-line truncate text-xs text-muted-foreground">{@render line()}</span>
      </span>
      <span class="relative shrink-0">{@render side()}</span>
    </div>
  </div>
{:else}
<a
  {href}
  onclick={follow}
  aria-current={here ? "true" : undefined}
  title={name}
  class={[
    "rounded-lg text-sm",
    cover ? "covered relative isolate flex flex-col justify-end gap-1 overflow-hidden px-1" : tall ? "tall flex flex-col gap-1" : "flex h-(--tile-height) items-center gap-(--tile-gap) px-(--tile-gap)",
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
  {:else if tall}
    <span class="flex h-(--tile-height) shrink-0 items-center gap-(--tile-gap) px-(--tile-gap)">{@render upper()}</span>
    <span class="flex h-8 items-center px-(--tile-gap) pointer-coarse:h-9">{#if stands}<Stand {...stands} />{:else}<span class="line-below min-w-0 truncate text-xs text-muted-foreground">{@render line()}</span>{/if}</span>
  {:else}
    {@render upper()}
  {/if}
</a>
{/if}

{#snippet upper()}
  {@render picture()}
  <span class="flex min-w-0 flex-1 flex-col">
    <span class="truncate font-medium">{name}</span>
    <span class="tile-line truncate text-xs text-muted-foreground">{@render line()}</span>
  </span>
{/snippet}

<style>
  /* Three rows of the page's grid and the room between them, whatever stands in it. */
  .covered,
  .tall {
    height: calc(var(--tile-height) + var(--line));
  }
  /* One row less there is room for the name alone; a tall one has its line in the row below. */
  .line-below {
    display: none;
  }
  :global(:root[data-tiles="small"]) .line-below {
    display: block;
  }
  :global(:root[data-tiles="small"]) .tile-line {
    display: none;
  }
  /* It has run out where the words are, so they are read on any picture. */
  .worn {
    mask-image: linear-gradient(to bottom, #000 10%, rgb(0 0 0 / 0.85) 18%, rgb(0 0 0 / 0.6) 26%, rgb(0 0 0 / 0.32) 34%, rgb(0 0 0 / 0.12) 43%, transparent 54%);
  }
</style>
