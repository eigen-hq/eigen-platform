<script lang="ts" module>
  import type { Snippet } from "svelte";

  export type Column<T> = {
    label: string;
    /** How wide, as a class. */
    width: string;
    /** From which width of the page on it shows; left out: always. */
    from?: "md" | "lg" | "xl";
    /** At its right edge: numbers and times. */
    end?: boolean;
  } & ({ text: (item: T) => string | undefined } | { cell: Snippet<[T]> });

  const froms = { md: "hidden @xl:flex", lg: "hidden @3xl:flex", xl: "hidden @5xl:flex" };
</script>

<script lang="ts" generics="T">
  // A page's list, as Office's: rows of 32px, 4px apart, a mark, a name, and
  // what else there is to say in columns. A row opens what it is about beside
  // the list.
  import { closed, follow, opened, router } from "../shell/router.svelte";
  import Nothing from "./Nothing.svelte";

  type Part = { title?: string; items: T[] };
  let {
    label,
    parts,
    key,
    name,
    title,
    mark,
    columns = [],
    empty = "Nothing here",
    emptyText,
    opens = true,
  }: {
    /** What the names in it are: over the first column. */
    label: string;
    /** The list, in one part or under several names. */
    parts: Part[];
    key: (item: T) => string;
    name: (item: T) => string;
    /** The name with more to it. */
    title?: Snippet<[T]>;
    mark?: Snippet<[T]>;
    columns?: Column<T>[];
    empty?: string;
    emptyText?: string;
    /** Whether there is more to a row than it says itself. */
    opens?: boolean;
  } = $props();

  const shown = $derived(parts.filter((p) => p.items.length));
  const row = "flex h-8 shrink-0 items-center gap-3 rounded-md pr-2.5 pl-1 text-sm pointer-coarse:h-9";
</script>

{#snippet inside(item: T)}
  {#if mark}<span class="flex w-6 shrink-0 items-center justify-center">{@render mark(item)}</span>{/if}
  <span class="min-w-0 flex-1 truncate">{#if title}{@render title(item)}{:else}{name(item)}{/if}</span>
  {#each columns as c (c.label)}
    <span class={["min-w-0 shrink-0 items-center text-muted-foreground", c.from ? froms[c.from] : "flex", c.end && "justify-end tabular-nums not-last:mr-3", c.width]}>
      {#if "cell" in c}{@render c.cell(item)}{:else}<span class="truncate">{c.text(item)}</span>{/if}
    </span>
  {/each}
{/snippet}

{#if shown.length}
  <div class="{row} text-xs text-muted-foreground" aria-hidden="true">
    <span class={["min-w-0 flex-1 truncate", mark ? "pl-9" : "pl-1.5"]}>{label}</span>
    {#each columns as c (c.label)}
      <span class={["min-w-0 shrink-0 truncate", c.from ? froms[c.from] : "flex", c.end && "justify-end not-last:mr-3", c.width]}>{c.label}</span>
    {/each}
  </div>
  {#each shown as part, i (part.title ?? i)}
    <section aria-label={part.title ?? label} class={["flex flex-col gap-1", i ? "mt-10 pointer-coarse:mt-11" : "mt-1"]}>
      {#if part.title}
        <h2 class="{row} gap-2 pl-2.5 font-medium">{part.title}<span class="font-mono text-xs font-normal text-muted-foreground">{part.items.length}</span></h2>
      {/if}
      <ul class="flex flex-col gap-1">
        {#each part.items as item (key(item))}
          {@const here = opens && router.open === key(item)}
          <li class="resting">
            {#if opens}
              <a href={here ? closed() : opened(key(item))} onclick={follow} aria-current={here ? "true" : undefined} class={[row, here ? "is-open outline-none" : "keyed hover:bg-muted"]}>
                {@render inside(item)}
              </a>
            {:else}
              <div class={row}>{@render inside(item)}</div>
            {/if}
          </li>
        {/each}
      </ul>
    </section>
  {/each}
{:else}
  <Nothing title={empty} text={emptyText} />
{/if}

<style>
  /* Out of sight a row costs nothing: a list may be long. */
  .resting {
    content-visibility: auto;
    contain-intrinsic-height: 2rem;
  }
</style>
