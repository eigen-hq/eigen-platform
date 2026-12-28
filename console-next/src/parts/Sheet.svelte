<script lang="ts">
  // The page of what is open beside its list (`Split`): its picture and name, the
  // sides one can look at it from, what one does with it at their right, and below
  // what there is to say.
  import type { Component, Snippet } from "svelte";
  import { opened, router } from "../shell/router.svelte";
  import { placeOf } from "../shell/places";
  import Head from "./Head.svelte";
  import Stage from "./Stage.svelte";
  import Tabs from "./Tabs.svelte";

  let {
    of,
    title,
    here = title,
    mark,
    views = [],
    tools,
    children,
  }: {
    /** Its key in the list. */
    of: string;
    title: string;
    /** What it is called in the path. */
    here?: string;
    mark: Snippet;
    views?: { id: string; label: string; icon: Component; count?: number }[];
    tools?: Snippet;
    /** What it shows from the side one looks at. */
    children: Snippet<[view: string]>;
  } = $props();
  const place = $derived(placeOf(router.path)!);
  const view = $derived((views.find((v) => v.id === router.view) ?? views[0])?.id ?? "");
</script>

<Head {title} {here} {mark} above={{ label: place.label, href: router.path }} />
<div class="page-head gives-way mt-1 flex h-8 shrink-0 items-center gap-2 empty:hidden pointer-coarse:h-9">
  {#if views.length}<Tabs label={title} at={view} tabs={views.map((v, i) => ({ ...v, href: opened(of, i ? v.id : null) }))} />{/if}
  {#if tools}<div class="ml-auto flex shrink-0 items-center gap-1">{@render tools()}</div>{/if}
</div>
<Stage {of} at={views.findIndex((v) => v.id === view)} class="mt-1 pr-1 pb-8 pl-1.5">{@render children(view)}</Stage>
