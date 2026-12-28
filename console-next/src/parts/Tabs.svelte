<script lang="ts" module>
  import type { Component } from "svelte";
  export type Tab = { id: string; href: string; label: string; icon?: Component; /** How many there are behind it; none, and it says nothing. */ count?: number };
</script>

<script lang="ts">
  // The sides of something, or a page's lists, the picked one underlined.
  import { follow } from "../shell/router.svelte";
  import { showPicked } from "../shell/slide";

  let {
    tabs,
    at,
    label,
    short = false,
    row = $bindable(),
    class: more = "",
  }: { tabs: Tab[]; at: string; label: string; /** Where there is little room: only the picked one shows its word. */ short?: boolean; row?: HTMLElement; class?: string } = $props();

  $effect(() => {
    void at;
    showPicked(row);
  });
  // The counts and the font come later than the tabs, and make them wider.
  $effect(() => {
    const wider = new ResizeObserver(() => showPicked(row));
    for (const t of row?.children ?? []) wider.observe(t);
    return () => wider.disconnect();
  });
</script>

<nav bind:this={row} data-tabs aria-label={label} class="line-tabs no-scrollbar max-w-full min-w-0 overflow-x-auto overflow-y-hidden {more}">
  {#each tabs as t (t.id)}
    {@const here = t.id === at}
    <a href={t.href} onclick={follow} aria-current={here ? "page" : undefined} data-picked={here ? "" : undefined} title={short && !here ? t.label : undefined} class="line-tab">
      {#if t.icon}<t.icon />{/if}<span class={short && !here ? "sr-only" : ""}>{t.label}</span>{#if t.count}<span class="font-mono tabular-nums">{t.count}</span>{/if}
    </a>
  {/each}
</nav>
