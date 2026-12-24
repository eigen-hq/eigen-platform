<script lang="ts" module>
  export type AppState = "" | "upd" | "work" | "need" | "sleep" | "new";
  export const STATE_LABEL: Record<AppState, string> = { "": "Running", upd: "Updating", work: "The agent is repairing it", need: "Needs you", sleep: "Paused", new: "Being set up" };
</script>

<script lang="ts">
  // An app as people know it from their phone: its logo on its brand color.
  // A badge says the state; no badge means all is well.
  import type { Mark } from "../lib/logos";
  import Mascot from "@cell/ui/Mascot.svelte";

  let { title, mark, state = "", size = 56 }: { title: string; mark?: Mark; state?: AppState; size?: number } = $props();
  const initials = $derived(title.split(/\s+/).map((w) => w[0]).join("").slice(0, 2).toUpperCase());
  const hex = $derived(mark && "hex" in mark ? `#${mark.hex}` : undefined);
</script>

<span data-icon class="tile st-{state || 'ok'}" class:img={mark && "url" in mark} style:--ts="{size}px" style:--c={hex ? `color-mix(in oklch, ${hex} calc(var(--appsat, 1) * 100%), var(--app-mono))` : "var(--app-mono)"} title="{title} · {STATE_LABEL[state]}">
  {#if mark && "path" in mark}
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d={mark.path} /></svg>
  {:else if mark && "url" in mark}
    <img src={mark.url} alt="" />
  {:else}
    <b aria-hidden="true" data-i={initials}></b>
  {/if}
  {#if state === "work"}<span class="pk"><Mascot mood="think" size={18} /></span>{/if}
  {#if state === "need"}<span class="bang" aria-hidden="true" data-i="!"></span>{/if}
  {#if state === "sleep"}<span class="zz" aria-hidden="true" data-i="zz"></span>{/if}
</span>

<style>
  .tile {
    position: relative;
    flex: none;
    width: var(--ts);
    height: var(--ts);
    border-radius: calc(var(--ts) * 0.225);
    background: var(--c);
    display: grid;
    place-items: center;
    color: var(--white);
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.14), 0 0 0 0.5px rgba(0, 0, 0, 0.08);
    transition: transform var(--d2) var(--ease), filter var(--d2) var(--ease), box-shadow var(--d2) var(--ease);
  }
  :global(:root[data-lv]) .tile {
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.14), 0 0 0 0.5px rgba(0, 0, 0, 0.08), 0 12px 18px -12px color-mix(in oklch, var(--c) var(--icw, 70%), transparent);
  }
  .tile.img {
    background: var(--white);
  }
  svg {
    width: 50%;
    height: 50%;
    fill: var(--white);
  }
  img {
    width: 62%;
    height: 62%;
    object-fit: contain;
  }
  b {
    font-size: calc(var(--ts) * 0.34);
    font-weight: 700;
    letter-spacing: 0;
  }
  .st-work {
    filter: saturate(0.25);
    opacity: 0.7;
  }
  .st-sleep {
    filter: grayscale(1);
    opacity: 0.45;
  }
  /* Not there yet: the logo waits behind a veil, and light runs across it. */
  .st-new::before {
    content: "";
    position: absolute;
    z-index: 1;
    inset: -0.5px;
    border-radius: inherit;
    background: color-mix(in oklch, var(--bg-page) 54%, transparent);
    mask: linear-gradient(115deg, #000 34%, rgb(0 0 0 / 0.3) 50%, #000 66%) 100% 0 / 300% 100%;
    animation: veil 2.6s ease-in-out infinite;
  }
  @keyframes veil {
    from {
      mask-position: 100% 0;
    }
    70%,
    to {
      mask-position: 0 0;
    }
  }
  .st-upd::after {
    content: "";
    position: absolute;
    right: -5px;
    top: -5px;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    border: 1.5px solid var(--line);
    border-top-color: var(--ink);
    background: var(--bg-page);
    box-shadow: 0 0 0 2px var(--bg-page);
    animation: spin 0.9s linear infinite;
  }
  .pk {
    position: absolute;
    right: -10px;
    top: -10px;
    width: 26px;
    height: 26px;
    padding: 2px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    box-shadow: var(--shadow-sm);
  }
  :global(:root[data-agent="all"]) .pk {
    border: 2px solid transparent;
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, conic-gradient(from 200deg in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
  }
  .bang {
    position: absolute;
    right: -7px;
    top: -7px;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bad);
    color: var(--white);
    font-size: var(--t-cap);
    font-weight: 700;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .zz {
    position: absolute;
    right: -6px;
    top: -10px;
    font-size: var(--t-micro);
    font-weight: 700;
    color: var(--mute);
  }
</style>
