<script lang="ts" module>
  import type { Inline } from "../../lib/prose";
  export type Stop = { slug: string; title: string; rest: Inline[] };
</script>

<script lang="ts">
  // The start path in the guide's text (E-427): each step another page to
  // open, ticked when this cell has done it. Only the next one says more.
  import type { Snippet } from "svelte";
  import { readState } from "../../lib/guidestate";
  import Icon from "@cell/ui/Icon.svelte";

  let { stops, start = 1, line }: { stops: Stop[]; start?: number; /** Draws a piece of the text. */ line: Snippet<[Inline[]]> } = $props();
  let ticks = $state<Record<string, boolean | undefined>>({});
  let read = $state(false);
  const next = $derived(read ? stops.find((s) => !ticks[s.slug])?.slug : undefined);
  $effect(() => {
    void Promise.all(stops.map(({ slug }) => readState(slug).then((s) => (ticks[slug] = s?.ok)))).finally(() => (read = true));
  });
</script>

<ol>
  {#each stops as s, k (k)}
    <li class:done={ticks[s.slug]}>
      <a href="/guide/{s.slug}">
        <span class="n" aria-hidden="true">{#if ticks[s.slug]}<Icon name="check" size={14} />{:else}{start + k}{/if}</span>
        <span class="pt"><b>{s.title}</b><em title="Done in this cell">{#if ticks[s.slug]}Done{/if}</em>{#if s.slug === next && s.rest.length}<small>{@render line(s.rest)}</small>{/if}</span>
        <Icon name="caret" size={14} />
      </a>
    </li>
  {/each}
</ol>

<style>
  ol {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
  }
  li:not(:last-child)::before {
    content: "";
    position: absolute;
    top: 44px;
    bottom: -6px;
    left: 27.25px;
    border-left: 1.5px solid var(--line);
  }
  :global(:root[data-lv]) li.done:not(:last-child)::before {
    border-color: var(--g1);
  }
  .n {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--ink);
  }
  a {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) 14px;
    gap: 12px;
    align-items: start;
    padding: 6px 12px;
    border-radius: var(--r-md);
    color: inherit;
    text-decoration: none;
    transition: background var(--d1) var(--ease);
  }
  a:hover,
  a:focus-visible {
    background: var(--tint-ink);
  }
  .done .n {
    background: var(--ink);
    color: var(--bg-page);
  }
  a > :global(svg) {
    margin-top: 7px;
    rotate: -90deg;
    color: var(--mute);
  }
  .pt {
    display: grid;
    /* Beside the title and always there: a tick that comes later moves nothing. */
    grid-template-columns: minmax(0, 1fr) 6ch;
    padding-top: 3px;
    min-width: 0;
  }
  .pt b {
    color: var(--ink);
    font-weight: 600;
  }
  .pt em {
    font-style: normal;
    text-align: right;
    align-self: center;
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--ink);
  }
  .pt small {
    grid-column: 1 / -1;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
