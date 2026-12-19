<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  import type { IconName } from "../icons";
  /** Something to recognize by its logo or sign, with a name and a few words. */
  export type Tile = { id: string; label: string; /** Its full name, where the label is short. */ full?: string; sub?: string; /** Without a sign it is an app: its logo, else its first letter. */ icon?: IconName; mark?: Mark; warn?: boolean; badge?: string; /** So many of so many people use it: a light for each around it. */ people?: [on: number, of: number] };
</script>

<script lang="ts">
  // Things as their logos with a name under each (E-577), instead of rows:
  // outside places, ways out, devices. Amber rings what wants a look.
  import { theme } from "../../lib/theme/theme.svelte";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "../Icon.svelte";

  // Up to so many find room around a sign; with more, a light stands for several.
  const ROOM = 24;
  const around = ([on, of]: [number, number]) => {
    const n = Math.min(ROOM, of);
    return Array.from({ length: n }, (_, i) => ({ x: 28 + 28 * Math.sin((i / n) * 6.283), y: 28 - 28 * Math.cos((i / n) * 6.283), k: i / n, on: i < Math.ceil((on / of) * n) }));
  };

  let { items, onpick, onpoint, lit = () => true, min = 88 }: { items: Tile[]; onpick: (id: string) => void; /** The pointer or the keyboard is on it, or left. */ onpoint?: (id: string) => void; lit?: (id: string) => boolean; min?: number } = $props();
</script>

<div class="tls" style:--min="{min}px">
  {#each items as t, i (t.id)}
    <button type="button" class:warn={t.warn} class:dim={!lit(t.id)} style:--j={i} title={t.full ?? t.label} onclick={() => onpick(t.id)} onpointerenter={() => onpoint?.(t.id)} onpointerleave={() => onpoint?.("")} onfocus={() => onpoint?.(t.id)} onblur={() => onpoint?.("")}>
      <span class="o">{#if t.people}<svg class="ring" viewBox="0 0 56 56" aria-hidden="true">{#each around(t.people) as p, k (k)}<circle class:v={p.on} cx={p.x.toFixed(1)} cy={p.y.toFixed(1)} r={p.on ? 2.6 : 1.9} style:fill={p.on && theme.level ? theme.ramp(p.k * 0.45) : undefined} />{/each}</svg>{/if}{#if t.mark || !t.icon}<AppIcon title={t.label} mark={t.mark} size={30} />{:else}<Icon name={t.icon} size={19} />{/if}{#if t.badge}<em>{t.badge}</em>{/if}</span>
      <b>{t.label.replace(/\./g, "\u200b.")}</b>{#if t.sub}<small>{t.sub}</small>{/if}
    </button>
  {/each}
</div>

<style>
  .tls {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(var(--min), 1fr));
    gap: 4px;
  }
  button {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 2px;
    min-width: 0;
    padding: 10px 4px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--ink);
    text-align: center;
    transition:
      opacity var(--d2) var(--ease),
      background var(--d1) var(--ease);
  }
  button:hover,
  button:focus-visible {
    background: var(--tint2);
  }
  .dim {
    opacity: 0.22;
  }
  .o {
    position: relative;
    width: 48px;
    height: 48px;
    margin-bottom: 6px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
  }
  .warn .o {
    background: color-mix(in oklab, var(--warn) 18%, var(--bg-page));
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--warn) 60%, transparent), 0 0 20px color-mix(in oklch, var(--warn) 32%, transparent);
  }
  .ring {
    position: absolute;
    inset: -4px;
    width: 56px;
    height: 56px;
    overflow: visible;
  }
  .ring circle {
    fill: color-mix(in oklch, var(--ink) 22%, transparent);
  }
  .ring .v {
    fill: var(--ink);
  }
  :global(:root[data-lv]) .ring .v {
    filter: drop-shadow(0 0 2.5px color-mix(in oklch, var(--g2) 70%, transparent));
  }
  .warn .ring {
    display: none;
  }
  em {
    position: absolute;
    top: -6px;
    left: 50%;
    translate: -50% 0;
    padding: 1px 7px;
    border-radius: var(--r-pill);
    background: var(--warn);
    color: #000;
    font-size: var(--t-mark);
    font-style: normal;
    font-weight: 700;
  }
  small {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  b {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    max-width: 100%;
    overflow: hidden;
    overflow-wrap: anywhere;
    line-height: 1.3;
    font-size: var(--t-cap);
    font-weight: 600;
  }
  small {
    font-size: var(--t-micro);
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    .o {
      animation: pop 0.4s calc(0.1s + var(--j) * 35ms) var(--ease) both;
    }
  }
</style>
