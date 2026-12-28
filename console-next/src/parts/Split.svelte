<script lang="ts" generics="T">
  // A list one works through, as Eigen Office's areas and notes: it stands in a
  // column as wide as the side bar, right beside it – its tabs, its search, its
  // tiles –, and what is open has the page (`Sheet`). On a narrow window each has it
  // alone: first the list, then what one opened, and its path leads back.
  import { onMount, type Snippet } from "svelte";
  import { MediaQuery } from "svelte/reactivity";
  import OverviewIcon from "phosphor-svelte/lib/HouseIcon";
  import CloseIcon from "phosphor-svelte/lib/XIcon";
  import FindIcon from "phosphor-svelte/lib/MagnifyingGlassIcon";
  import type { Failure } from "$lib/api/read.svelte";
  import { opened, router } from "../shell/router.svelte";
  import { placeOf, tabOf } from "../shell/places";
  import { arrive } from "../shell/slide";
  import Head from "./Head.svelte";
  import Nothing from "./Nothing.svelte";
  import Soon from "./Soon.svelte";
  import Tabs from "./Tabs.svelte";
  import type { Standing } from "./Stand.svelte";
  import There from "./There.svelte";
  import Tile from "./Tile.svelte";

  let {
    of,
    counts = {},
    find = $bindable(),
    findLabel,
    tools,
    parts,
    all,
    key,
    name,
    picture,
    line,
    empty,
    emptyText,
    covers = false,
    stands,
    children,
    overview,
    overviewLine = "",
  }: {
    of: { value: unknown; failure?: Failure; again: () => void }[];
    counts?: Record<string, number>;
    find: string;
    findLabel: string;
    /** At the end of the search's row. */
    tools?: Snippet;
    /** The list as it shows, in one part or under several names. */
    parts: { title?: string; items: T[] }[];
    /** All that can be open, whatever is searched for. */
    all: T[];
    key: (item: T) => string;
    name: (item: T) => string;
    picture: Snippet<[T]>;
    line: Snippet<[T]>;
    empty: string;
    emptyText?: string;
    /** Each wears the page's picture. */
    covers?: boolean;
    /** How it stands, where that is worth saying. */
    stands?: (item: T) => Standing | undefined;
    /** What is open. */
    children: Snippet<[T]>;
    /** All of them together, as a tile of its own over the search; it is open till one picks one. */
    overview?: Snippet;
    /** The line about all of them, on its tile. */
    overviewLine?: string;
  } = $props();

  const place = $derived(placeOf(router.path));
  const tab = $derived(place?.tabs?.find((t) => t.href === router.path && t.href !== place.href));
  const ready = $derived(of.every((r) => r.value !== undefined) || of.some((r) => r.value === undefined && r.failure));
  const shown = $derived(parts.filter((p) => p.items.length));
  // None picked yet: beside the list stands its first one, so the page is never empty.
  // A search does not change what is open.
  let first = $state.raw<string>();
  $effect.pre(() => {
    const top = shown[0]?.items[0];
    if (top && !all.some((i) => key(i) === first)) first = key(top);
  });
  // What an address names and is not there stands as that, never as another one.
  const ALL = "overview";
  const together = $derived(!!overview && (router.open ?? ALL) === ALL);
  const open = $derived(together ? undefined : all.find((i) => key(i) === (router.open ?? first)));

  /** Room for both; without it nothing is open until one opens it. */
  const both = new MediaQuery("width >= 64rem");

  let list: HTMLElement;
  let tabs = $state<HTMLElement>();
  let there = $state.raw(() => {});
  onMount(() => {
    there = arrive(router.path, list, tabs);
  });
  $effect(() => {
    if (ready) there();
  });
</script>

<div class="split flex h-svh min-w-0 flex-1 gap-4 p-2 pb-0">
  <aside aria-label={place?.label} class={["relative flex min-w-0 flex-col gap-1 max-lg:flex-1 lg:w-64 lg:shrink-0", router.open && "max-lg:hidden"]}>
    <div class="-mb-1 flex flex-col lg:hidden"><Head title={place?.label ?? ""} here={(tab ?? place)?.label} above={tab && place} /></div>
    {#if place?.tabs}
      <div class="flex h-8 shrink-0 pointer-coarse:h-9 max-lg:mt-1"><Tabs bind:row={tabs} label={place.label} at={router.path} tabs={place.tabs.map((t) => ({ ...t, id: t.href, count: counts[t.href] }))} /></div>
    {/if}
    {#if overview}
      {@const lit = together && (both.current || !!router.open)}
      <div class="shrink-0 max-lg:mt-1">
        <Tile href={opened(ALL)} here={lit} name="Overview" cover={covers ? place?.href : undefined} tall>
          {#snippet picture()}<span class="flex size-6 items-center justify-center rounded-[25%] bg-foreground text-background"><OverviewIcon class="size-3.5" /></span>{/snippet}
          {#snippet line()}{overviewLine}{/snippet}
        </Tile>
      </div>
    {/if}
    <search class="flex h-8 shrink-0 items-center gap-1 pl-1 pointer-coarse:h-9 max-lg:mt-1">
      <label class="flex h-full min-w-0 flex-1 items-center gap-1">
        <span class="flex w-6 shrink-0 justify-center"><FindIcon class="size-4" /></span>
        <input
          bind:value={find}
          onkeydown={(e) => {
            if (e.key !== "Escape") return;
            e.preventDefault();
            if (find) find = "";
            else e.currentTarget.blur();
          }}
          type="search"
          placeholder="{findLabel}…"
          aria-label={findLabel}
          class="h-full min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground md:text-sm [&::-webkit-search-cancel-button]:hidden"
        />
      </label>
      {#if find}<button type="button" onclick={() => (find = "")} aria-label="Clear the search" title="Clear the search" class="keyed flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-lg hover:bg-muted pointer-coarse:size-9"><CloseIcon class="size-4" /></button>{/if}
      {@render tools?.()}
    </search>
    <div class="relative min-h-0 flex-1 overflow-x-clip">
      <div bind:this={list} data-list class="no-scrollbar relative h-full overflow-x-hidden overflow-y-auto pb-8">
        <There {of}>
          {#each shown as part, i (part.title ?? i)}
            <section aria-label={part.title} class={["flex flex-col gap-1", i && "mt-1"]}>
              {#if part.title}<h2 class="flex h-8 items-center gap-2 px-1 text-sm text-muted-foreground before:h-px before:min-w-3 before:flex-1 before:bg-border after:h-px after:min-w-3 after:flex-1 after:bg-border pointer-coarse:h-9"><span class="truncate">{part.title}</span><span class="font-mono text-xs">{part.items.length}</span></h2>{/if}
              <ul class="flex flex-col gap-1">
                {#each part.items as item (key(item))}
                  <li>
                    <!-- From one to the next one stays on the same side of it. -->
                    <Tile href={opened(key(item), router.view)} here={item === open && (both.current || !!router.open)} name={name(item)} cover={covers ? place?.href : undefined} tall stands={stands?.(item)}>
                      {#snippet picture()}{@render pictureOf(item)}{/snippet}
                      {#snippet line()}{@render lineOf(item)}{/snippet}
                    </Tile>
                  </li>
                {/each}
              </ul>
            </section>
          {:else}
            <Nothing title={find ? "Nothing found" : empty} text={find ? "Try another word." : emptyText} />
          {/each}
        </There>
      </div>
    </div>
  </aside>
  <div class={["relative flex min-w-0 flex-1 flex-col overflow-x-clip", !router.open && "max-lg:hidden"]}>
    {#if ready && together}{@render overview!()}{:else if ready && open}{@render children(open)}{:else}<Head title={place?.label ?? ""} here={(tab ?? place)?.label} above={tab && place} />{#if ready && router.open}<Nothing title="That is not here any more" text="It was removed or has another name now. Pick another one from the list." />{:else if ready}<div class="mt-10 pr-1 pl-1.5"><Soon of={tabOf(router.path)} /></div>{/if}{/if}
  </div>
</div>

{#snippet pictureOf(item: T)}{@render picture(item)}{/snippet}
{#snippet lineOf(item: T)}{@render line(item)}{/snippet}
