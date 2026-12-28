<script lang="ts" generics="T">
  // The same list as tiles, each two rows high and about as wide as the side bar:
  // the picture at the left, beside it the name and a line about it.
  import type { Snippet } from "svelte";
  import { follow, opened, router } from "../shell/router.svelte";
  import Nothing from "./Nothing.svelte";

  let {
    parts,
    key,
    picture,
    name,
    line,
    empty = "Nothing here",
    emptyText,
  }: { parts: { title?: string; items: T[] }[]; key: (item: T) => string; picture: Snippet<[T]>; name: (item: T) => string; line: Snippet<[T]>; empty?: string; emptyText?: string } = $props();
  const shown = $derived(parts.filter((p) => p.items.length));
</script>

{#each shown as part, i (part.title ?? i)}
  <section aria-label={part.title} class="mb-9 flex flex-col gap-1">
    {#if part.title}
      <h2 class="flex h-8 items-center gap-2 pl-2.5 text-sm font-medium">{part.title}<span class="font-mono text-xs font-normal text-muted-foreground">{part.items.length}</span></h2>
    {/if}
    <ul class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,var(--tile-width)),1fr))] gap-1">
      {#each part.items as item (key(item))}
        {@const here = router.open === key(item)}
        <li class="min-w-0">
          <a
            href={opened(here ? undefined : key(item))}
            onclick={follow}
            aria-current={here ? "true" : undefined}
            title={name(item)}
            class={["flex h-(--tile-height) items-center gap-(--tile-gap) rounded-md bg-muted/60 px-(--tile-gap) text-sm ring-inset outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring/50", here && "bg-muted ring-2 ring-foreground!"]}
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

<style>
  /* One row high there is room for the name alone. */
  :global(:root[data-tiles="small"]) .tile-line {
    display: none;
  }
</style>
