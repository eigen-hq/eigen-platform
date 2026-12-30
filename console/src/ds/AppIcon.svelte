<script lang="ts" module>
  export type AppState = "" | "upd" | "work" | "need" | "ask" | "sleep" | "new";
  export const STATE_LABEL: Record<Exclude<AppState, "">, string> = { upd: "Updating", work: "The agent is repairing it", need: "Action required", ask: "Waits for you", sleep: "Paused", new: "Being set up" };
</script>

<script lang="ts">
  // An app's tile with its state in the corner. Without a badge it says
  // nothing: whether the app runs is not for a tile to say (story D5).
  import { mark as known, type Mark } from "../lib/logos";
  import AppIcon from "@cell/ui/AppIcon.svelte";
  import { letters } from "../lib/appcolor";
  import { hueOf } from "../lib/appcolor.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";

  let { title, mark, state, size = 56, face = false }: { title: string; mark?: Mark; state?: AppState; size?: number; /** Someone's own assistant: its face instead of a logo. */ face?: boolean } = $props();
  // Where only the app's short name was at hand, its title may still be known.
  const logo = $derived(mark ?? known([title]));
  // The initials of Signatures (Documenso) are S and D.
  const words = $derived(letters(title));
</script>

{#if face}<span class="face" role="img" aria-label={title} {title} style:--s="{size}px"><Mascot mood="neutral" size={Math.round(size * 0.68)} /></span>
{:else}<AppIcon title={words} mark={logo} {size} tip={state ? `${title} · ${STATE_LABEL[state]}` : title} class="st-{state || 'ok'} {logo ? '' : `app-${hueOf(title)}`}">
  {#if state === "work"}<span class="pk"><Mascot mood="think" size={18} /></span>{/if}
  {#if state === "need" || state === "ask"}<span class="bang" class:ask={state === "ask"} aria-hidden="true" data-i="!"></span>{/if}
  {#if state === "sleep"}<span class="zz" aria-hidden="true" data-i="zz"></span>{/if}
</AppIcon>{/if}

<style>
  .face {
    display: grid;
    place-items: center;
    width: var(--s);
    height: var(--s);
    border-radius: calc(var(--s) * 0.25);
    background: var(--tint2);
  }
  /* Our own mark is black, and a black tile is lost on a dark page. */
  :global(:root:not([data-tone="paper"]) [data-icon].own) {
    --c: #29292c !important;
  }
  :global([data-icon].st-work) {
    filter: saturate(0.25);
    opacity: 0.7;
  }
  :global([data-icon].st-sleep) {
    filter: grayscale(1);
    opacity: 0.45;
  }
  /* Not there yet: the logo waits behind a veil, and light runs across it. */
  :global([data-icon].st-new)::before {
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
  :global([data-icon].st-upd)::after {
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
  .bang.ask {
    background: var(--ink);
    color: var(--surface);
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
