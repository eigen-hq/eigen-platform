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
  /** Whether there are more of them out of sight, at either end. */
  let before = $state(false), after = $state(false);
  const look = () => {
    if (!row) return;
    before = row.scrollLeft > 1;
    after = row.scrollLeft < row.scrollWidth - row.clientWidth - 1;
  };
  // The counts and the font come later than the tabs, and make them wider.
  $effect(() => {
    if (!row) return;
    const wider = new ResizeObserver(() => showPicked(row)), room = new ResizeObserver(look);
    for (const t of row.children) for (const o of [wider, room]) o.observe(t);
    room.observe(row);
    return () => [wider, room].forEach((o) => o.disconnect());
  });
  // A mouse's wheel turns one way only: here it goes along the row.
  const wheel = (row: HTMLElement) => {
    const turn = (e: WheelEvent) => {
      if (!e.deltaY || e.deltaX || e.ctrlKey || row.scrollWidth <= row.clientWidth) return;
      e.preventDefault();
      row.scrollLeft += e.deltaY;
    };
    row.addEventListener("wheel", turn, { passive: false });
    return () => row.removeEventListener("wheel", turn);
  };
</script>

<nav bind:this={row} {@attach wheel} onscroll={look} data-tabs data-before={before ? "" : undefined} data-after={after ? "" : undefined} aria-label={label} class="line-tabs goes-on no-scrollbar max-w-full min-w-0 overflow-x-auto overflow-y-hidden overscroll-x-contain {more}">
  {#each tabs as t (t.id)}
    {@const here = t.id === at}
    <a href={t.href} onclick={follow} aria-current={here ? "page" : undefined} data-picked={here ? "" : undefined} title={short && !here ? t.label : undefined} class="line-tab">
      {#if t.icon}<t.icon />{/if}<span class={short && !here ? "sr-only" : ""}>{t.label}</span>{#if t.count}<span class="font-mono tabular-nums">{t.count}</span>{/if}
    </a>
  {/each}
</nav>
