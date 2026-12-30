<script lang="ts">
  // A tile's detail on Start (E-552), as the design draws it: a sheet that
  // opens where the tile is, with the tile's picture and numbers in full,
  // then the agent right there, with questions people often ask about it.
  // What is asked here stays here: the answer comes in the same sheet.
  import type { Snippet } from "svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dialog } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Talk from "../../ds/talk/Talk.svelte";
  import { backCloses } from "../../ds/back";

  let {
    title,
    icon,
    page,
    wide = false,
    at,
    suggest = [],
    placeholder,
    onclose,
    children,
  }: {
    title: string;
    icon: IconName;
    page?: string;
    wide?: boolean;
    /** Where the tile's top was in the window, so the sheet opens there. */
    at: number;
    suggest?: string[];
    placeholder?: string;
    onclose: () => void;
    /** The body; say hands words to the agent in this sheet, when the person may ask. */
    children: Snippet<[((text: string) => void) | undefined]>;
  } = $props();

  let task = $state("");
  let talk = $state<{ put: (text: string, now?: boolean) => void }>();
  const say = (text: string) => talk?.put(text, true);
  let box = $state<HTMLElement>();
  let top = $state(64);
  $effect(() => backCloses(() => onclose()));
  // Where the tile was, kept inside the window while the conversation grows.
  $effect(() => {
    const el = box;
    if (!el) return;
    const place = () => (top = Math.max(16, Math.min(at - 24, innerHeight - el.offsetHeight - 16)));
    place();
    const seen = new ResizeObserver(place);
    seen.observe(el);
    addEventListener("resize", place);
    return () => (seen.disconnect(), removeEventListener("resize", place));
  });
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && onclose()} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="pkb" onclick={onclose}></div>
<div class="peek" class:wide role="dialog" aria-label={title} tabindex="-1" bind:this={box} use:dialog style:top="{top}px">
  <header class="pkh">
    <span class="t"><Icon name={icon} size={18} /><h2>{title}</h2></span>
    <span class="r">
      {#if page}<a class="lk" href={page} onclick={onclose}>Open page ›</a>{/if}
      <button class="x" aria-label="Close" onclick={onclose}><Icon name="x" size={14} /></button>
    </span>
  </header>
  <div class="pks">{@render children(ask.can ? say : undefined)}</div>
  {#if ask.can}
    <div class="tkp">
      <Talk bind:this={talk} bind:task at="band" face {suggest} placeholder={placeholder ?? `Ask about ${title === title.toUpperCase() ? title : title.toLowerCase()} …`} about={`the ${title} sheet on Start`} />
    </div>
  {/if}
</div>

<style>
  .pkb {
    position: fixed;
    inset: 0;
    z-index: 55;
    background: color-mix(in oklch, #000 34%, transparent);
    animation: fadein 0.25s var(--ease) both;
  }
  .peek {
    position: fixed;
    z-index: 56;
    left: calc(var(--nav-w) + (100vw - var(--nav-w)) / 2);
    translate: -50% 0;
    width: min(440px, calc(100vw - var(--nav-w) - 2 * var(--s5)));
    max-height: calc(100vh - 32px);
    display: flex;
    flex-direction: column;
    padding: var(--s5);
    border-radius: var(--r-screen);
    background: var(--surface);
    box-shadow: var(--shadow-lg);
    outline: 0;
    animation: sheetin 0.32s var(--ease) both;
  }
  .peek.wide {
    width: min(760px, calc(100vw - var(--nav-w) - 2 * var(--s5)));
  }
  .pkh {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: var(--s4);
    flex: none;
  }
  .t {
    display: flex;
    align-items: center;
    gap: 12px;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .t h2 {
    font: inherit;
    letter-spacing: inherit;
  }
  .r {
    display: flex;
    align-items: center;
    gap: var(--s3);
  }
  .r .lk {
    font-size: var(--t-sm);
    white-space: nowrap;
  }
  .x {
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--ink);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .x:hover {
    background: var(--ink);
    color: var(--bg-page);
  }
  .pks {
    flex: 1 1 auto;
    min-height: 0;
    overflow: auto;
    overscroll-behavior: contain;
    /* The gap under the title belongs to it: what rises at the top is not cut off. */
    margin: calc(var(--s4) * -1) calc(var(--s5) * -1) 0;
    padding: var(--s4) var(--s5) 0;
    display: grid;
    gap: 12px;
    align-content: start;
  }
  .tkp {
    flex: none;
    margin-top: var(--s4);
  }

  /* What every sheet's body is built from: the big number, the line of facts. */
  .pks :global(.hero b) {
    display: block;
    font-size: var(--t-num);
    font-weight: 600;
    line-height: 1.05;
    letter-spacing: var(--tr-t);
    font-variant-numeric: tabular-nums;
  }
  .pks :global(.hero span) {
    display: block;
    color: var(--mute);
    font-size: var(--t-cap);
    margin-top: 4px;
    line-height: 1.35;
  }
  .pks :global(.wf) {
    display: flex;
    flex-wrap: wrap;
    gap: 6px var(--s4);
    align-items: flex-end;
    padding-top: var(--s3);
    border-top: 1px solid var(--hl);
  }
  .pks :global(.wf .st span) {
    display: block;
    font-size: var(--t-micro);
    color: var(--mute);
    line-height: 1.35;
  }
  .pks :global(.wf .st b) {
    display: block;
    font-size: var(--t-cap);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .pks :global(.wf .st.bad b) {
    color: var(--warn-ink);
  }
  .pks :global(.wf .st.warn b) {
    color: var(--warn-ink);
  }
  .pks :global(.wf > .lk) {
    margin-left: auto;
    font-size: var(--t-cap);
  }

  /* What stands out, a row each, with what to do about it. */
  .pks :global(.att) {
    display: grid;
    gap: 6px;
  }
  .pks :global(.att > div) {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    background: var(--bg-page);
    border-radius: var(--r-md);
    padding: 8px;
    font-size: var(--t-cap);
    line-height: 1.2;
  }
  .pks :global(.att small) {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    color: var(--mute);
    font-size: var(--t-micro);
    margin-top: 2px;
  }
  .pks :global(.att .ai) {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--surface);
    color: var(--mute);
  }
  .pks :global(.att .ai.bad) {
    color: var(--warn-ink);
  }
  .pks :global(.lk2) {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: var(--link);
    font-weight: 500;
    cursor: pointer;
  }
  .pks :global(.cap2) {
    display: block;
    font-size: var(--t-micro);
    color: var(--mute);
  }

  @media (max-width: 720px) {
    .peek,
    .peek.wide {
      top: auto !important;
      bottom: var(--s2);
      left: var(--s2);
      right: var(--s2);
      translate: none;
      width: auto;
      max-height: 86vh;
    }
  }
</style>
