<script lang="ts">
  // One of a list as a tile, two rows high: its picture at the left, beside it the
  // name and a line about it. Without a logo of its own it is a plain one, its rows on
  // the page's lines: the line about it, or how it stands where there is something to
  // say, and below a small mark and the name. One listed is laid out as an app of the
  // catalog is (`Entries`): the name, then how it stands where there is something to
  // say, else the line; a ground only under the pointer and on the open one. One may
  // have a button of its own at the right: then its name is the link, and reaches over
  // all the rest of it.
  import type { Snippet } from "svelte";
  import Stand, { type Standing } from "./Stand.svelte";
  import { follow } from "../shell/router.svelte";
  let {
    href,
    here,
    name,
    picture,
    line,
    plain = false,
    listed = false,
    stands,
    side,
  }: { href: string; /** It stands open. */ here: boolean; name: string; picture: Snippet; line: Snippet; /** Its mark is an icon, not a logo. */ plain?: boolean; /** In a column, as the apps of the catalog. */ listed?: boolean; /** How it stands, for a plain or a listed one: "Runs" goes without saying. */ stands?: Standing; /** What one can do with it right there. */ side?: Snippet } = $props();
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
    plain ? "flex h-(--tile-height) flex-col justify-center gap-1 px-1" : listed ? "listed flex gap-3 pl-1" : "flex h-(--tile-height) items-center gap-(--tile-gap) px-(--tile-gap)",
    here ? "is-open outline-none" : listed ? "keyed hover:bg-muted" : "keyed bg-muted/50 hover:bg-muted",
  ]}
>
  {#if plain}
    <span class="tile-line flex h-8 items-center px-1 text-muted-foreground pointer-coarse:h-9">{#if stands}<Stand {...stands} />{:else}<span class="min-w-0 truncate">{@render line()}</span>{/if}</span>
    <span class="flex h-8 items-center gap-3 pointer-coarse:h-9"><span class="flex w-6 shrink-0 justify-center">{@render picture()}</span><span class="min-w-0 flex-1 truncate font-medium">{name}</span>{#if stands}<span class="line-below min-w-0"><Stand {...stands} /></span>{/if}</span>
  {:else if listed}
    <span class="mt-1 flex shrink-0 self-start">{@render picture()}</span>
    <span class="flex min-w-0 flex-1 flex-col gap-1 pr-2">
      <span class="flex h-8 items-center gap-2 pointer-coarse:h-9">
        <span class="min-w-0 flex-1 truncate font-medium">{name}</span>
        {#if stands?.tone}<span class="line-below shrink-0" title={stands.say}><Stand {...stands} dot /></span>{/if}
      </span>
      <span class="tile-line flex h-8 items-center text-muted-foreground pointer-coarse:h-9">{#if stands}<Stand {...stands} />{:else}<span class="truncate">{@render line()}</span>{/if}</span>
    </span>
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
  /* The picture is two rows high, 4px from every edge of them. */
  .listed {
    --tile-logo: calc(2 * var(--line) - 0.75rem);
  }
  :global(:root[data-tiles="small"]) .listed {
    --tile-logo: calc(var(--line) - 0.75rem);
  }
  /* One row less there is room for the name alone; a listed one has its line in the row below. */
  .line-below {
    display: none;
  }
  :global(:root[data-tiles="small"]) .line-below {
    display: block;
  }
  :global(:root[data-tiles="small"]) .tile-line {
    display: none;
  }
</style>
