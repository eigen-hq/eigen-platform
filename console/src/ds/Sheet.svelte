<script lang="ts">
  // The detail one click deeper (E-552): a sheet over the page with the full
  // story of a tile, a way to the area's page, and a line to ask the agent
  // about exactly this.
  import { setContext, type Snippet } from "svelte";
  import { ask } from "../shell/ask.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { dialog } from "@cell/ui/keyboard";
  import { more } from "./more";
  import { backCloses } from "./back";
  import { INSIDE, phone } from "./phone.svelte";
  import { pull } from "./pull";
  import Fence from "./page/Fence.svelte";

  let {
    title,
    icon,
    lead,
    page,
    wide = false,
    mid = false,
    still = false,
    asks = true,
    about,
    onclose,
    children,
  }: {
    title: string;
    icon: IconName;
    /** Instead of the icon: a face, a tile, a mascot. */
    lead?: Snippet;
    page?: string;
    wide?: boolean;
    /** Between the narrow and the wide sheet: one person, one request. */
    mid?: boolean;
    /** What is in it grows while one types: a phone gives it all its height at once, so the line one types in stays. */
    still?: boolean;
    /** Its own ask box; a sheet that is a conversation has one already. */
    asks?: boolean;
    /** What a question here is about, when the title does not name it for the agent. */
    about?: string;
    onclose: () => void;
    children: Snippet;
  } = $props();
  setContext(INSIDE, true);
  let q = $state("");
  // A sheet may open another: Escape closes the one on top.
  let self = $state<HTMLElement>();
  const onTop = () => [...document.querySelectorAll("[data-sheet]")].at(-1) === self;

  $effect(() => backCloses(() => onclose()));

  function send() {
    if (!q.trim()) return;
    ask.open(q.trim(), about ?? title, true);
    onclose();
  }
</script>

{#snippet there()}{#if page}<a class="lk" href={page} onclick={onclose}>{page.startsWith("/guide") ? "In the guide" : "Open page"} ›</a>{/if}{/snippet}

<svelte:window onkeydown={(e) => e.key === "Escape" && onTop() && onclose()} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="back" onclick={onclose}></div>
<div bind:this={self} data-sheet class="sheet" class:wide class:mid class:still role="dialog" aria-label={title} tabindex="-1" use:dialog>
  <div class="hd" {@attach pull(() => self, () => onclose())}>
    <span class="t">{#if lead}{@render lead()}{:else}<Icon name={icon} size={18} />{/if}<h2>{title}</h2></span>
    <span class="r">
      {#if !phone.current}{@render there()}{/if}
      {#if phone.current && ask.can && asks}<button type="button" class="x" aria-label="Ask the agent about {title}" onclick={() => ask.after(onclose, "", about ?? title)}><Mascot mood="neutral" size={24} /></button>{/if}
      <button class="x" aria-label="Close" onclick={onclose}><Icon name="x" size={14} /></button>
    </span>
  </div>
  <!-- On a phone the title needs the room: where else to read stands at the end. -->
  <div class="body" use:more={"y"}><Fence>{@render children()}</Fence>{#if page && phone.current}<p class="end">{@render there()}</p>{/if}</div>
  {#if ask.can && asks && !phone.current}<form class="ask" onsubmit={(e) => (e.preventDefault(), send())}>
    <Mascot mood={q ? "listen" : "neutral"} size={28} ring />
    <input bind:value={q} type="text" autocomplete="off" enterkeyhint="send" placeholder="Ask about this …" aria-label="Ask the agent about {title}" />
    <button class="send" aria-label="Send" disabled={!q.trim()}><Icon name="up" /></button>
  </form>{/if}
</div>

<style>
  .back {
    position: fixed;
    inset: 0;
    z-index: 55;
    background: color-mix(in oklch, #000 34%, transparent);
    animation: fadein 0.25s var(--ease) both;
    touch-action: none;
  }
  .sheet {
    position: fixed;
    z-index: 56;
    top: 64px;
    left: calc(var(--nav-w) + (100vw - var(--nav-w)) / 2);
    translate: -50% 0;
    width: min(440px, calc(100vw - var(--nav-w) - 2 * var(--s5)));
    max-height: calc(100dvh - 96px);
    display: flex;
    flex-direction: column;
    padding: var(--s5);
    border-radius: var(--r-screen);
    background: var(--surface);
    box-shadow: var(--shadow-lg);
    outline: 0;
    animation: sheetin 0.32s var(--ease) both;
  }
  .sheet.wide {
    width: min(760px, calc(100vw - var(--nav-w) - 2 * var(--s5)));
  }
  .sheet.mid {
    width: min(520px, calc(100vw - var(--nav-w) - 2 * var(--s5)));
  }
  .hd {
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
  h2 {
    font: inherit;
  }
  .r {
    display: flex;
    align-items: center;
    gap: var(--s3);
  }
  .end {
    margin: var(--s4) 0 0;
  }
  .end .lk {
    display: inline-block;
    padding: 6px 0;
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
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .x:hover {
    background: var(--ink);
    color: var(--bg-page);
  }
  .body {
    flex: 1 1 auto;
    min-height: 0;
    overflow: auto;
    overscroll-behavior: contain;
    margin: 0 calc(var(--s5) * -1);
    padding: 0 var(--s5);
  }
  .ask {
    flex: none;
    margin-top: var(--s4);
    display: flex;
    align-items: center;
    gap: 2px;
    height: var(--h-l);
    padding: 0 4px 0 6px;
    border-radius: var(--r-pill);
    border: 1.5px solid transparent;
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, linear-gradient(var(--edge), var(--edge)) border-box;
  }
  .ask:focus-within {
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, var(--grad) border-box;
  }
  .ask input {
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 0 8px;
    border: 0;
    outline: 0;
    background: transparent;
    text-overflow: ellipsis;
  }
  .ask input::placeholder {
    color: var(--mute);
    opacity: 1;
  }
  .send {
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
  }
  /* On a phone it comes up from the bottom over the whole width, and a pull at its head lets it go. */
  @media (max-width: 720px) {
    .sheet,
    .sheet.wide,
    .sheet.mid {
      top: auto;
      bottom: 0;
      left: 0;
      right: 0;
      translate: none;
      width: auto;
      min-height: 40dvh;
      max-height: calc(100dvh - 40px - env(safe-area-inset-top));
      padding: 0 var(--s4) max(var(--s4), env(safe-area-inset-bottom));
      border-radius: var(--r-screen) var(--r-screen) 0 0;
      background: var(--bg-page);
    }
    .sheet.still {
      height: calc(100dvh - 40px - env(safe-area-inset-top));
    }
    .hd {
      position: relative;
      margin: 0 calc(-1 * var(--s4));
      padding: 22px var(--s4) var(--s3);
      touch-action: none;
    }
    .hd::before {
      content: "";
      position: absolute;
      top: 8px;
      left: calc(50% - 18px);
      width: 36px;
      height: 5px;
      border-radius: var(--r-pill);
      background: var(--line);
    }
    .t {
      min-width: 0;
      font-size: var(--t-title);
      letter-spacing: var(--tr-t);
      line-height: 1.2;
    }
    .t > :global(svg) {
      display: none;
    }
    .r {
      gap: 8px;
    }
    .x {
      width: 40px;
      height: 40px;
      background: var(--surface);
    }
    .body {
      margin: 0 calc(var(--s4) * -1);
      padding: 0 var(--s4) var(--s4);
    }
  }
</style>
