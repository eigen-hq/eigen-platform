<script lang="ts" generics="T">
  // The same list as tiles: a picture of three rows, the name as the fourth,
  // one row free under it, so they stand on the grid too.
  import type { Snippet } from "svelte";
  import { follow, opened, router } from "../shell/router.svelte";
  import Nothing from "./Nothing.svelte";

  let {
    parts,
    key,
    picture,
    title,
    empty = "Nothing here",
    emptyText,
  }: { parts: { title?: string; items: T[] }[]; key: (item: T) => string; picture: Snippet<[T]>; title: Snippet<[T]>; empty?: string; emptyText?: string } = $props();
  const shown = $derived(parts.filter((p) => p.items.length));
</script>

{#each shown as part, i (part.title ?? i)}
  <section aria-label={part.title} class={["flex flex-col gap-1", i && "mt-1"]}>
    {#if part.title}
      <h2 class="flex h-8 items-center gap-2 pl-2.5 text-sm font-medium">{part.title}<span class="font-mono text-xs font-normal text-muted-foreground">{part.items.length}</span></h2>
    {/if}
    <ul class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,11.5rem),1fr))] gap-x-4 gap-y-10 pb-9 max-sm:grid-cols-2">
      {#each part.items as item (key(item))}
        {@const here = router.open === key(item)}
        <li>
          <a href={opened(here ? undefined : key(item))} onclick={follow} aria-current={here ? "true" : undefined} class="group flex flex-col gap-1 rounded-lg outline-none">
            <span class={["flex h-26 items-center justify-center rounded-lg bg-muted ring-inset group-hover:bg-accent group-focus-visible:ring-2 group-focus-visible:ring-ring/50", here && "ring-2 ring-foreground!"]}>{@render picture(item)}</span>
            <span class="flex h-8 min-w-0 items-center gap-2 px-1 text-sm">{@render title(item)}</span>
          </a>
        </li>
      {/each}
    </ul>
  </section>
{:else}
  <Nothing title={empty} text={emptyText} />
{/each}
