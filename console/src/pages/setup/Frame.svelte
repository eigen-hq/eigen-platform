<script lang="ts">
  // The screen of the first hour (E-680): what is asked on one side, the cell
  // itself on the other. Setup.svelte and Welcome.svelte fill it.
  import type { Snippet } from "svelte";
  import { alive, moves } from "../../ds/alive";
  import Mark from "../../ds/Mark.svelte";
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

  <main use:alive>{@render children()}</main>
</div>

<style>
  .ob {
    position: relative;
    isolation: isolate;
    display: grid;
    grid-template: auto 1fr / minmax(0, 1.08fr) minmax(0, 1fr);
    min-height: 100dvh;
    background: var(--bg-page);
    overflow-x: clip;
  }
  header {
    grid-column: 1 / -1;
    display: flex;
    align-items: center;
    gap: var(--s8);
    padding: var(--s5) var(--pad);
  }
  .ob > :global(.aur) {
    border-radius: 0;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: var(--t-lead);
    font-weight: 700;
    letter-spacing: var(--tr-t);
  }
  main {
    grid-area: 2 / 1;
    container: sheet / inline-size;
    align-self: center;
    justify-self: end;
    width: 100%;
    max-width: 660px;
    padding: var(--s4) var(--pad) calc(var(--s8) * 2);
  }
  aside {
    grid-area: 2 / 2;
    position: sticky;
    top: 0;
    align-self: start;
    display: grid;
    height: calc(100dvh - 90px);
    padding: 0 var(--pad) var(--s5) 0;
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
    font-size: clamp(30px, 3.5vw, 48px);
    font-weight: 700;
    line-height: 1.06;
    letter-spacing: var(--tr-d);
    text-wrap: balance;
    outline: 0;
  }
  .ob :global(.over) {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0 0 10px;
    font-size: var(--t-lead);
    font-weight: 500;
    line-height: 1.4;
    color: var(--mute);
  }
  .ob :global(.why) {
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
  .ob :global(.act .lk) {
    font-size: var(--t-sm);
  }
  .ob :global(.b:not(.p)) {
    background: var(--surface);
  }
  .ob :global(.big) {
    height: 44px;
    padding: 0 22px;
    font-size: var(--t-body);
  }
  .ob :global(.note) {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
    text-wrap: pretty;
  }
  @media (max-width: 980px) {
    .ob {
      grid-template: auto auto 1fr / minmax(0, 1fr);
    }
    header {
      padding: var(--s4);
      gap: var(--s5);
    }
    aside {
      grid-area: 2 / 1;
      position: relative;
      height: 250px;
      padding: 0 var(--s4);
    }
    main {
      grid-area: 3 / 1;
      align-self: start;
      justify-self: center;
      padding: var(--s4) var(--s4) calc(var(--s8) * 2 + 40px);
    }
  }
</style>
