<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  export type Lens = {
    key: string;
    label: string;
    /** What it says now, in two or three words. */
    value: string;
    tone: "ok" | "warn" | "bad" | "agent" | "idle";
    /** What is looked at: sheets of paper, envelopes, parcels, or the apps themselves. */
    draw: "files" | "mail" | "parcels" | "apps";
    apps?: { name: string; title: string; mark?: Mark; tone?: "bad" | "agent" | "" }[];
  };
</script>

<script lang="ts">
  // What is being watched, through one lens each (E-577, E-587): the files,
  // the mail, the packages and the apps that run. Light runs around a lens
  // that watches; one that leaves a gap is open there, and one that watches
  // nothing is still.
  import AppIcon from "../AppIcon.svelte";
  import Strands from "./Strands.svelte";
  import type { Strand } from "./strings";
  import { hue } from "./Wires.svelte";

  let { items, low = false, onpick, onpoint }: { items: Lens[]; /** One line under something that matters more. */ low?: boolean; onpick: (key: string) => void; /** The pointer or the keyboard is on it, or left. */ onpoint?: (key: string) => void } = $props();

  // The rim, in units of its canvas: that is a little larger than the lens, so it has room to swing.
  const SIZE = 248, C = SIZE / 2, R = 94;
  const rim = (l: Lens, i: number): Strand[] => {
    const open = l.tone === "warn" || l.tone === "agent", from = open ? 0.12 : 0, to = open ? 0.88 : 0.9999;
    const p = (k: number) => `${(C + R * Math.sin(k * 2 * Math.PI)).toFixed(2)} ${(C - R * Math.cos(k * 2 * Math.PI)).toFixed(2)}`;
    const color = l.tone === "bad" ? "var(--bad)" : open ? "var(--warn)" : hue(i / Math.max(1, items.length - 1));
    return [{ id: "rim", d: `M${p(from)}A${R} ${R} 0 0 1 ${p(0.5)}A${R} ${R} 0 0 1 ${p(to)}`, color, dashed: l.tone === "idle", look: l.tone === "idle" ? undefined : "lit", flow: l.tone === "idle" ? 0 : l.tone === "agent" ? 1 : 0.5 }];
  };
</script>

<div class="lens" class:row={low}>
  {#each items as l, i (l.key)}
    <button type="button" class={l.tone} style:--j={i} onclick={() => onpick(l.key)} onpointerenter={() => onpoint?.(l.key)} onpointerleave={() => onpoint?.("")} onfocus={() => onpoint?.(l.key)} onblur={() => onpoint?.("")}>
      <span class="eye">
        <svg viewBox="0 0 200 200" aria-hidden="true">
          <circle class="bg" cx="100" cy="100" r="94" />
          {#if l.draw === "files"}
            {#each [-13, 11, 0] as deg, k (deg)}
              <g class="sheet" transform="rotate({deg} 100 170)"><path d="M70 52h40l20 20v66a6 6 0 0 1-6 6H76a6 6 0 0 1-6-6V58a6 6 0 0 1 6-6z" />{#if k === 2 && !l.apps?.length}<path class="ln" d="M82 92h36M82 106h36M82 120h22" />{/if}</g>
            {/each}
          {:else if l.draw === "mail"}
            {#each [-9, 8, 0] as deg (deg)}<g class="sheet" transform="rotate({deg} 100 180)"><rect x="52" y="66" width="96" height="68" rx="8" /><path class="ln" d="M56 72l44 34 44-34" /></g>{/each}
          {:else if l.draw === "parcels"}
            {#each [-11, 10, 0] as deg (deg)}<g class="sheet" transform="rotate({deg} 100 176)"><path d="M62 78l12-20h52l12 20v56a6 6 0 0 1-6 6H68a6 6 0 0 1-6-6z" /><path class="ln" d="M64 78h72M100 60v18" /></g>{/each}
          {/if}
          <path class="beam" d="M6 100H194" />
        </svg>
        <span class="rim"><Strands strands={rim(l, i)} width={SIZE} reach={90} /></span>
        {#if (l.draw === "files" || l.draw === "parcels") && l.apps?.length}<span class="mid" class:low={l.draw === "parcels"}>{#each l.apps.slice(0, 1) as a (a.name)}<AppIcon title={a.title} mark={a.mark} size={34} />{/each}</span>
        {:else if l.draw === "apps"}<span class="many">{#each (l.apps ?? []).slice(0, 9) as a (a.name)}<span class={a.tone}><AppIcon title={a.title} mark={a.mark} size={26} /></span>{/each}</span>{/if}
      </span>
      <b>{l.label}</b>
      <small><i></i>{l.value}</small>
    </button>
  {/each}
</div>

<style>
  .lens {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--s5) var(--s4);
  }
  button {
    --c: var(--ink);
    display: grid;
    justify-items: center;
    gap: 2px;
    min-width: 0;
    padding: 4px;
    border: 0;
    border-radius: var(--r-lg);
    background: none;
    font: inherit;
    color: inherit;
    text-align: center;
    cursor: pointer;
  }
  .warn {
    --c: var(--warn);
  }
  .bad {
    --c: var(--bad);
  }
  .idle {
    --c: var(--hl3);
  }
  .agent {
    --c: var(--warn);
  }
  .eye {
    position: relative;
    display: grid;
    place-items: center;
    width: min(100%, 176px);
    aspect-ratio: 1;
    margin-bottom: 10px;
    transition: transform var(--d2) var(--ease);
  }
  button:hover .eye,
  button:focus-visible .eye {
    transform: scale(1.04);
  }
  svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    overflow: visible;
    fill: none;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .bg {
    fill: var(--bg-page);
  }
  .rim {
    position: absolute;
    inset: -12%;
    border-radius: 50%;
    pointer-events: none;
  }
  .sheet {
    fill: color-mix(in oklch, var(--ink) 20%, var(--bg-page));
    stroke: var(--bg-page);
    stroke-width: 3;
  }
  .ln {
    fill: none;
    stroke: color-mix(in oklch, var(--ink) 55%, transparent);
    stroke-width: 2.5;
  }
  .beam {
    stroke: var(--c);
    stroke-width: 2;
    opacity: 0;
  }
  .mid {
    position: relative;
    margin-top: 4px;
  }
  .low {
    margin-top: 20px;
  }
  .many {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 7px;
    width: 94px;
  }
  .many > span {
    display: grid;
    border-radius: 8px;
  }
  .many > .bad {
    box-shadow: 0 0 0 2px var(--bg-page), 0 0 0 3.5px var(--bad), 0 0 14px var(--bad);
  }
  .many > .agent {
    box-shadow: 0 0 0 2px var(--bg-page), 0 0 0 3.5px var(--warn), 0 0 14px var(--warn);
  }
  b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  small {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  small i {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--c);
  }
  .ok small i {
    background: var(--ok);
  }
  .row {
    gap: var(--s2);
  }
  .row button {
    grid-template-columns: 56px minmax(0, 1fr);
    grid-template-rows: auto auto;
    column-gap: 12px;
    row-gap: 0;
    justify-items: start;
    align-content: start;
    padding: 6px;
    text-align: left;
  }
  .row .eye {
    grid-row: 1 / 3;
    width: 56px;
    margin: 0;
  }
  .row .eye > .mid {
    scale: 0.42;
    margin: 0;
  }
  .row .many {
    position: absolute;
    inset: 0;
    margin: auto;
    width: 30px;
    height: 30px;
    gap: 2px;
    overflow: hidden;
  }
  .row .many > span {
    zoom: 0.54;
    box-shadow: none;
  }
  .row .many > :nth-child(n + 5) {
    display: none;
  }
  .row b {
    align-self: end;
    font-size: var(--t-sm);
  }
  .row small {
    align-self: start;
    align-items: baseline;
    font-size: var(--t-cap);
    line-height: 1.35;
  }
  @media (prefers-reduced-motion: no-preference) {
    button {
      animation: pop 0.5s calc(var(--j) * 90ms) var(--ease) backwards;
    }
    /* It looks once when the page opens, and again when you do. */
    .beam {
      animation: look 1.4s calc(0.3s + var(--j) * 160ms) var(--ease) 1;
    }
    button:hover .beam {
      animation: look2 1.4s var(--ease) 1;
    }
    .idle .beam {
      animation: none;
    }
    @keyframes look {
      0% {
        opacity: 0;
        transform: translateY(-70px) scaleX(0.7);
      }
      50% {
        opacity: 0.9;
      }
      100% {
        opacity: 0;
        transform: translateY(70px) scaleX(0.7);
      }
    }
    @keyframes look2 {
      0% {
        opacity: 0;
        transform: translateY(-70px) scaleX(0.7);
      }
      50% {
        opacity: 0.9;
      }
      100% {
        opacity: 0;
        transform: translateY(70px) scaleX(0.7);
      }
    }
  }
  .beam {
    transform-origin: 100px 100px;
  }
  @container sec (max-width: 760px) {
    .row {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 750px) {
    .lens {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .eye {
      width: min(100%, 140px);
    }
  }
</style>
