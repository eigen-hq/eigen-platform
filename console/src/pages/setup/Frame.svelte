<script lang="ts">
  // The screen of the first hour (E-680): what is asked on one side, the cell
  // itself on the other. Setup.svelte and Welcome.svelte fill it.
  import type { Snippet } from "svelte";
  import { alive, moves } from "../../ds/alive";
  import Mark from "@cell/ui/Mark.svelte";
  import Aurora from "../../shell/Aurora.svelte";

  let { scene = "", way, picture, children }: { scene?: string; /** Beside the name: the steps, if there are any. */ way?: Snippet; picture: Snippet; children: Snippet } = $props();
</script>

<div class="ob" class:live={moves()} data-scene={scene}>
  <Aurora mood="ok" />
  <header>
    <span class="brand"><Mark size={24} />Eigen</span>
    {@render way?.()}
  </header>

  <aside>
    <div class="pic">{@render picture()}</div>
  </aside>

  <main use:alive tabindex="-1">{@render children()}</main>
</div>

<style>
  /* One column of content, held in the middle: the name, the question and
     every answer begin at its left edge, the steps and the picture share its
     right half. The question stands still, whatever happens under it. */
  .ob {
    --head: 72px;
    position: relative;
    isolation: isolate;
    display: grid;
    grid-template: var(--head) 1fr / minmax(0, 1.08fr) minmax(0, 1fr);
    column-gap: clamp(var(--s8), 5vw, 72px);
    min-height: 100dvh;
    padding-inline: max(var(--pad), (100% - 1240px) / 2);
    background: var(--bg-page);
    overflow-x: clip;
  }
  header {
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: subgrid;
    align-items: center;
  }
  .ob > :global(.aur) {
    border-radius: 0;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-lead);
    font-weight: 700;
    letter-spacing: var(--tr-t);
  }
  main {
    grid-area: 2 / 1;
    container: sheet / inline-size;
    align-self: start;
    min-width: 0;
    padding: clamp(var(--s4), 7vh, 64px) 0 calc(var(--s8) * 2);
    outline: 0; /* has the keyboard only until the first Tab */
  }
  aside {
    grid-area: 2 / 2;
    position: sticky;
    top: 0;
    align-self: start;
    display: grid;
    height: calc(100dvh - var(--head));
    padding-bottom: var(--s5);
  }
  .pic {
    min-height: 0;
  }

  /* What every scene is made of. */
  .live :global(.scene > *) {
    animation: rise 0.55s var(--ease) both;
  }
  .live :global(.scene > :nth-child(2)) {
    animation-delay: 60ms;
  }
  .live :global(.scene > :nth-child(3)) {
    animation-delay: 120ms;
  }
  .live :global(.scene > :nth-child(n + 4)) {
    animation-delay: 180ms;
  }
  .ob :global(h1) {
    margin: 0;
    font-size: var(--t-hero);
    font-weight: 700;
    line-height: 1.05;
    letter-spacing: var(--tr-d);
    text-wrap: balance;
    overflow-wrap: break-word;
    outline: 0;
  }
  .ob :global(.over) {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin: 0 0 var(--s2);
    font-size: var(--t-lead);
    font-weight: 500;
    line-height: 24px;
    color: var(--mute);
    text-wrap: pretty;
  }
  .ob :global(.over svg) {
    flex: none;
    height: 24px;
    color: var(--ok);
  }
  .ob :global(.scene > .why) {
    margin: var(--s3) 0 0;
    max-width: 56ch;
    font-size: var(--t-lead);
    line-height: 1.5;
    color: var(--t2);
    text-wrap: pretty;
  }
  .ob :global(.act) {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    margin-top: var(--s5);
  }
  .ob :global(.frm > .act) {
    margin-top: 4px;
  }
  .ob :global(.act .lk) {
    font-size: var(--t-sm);
  }
  .ob :global(.b:not(.p)) {
    background: var(--surface);
  }
  .ob :global(.dsec) {
    margin-top: var(--s5);
  }
  .ob :global(.dsec .b:not(.p)) {
    background: var(--bg-page);
  }
  .ob :global(.b.big) {
    height: var(--h-l);
    padding: 0 20px;
    font-size: var(--t-body);
  }
  .ob :global(.note) {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
    text-wrap: pretty;
  }
  /* Where they tell the cell something: the same edge and light as every line to the agent. */
  .ob :global(.tell) {
    border: 1.5px solid transparent;
    border-radius: var(--r-lg);
    background: linear-gradient(var(--surface), var(--surface)) padding-box, linear-gradient(var(--line), var(--line)) border-box;
  }
  .ob :global(.tell:focus-within) {
    outline: 0;
    background: linear-gradient(var(--surface), var(--surface)) padding-box, var(--grad) border-box;
  }
  :global(:root[data-lv]) .ob :global(.tell:focus-within) {
    box-shadow: -10px 0 26px -14px color-mix(in oklch, var(--g1) var(--glw, 0%), transparent), 10px 0 26px -14px color-mix(in oklch, var(--g3) var(--glw, 0%), transparent), 0 8px 26px -14px color-mix(in oklch, var(--g2) var(--glw, 0%), transparent);
  }
  /* What the cell understood of it. */
  .ob :global(mark) {
    background: linear-gradient(90deg, var(--g1), var(--g2)) 0 100% / 100% 2px no-repeat;
  }
  @media (max-width: 980px) {
    .ob {
      --head: 56px;
      grid-template: var(--head) auto 1fr / minmax(0, 1fr);
      padding-inline: max(var(--s4), (100% - 600px) / 2);
    }
    header {
      grid-template-columns: auto minmax(0, 1fr);
      gap: var(--s5);
    }
    aside {
      grid-area: 2 / 1;
      position: relative;
      height: 250px;
      padding: 0;
    }
    main {
      grid-area: 3 / 1;
      padding: var(--s4) 0 calc(var(--s8) * 2 + 40px);
    }
  }
  @media (max-width: 720px) {
    .ob :global(h1) {
      font-size: var(--t-num);
      line-height: 1.1;
    }
    .ob :global(.dsec) {
      padding: var(--s4);
    }
    /* The step on goes over the whole width, and what stands beside it too. */
    .ob :global(.act > .b.p) {
      flex: 1 1 100%;
      justify-content: center;
    }
    .ob :global(.act > .b.p ~ .b) {
      flex: 1 1 auto;
      justify-content: center;
    }
  }
  @media (pointer: coarse) {
    .ob :global(.b.big) {
      height: 44px;
    }
  }
</style>
