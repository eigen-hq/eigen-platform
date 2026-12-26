<script lang="ts">
  // A tile (E-552): a title, one statement, one picture. The whole tile is a
  // button that opens the detail one click deeper. warn means the agent is
  // working on it (its gradient as the frame), bad that it needs someone.
  import type { Snippet } from "svelte";
  import { theme } from "@cell/ui/theme";
  import Icon from "@cell/ui/Icon.svelte";
  import { holds } from "@cell/ui/holds";
  import Num from "./Num.svelte";
  import type { IconName } from "@cell/ui/icons";

  let {
    title,
    icon,
    hero,
    unit,
    sentence = false,
    caption,
    tone,
    state: look,
    flag,
    kind = "",
    wide = false,
    index = 0,
    hold = "",
    onopen,
    visual,
    corner,
  }: {
    title: string;
    icon: IconName;
    hero: string;
    unit?: string;
    /** The statement is a sentence, not a number. */
    sentence?: boolean;
    caption: string;
    tone?: "bad" | "agent";
    state?: "warn" | "bad";
    /** What the flag in the corner says (the agent works, it needs you). */
    flag?: string;
    kind?: "" | "apps" | "door";
    /** Takes two columns, so that its row has no hole. */
    wide?: boolean;
    index?: number;
    /** Notes its height under this name, for TileWait. */
    hold?: string;
    onopen: () => void;
    visual?: Snippet;
    corner?: Snippet;
  } = $props();

  let el = $state<HTMLElement>();
  // Light under the pointer: where in the tile, and the color by where on the page.
  function light(e: PointerEvent) {
    if (e.pointerType === "touch" || theme.level === 0 || !el) return;
    const r = el.getBoundingClientRect(), g = el.parentElement!.getBoundingClientRect();
    const c = theme.cool((e.clientX - g.left) / (g.width || 1));
    el.style.setProperty("--mx", `${Math.round(e.clientX - r.left)}px`);
    el.style.setProperty("--my", `${Math.round(e.clientY - r.top)}px`);
    el.style.setProperty("--gp", c.soft);
    el.style.setProperty("--gps", c.sharp);
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions (its title is the button) -->
<div
  bind:this={el}
  class="cw {kind} {look ?? ''}"
  class:wide
  style:--i={index}
  onclick={onopen}
  onpointermove={light}
  {@attach hold ? holds(hold, true) : undefined}
>
  <div class="ch">
    <h2><button type="button" class="ct open" aria-label="{title}: {hero}{unit ? ` ${unit}` : ''}, {caption}. Open the details"><Icon name={icon} /><span>{title}</span></button></h2>
    <span class="rt">
      {#if flag}<span class="flag {look}"><i></i><span class:vh={kind !== "apps"}>{flag}</span></span>{/if}
      {@render corner?.()}
      {#if !flag && !corner}<span class="go"><Icon name="go" size={14} /></span>{/if}
    </span>
  </div>
  <!-- The title says it, once is enough to hear. -->
  <div class="cb" aria-hidden="true">
    <div class={sentence ? "chs" : "chero"}>{#if sentence}{hero}{:else}<Num text={hero} />{/if}{#if unit}<i>{unit}</i>{/if}</div>
    <div class="ccap {tone ?? ''}" class:agentv={tone === "agent"}>{caption}</div>
  </div>
  {#if visual}<div class="cv">{@render visual()}</div>{/if}
</div>

<style>
  .cw {
    position: relative;
    isolation: isolate;
    display: flex;
    flex-direction: column;
    min-width: 0;
    padding: var(--s5);
    border-radius: var(--r-lg);
    background: var(--surface);
    cursor: pointer;
    --vk: var(--vrest, 0%);
    --c2: color-mix(in oklch, var(--g1) 67%, var(--g2));
    --c3: color-mix(in oklch, var(--g1) 33%, var(--g2));
    --vz1: color-mix(in oklab, var(--g1) var(--vk), var(--viz));
    --vz2: color-mix(in oklab, var(--c2) var(--vk), var(--viz));
    --vz3: color-mix(in oklab, var(--c3) var(--vk), var(--viz));
    --vz4: color-mix(in oklab, var(--g2) var(--vk), var(--viz));
    --vizg: linear-gradient(90deg, var(--vz1), var(--vz2), var(--vz3), var(--vz4));
    transition: background var(--d2) var(--ease), box-shadow var(--d2) var(--ease), transform var(--d2) var(--ease), --vk 0.6s var(--ease);
    animation: rise 0.5s var(--ease) both;
    animation-delay: calc(var(--i, 0) * 35ms);
  }
  .cw:hover {
    background: color-mix(in oklch, var(--ink) 4%, var(--surface));
  }
  .cw:hover,
  .cw:has(.open:focus-visible) {
    --vk: var(--vhov, 0%);
  }
  h2 {
    display: flex;
    min-width: 0;
    font: inherit;
  }
  .open {
    border: 0;
    padding: 0;
    background: none;
    font-family: inherit;
    cursor: inherit;
    outline: 0;
  }
  .cw:has(.open:focus-visible) {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .cw:active {
    transform: scale(0.992);
  }
  /* Lively: tiles are a shade on the sheet, so the light shines through. */
  :global(:root[data-lv]) .cw {
    background: var(--shade);
  }
  :global(:root[data-lv]) .cw:hover {
    background: var(--shade-l);
  }
  :global(:root[data-lv]) .cw::before {
    content: "";
    position: absolute;
    inset: 0;
    z-index: -1;
    border-radius: inherit;
    pointer-events: none;
    opacity: 0;
    transition: opacity 0.5s var(--ease);
    background: radial-gradient(540px circle at var(--mx, 50%) var(--my, 50%), color-mix(in oklch, var(--gp, var(--a2)) var(--plw, 0%), transparent), transparent 72%);
  }
  :global(:root[data-lv]) .cw:hover::before {
    opacity: 1;
  }
  :global(:root[data-lv]) .cw:hover:not(:has(.open:focus-visible)) {
    box-shadow: 0 22px 44px -30px color-mix(in oklch, var(--gps, var(--g2)) calc(var(--plw, 0%) * 1.5), transparent);
  }
  .cw.bad,
  :global(:root[data-lv]) .cw.bad:hover:not(:has(.open:focus-visible)) {
    box-shadow: inset 0 0 0 1.5px var(--bad), 0 20px 40px -28px color-mix(in oklch, var(--bad) 70%, transparent);
  }
  /* The agent works on it: its gradient is the frame, and turns slowly. */
  .cw.warn {
    border: 1.5px solid transparent;
    padding: calc(var(--s5) - 1.5px);
    background: linear-gradient(var(--surface), var(--surface)) padding-box, var(--grad) border-box;
  }
  :global(:root[data-lv]) .cw.warn {
    background: var(--gradsoft2) padding-box, linear-gradient(var(--surface), var(--surface)) padding-box, conic-gradient(from var(--ang) in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
    animation: rise 0.5s var(--ease) both, ang 16s linear infinite;
    animation-delay: calc(var(--i, 0) * 35ms), 0s;
    animation-play-state: running, var(--gplay, running);
    box-shadow: -22px -12px 44px -30px color-mix(in oklch, var(--g1) var(--glw), transparent), 22px -12px 44px -30px color-mix(in oklch, var(--g2) var(--glw), transparent),
      22px 16px 44px -30px color-mix(in oklch, var(--g3) var(--glw), transparent), -22px 16px 44px -30px color-mix(in oklch, var(--g4) var(--glw), transparent);
  }
  .ch {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    height: 20px;
    flex: none;
  }
  .ct {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--t2);
    text-align: left;
  }
  .ct span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .rt {
    display: flex;
    align-items: center;
    gap: 12px;
    flex: none;
  }
  .go {
    display: grid;
    color: var(--mute);
    opacity: 0;
    transform: translate(-4px, 4px);
    transition: opacity var(--d2) var(--ease), transform var(--d2) var(--ease);
  }
  .cw:hover .go,
  .cw:has(.open:focus-visible) .go {
    opacity: 1;
    transform: none;
  }
  .flag {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-cap);
    font-weight: 600;
    white-space: nowrap;
  }
  .flag i {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--bad);
    animation: pulse var(--pulse) ease-in-out infinite;
  }
  .flag.bad {
    color: var(--bad);
  }
  .flag.warn i {
    background: var(--grad);
  }
  .flag.warn span {
    background: var(--grad-ink);
    background-size: 200% 100%;
    -webkit-background-clip: text;
    background-clip: text;
    color: transparent;
    animation: shim var(--gspd, 7s) linear infinite;
    animation-play-state: var(--gplay, running);
  }
  .cb {
    margin-top: var(--s4);
  }
  .chero {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    column-gap: 0.2em;
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-d);
    line-height: 1.05;
    overflow-wrap: anywhere;
  }
  .chero i {
    font-style: normal;
    font-size: 0.5em;
    font-weight: 500;
    letter-spacing: var(--tr-s);
    color: var(--mute);
    white-space: nowrap;
  }
  .chs {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.2;
    text-wrap: balance;
    word-spacing: 0.05em;
  }
  .ccap {
    margin-top: 6px;
    font-size: var(--t-sm);
    line-height: 1.35;
    color: var(--mute);
  }
  .ccap.bad {
    color: var(--bad);
    font-weight: 500;
  }
  .cv {
    margin-top: auto;
    padding-top: var(--s4);
    display: flex;
    align-items: flex-end;
    min-height: calc(48px + var(--s4));
  }

  /* The apps tile: the icons are the picture. */
  .cw.apps {
    grid-column: span 2;
    grid-row: span 2;
  }
  @container sheet (min-width: 1002px) {
    .cw.wide {
      grid-column: span 2;
    }
  }
  /* A door to another view: words left, a quiet miniature right. */
  .cw.door {
    grid-column: span 2;
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.35fr);
    grid-template-rows: auto minmax(0, 1fr);
    column-gap: var(--s4);
  }
  .door .ch,
  .door .cb {
    grid-column: 1;
  }
  .door .rt {
    display: none;
  }
  .door .cv {
    grid-column: 2;
    grid-row: 1 / 3;
    margin: 0;
    padding: 0;
    min-height: 0;
    align-self: stretch;
    overflow: hidden;
    border-radius: var(--r-md);
  }
  @container sheet (max-width: 1001px) and (min-width: 752px) {
    .cw.door:last-child {
      grid-column: span 1;
      display: flex;
    }
    .cw.door:last-child .cv {
      margin-top: auto;
      height: 64px;
      flex: none;
    }
  }
  @container sheet (max-width: 751px) and (min-width: 612px) {
    .cw.apps {
      grid-row: auto;
    }
    .cw.door {
      grid-column: span 1;
      display: flex;
    }
    .cw.door .cv {
      margin-top: auto;
      height: 64px;
      flex: none;
    }
  }
  /* Narrow: one column, statement left, picture right. */
  @container sheet (max-width: 611px) {
    .cw,
    .cw.apps,
    .cw.door {
      grid-column: auto;
      grid-row: auto;
    }
    .cw:not(.apps) {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      grid-template-rows: auto auto;
      column-gap: var(--s4);
    }
    .cw:not(.apps) .ch {
      grid-column: 1 / -1;
    }
    .cw:not(.apps) .cb {
      grid-column: 1;
      grid-row: 2;
    }
    .cw:not(.apps) .cv {
      grid-column: 2;
      grid-row: 2;
      width: 124px;
      height: auto;
      margin: 0;
      padding: 0;
      min-height: 0;
      align-self: end;
      justify-content: flex-end;
    }
    .door .cv {
      height: 64px !important;
    }
    .door .rt {
      display: flex;
    }
    .chs {
      font-size: var(--t-lead);
    }
  }
</style>
