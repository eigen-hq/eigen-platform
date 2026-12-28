<script lang="ts">
  // A page as Eigen Office lays it out, each part a row of 32px on the side
  // bar's grid: its head, the tabs and the search, then the list. What is open lies
  // over it at the right; the head's buttons give way to it, the list goes on under it.
  import { onMount, type Snippet } from "svelte";
  import { read, type Failure } from "$lib/api/read.svelte";
  import { router } from "../shell/router.svelte";
  import { placeOf, tabOf } from "../shell/places";
  import { arrive } from "../shell/slide";
  import Head from "./Head.svelte";
  import There from "./There.svelte";
  import Search from "./Search.svelte";
  import Soon from "./Soon.svelte";
  import Tabs from "./Tabs.svelte";

  let {
    counts = {},
    find = $bindable(),
    findLabel = "Search",
    tools,
    of,
    children,
    panel,
  }: {
    /** How many there are behind a tab, by its address. */
    counts?: Record<string, number>;
    /** What is searched for; left out, the page has no search. */
    find?: string;
    findLabel?: string;
    /** Beside the search, at its right. */
    tools?: Snippet;
    /** What the page shows: until all of it is there it says so, and what did not load. */
    of: { value: unknown; failure?: Failure; again: () => void }[];
    children?: Snippet;
    panel?: Snippet;
  } = $props();

  const me = read("/v0/whoami");
  const place = $derived(placeOf(router.path));
  /** Those they may see. */
  const theirs = $derived(place?.tabs?.filter((t) => !t.roles || !me.value || t.roles.includes(me.value.role)));
  /** The tab one is on, where it is not the place's own page. */
  const tab = $derived(place?.tabs?.find((t) => t.href === router.path && t.href !== place.href));
  const ready = $derived(of.every((r) => r.value !== undefined) || of.some((r) => r.value === undefined && r.failure));
  let searching = $state(false);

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

<div class="page relative flex h-svh min-w-0 flex-1 flex-col overflow-x-clip p-2 pb-0">
  <Head title={place?.label ?? ""} here={(tab ?? place)?.label} above={tab && place} />

  <!-- There without tabs too, so every list begins in the same row. On a phone the open search takes it. -->
  <div class="gives-way mt-1 flex h-8 shrink-0 items-center gap-2 pointer-coarse:h-9">
    {#if place && theirs}
      <Tabs bind:row={tabs} label={place.label} at={router.path} tabs={theirs.map((t) => ({ ...t, id: t.href, count: counts[t.href] }))} class={searching ? "max-sm:hidden" : ""} />
    {/if}
    <div class={["ml-auto flex h-full items-center gap-2", searching ? "min-w-0 max-sm:flex-1" : "shrink-0"]}>
      {#if find !== undefined}<Search bind:value={find} bind:open={searching} label={findLabel} />{/if}
      {@render tools?.()}
    </div>
  </div>

  <div class="relative mt-1 min-h-0 flex-1 overflow-x-clip">
    <div bind:this={list} data-list class="no-scrollbar @container relative h-full overflow-auto pb-8">
      <There {of}>
        {@render children?.()}
        <!-- A list ends without the gap its rows have between them. -->
        <div class="not-first:mt-1"><Soon of={tabOf(router.path)} /></div>
      </There>
      <div class="room"></div>
    </div>
  </div>
  {@render panel?.()}
</div>

<style>
  /* Scrolled sideways, what lies under the panel comes out. */
  .room {
    position: absolute;
    top: 0;
    left: 100%;
    height: 1px;
  }
  @media (width >= 64rem) {
    :global(main:has([data-panel]:not([inert]))) .room {
      width: calc(var(--spacing-panel) + 1rem);
    }
  }
</style>
