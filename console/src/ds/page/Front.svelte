<script lang="ts">
  // The first screen of a page (E-1780): its picture right under the
  // headline, what waits for the person as one narrow column beside it, and
  // the agent at the end of that column, as tall as what is left of it. With
  // nothing waiting the picture has the whole width and the agent stands under it. On a phone what waits comes first, the picture last.
  import type { Snippet } from "svelte";

  // The agent's row stands at the end of the column only where the picture is tall enough for both.
  let sideEl = $state<HTMLElement>(), picEl = $state<HTMLElement>(), under = $state(true);
  $effect(() => {
    const s = sideEl, p = picEl;
    if (!s || !p) return;
    // Both at their own height, not as tall as they stand beside each other.
    const look = () => {
      const front = s.parentElement!;
      front.classList.add("bare");
      const [side, pic] = [s.offsetHeight, p.offsetHeight];
      front.classList.remove("bare");
      under = side + row > pic + 60;
    };
    const ro = new ResizeObserver(look);
    const watch = () => {
      ro.disconnect();
      for (const el of [s, p]) for (const c of [el, ...el.children]) for (const x of [c, ...c.children]) ro.observe(x);
      look();
    };
    const mo = new MutationObserver(watch);
    mo.observe(s, { childList: true, subtree: true });
    mo.observe(p, { childList: true });
    watch();
    return () => (ro.disconnect(), mo.disconnect());
  });

  let { side, asks, row = 300, children }: { /** About how tall the agent's row stands in the column, with what else is in it. */ row?: number; /** What waits and what the agent proposes: Need, Offers. */ side?: Snippet; /** The agent's row: AskBand. */ asks?: Snippet; /** The picture, as sections. */ children: Snippet } = $props();
</script>

<div class="front" class:under>
  <div class="fr-side" bind:this={sideEl}>{@render side?.()}</div>
  <div class="fr-asks">{@render asks?.()}</div>
  <div class="fr-pic" bind:this={picEl}>{@render children()}</div>
</div>

<style>
  .front {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s3);
    margin-top: var(--s6);
    padding: 0 var(--pad);
  }
  .front:last-child {
    margin-bottom: var(--s6);
  }
  .front > div {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    gap: var(--s3);
    min-width: 0;
  }
  .front > div:not(:has(> :global(*))) {
    display: none;
  }
  .front :global(:is(.dwrap, .dgrid, .dh)) {
    margin: 0;
    padding: 0;
  }
  @media (max-width: 720px) {
    .front {
      margin-top: var(--s4);
      padding: 0 var(--s4);
    }
  }
  @media (min-width: 1200px) {
    .front:has(> .fr-side > :global(*)):has(> .fr-pic > :global(*)) {
      grid-template-columns: minmax(0, 1fr) clamp(320px, 27vw, 440px);
    }
    .fr-pic {
      grid-row: 1;
    }
    .front:has(> .fr-pic > :global(*)) > .fr-side {
      grid-area: 1 / 2;
    }
    .fr-asks {
      grid-column: 1 / -1;
    }
    .front:not(.under):has(> .fr-side > :global(*)):has(> .fr-pic > :global(*)) {
      grid-template-rows: auto 1fr;
      > .fr-pic {
        grid-row: 1 / 3;
      }
      > .fr-asks {
        grid-area: 2 / 2;
        align-content: stretch;
      }
    }
    /* The picture is as tall as what waits beside it, never the other way round. */
    .front > .fr-pic {
      display: flex;
      flex-direction: column;
    }
    .fr-pic > :global(:is(.dsec, .dwrap):last-child) {
      flex: 1;
    }
    /* Beside a taller picture the last card of the column ends where the picture does. */
    .front.under > .fr-side {
      display: flex;
      flex-direction: column;
      > :global(:last-child) {
        flex: 1;
      }
    }
    .front:global(.bare) > div {
      align-self: start;
      > :global(:last-child) {
        flex: none;
      }
    }
    /* A row's answers stand under its words: beside them there is no room. */
    .fr-side :global(.prow) {
      grid-template-columns: minmax(32px, auto) minmax(0, 1fr);
      align-items: start;
      padding-block: var(--s3);
    }
    /* A row that opens something keeps its room for the pointer outside the edge the words stand on. */
    .fr-side :global(.prow.sr) {
      margin-inline: -12px;
    }
    .fr-side :global(.prow > .tr) {
      grid-column: 2;
    }
    .fr-side :global(.prow:has(> .tr):not(.ln) > .tr) {
      flex-basis: 100%;
    }
    .fr-side :global(.pact) {
      margin-left: 44px;
    }
    /* A long answer wraps: beside large text the column is narrow. */
    .fr-side :global(.pact .b) {
      height: auto;
      min-height: 30px;
      max-width: 100%;
      padding-block: 4px;
      white-space: normal;
    }
    /* In the column the agent's words stand over its row of tools, and the ways are a list. */
    .front:not(.under):has(> .fr-side > :global(*)):has(> .fr-pic > :global(*)) > .fr-asks {
      :global(.dask) {
        grid-template-columns: minmax(0, 1fr);
        align-content: start;
        align-items: start;
      }
      :global(.tk-in) {
        display: grid;
        grid-template-columns: auto 1fr auto auto;
        padding: 14px;
        border-radius: 22px;
        row-gap: 14px;
      }
      :global(.tk-in textarea) {
        grid-column: 1 / -1;
        grid-row: 1;
        min-height: 2.8em;
        padding: 0 4px;
      }
      :global(.tk-in > .mic) {
        grid-column: 2;
        justify-self: end;
      }
    }
    .front .fr-side :global(.offers.two) {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  /* One filled button: the first thing to do. The others are as good, and wait. */
  .fr-side :global(:has(.b.p) ~ * .b.p) {
    background: var(--quiet, var(--bg-page));
    color: var(--ink);
  }
</style>
