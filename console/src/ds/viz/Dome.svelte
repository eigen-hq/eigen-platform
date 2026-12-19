<script lang="ts" module>
  import type { IconName } from "../icons";
  export type Shell = { key: string; icon: IconName; label: string; value: string; done: boolean; tone: "ok" | "warn" | "bad" };
</script>

<script lang="ts">
  // The layers of protection as shells around the house, the outermost
  // first: a shell that is complete is closed, one that is not has a gap.
  // What was caught today drops against the outer shell and goes out there.
  // Each shell is a button.
  import type { Mood } from "../mascot";
  import Icon from "../Icon.svelte";
  import Mascot from "../Mascot.svelte";

  let { layers, caught = 0, selected, onpick }: { layers: Shell[]; caught?: number; selected?: string; onpick: (key: string) => void } = $props();

  const W = 640, H = 344, X = W / 2, Y = H - 8, OUT = 312, IN = 92;
  const step = $derived((OUT - IN) / Math.max(1, layers.length - 1));
  const r = (i: number) => OUT - i * step;
  const at = (rad: number, deg: number) => [X + rad * Math.cos((deg * Math.PI) / 180), Y - rad * Math.sin((deg * Math.PI) / 180)] as const;
  const arc = (rad: number, from: number, to: number) => {
    const [x1, y1] = at(rad, from), [x2, y2] = at(rad, to);
    return `M${x1.toFixed(1)} ${y1.toFixed(1)}A${rad} ${rad} 0 0 1 ${x2.toFixed(1)} ${y2.toFixed(1)}`;
  };
  // Where an open shell has its gap: left and right in turn, beside the
  // labels, or below them where the shell is narrower than they are.
  const hole = (i: number) => {
    const deg = r(i) > 190 ? ((Math.acos(180 / r(i)) * 180) / Math.PI) * 0.8 : 14;
    return i % 2 ? 180 - deg : deg;
  };
  const wide = (i: number) => 1500 / r(i);
  // At most as many as were really caught, from both sides of the labels.
  const drops = $derived([66, 128, 22, 152, 50, 140, 10, 168].slice(0, Math.min(8, caught)));
  const open = $derived(layers.filter((l) => !l.done).length);
  const mood = $derived<Mood>(layers.some((l) => l.tone === "bad") ? "ask" : open ? "neutral" : "happy");
</script>

<div class="dome" role="group" aria-label="{layers.length} layers of protection, {layers.length - open} complete">
  <svg viewBox="0 0 {W} {H}" aria-hidden="true">
    {#each layers as l, i (l.key)}
      <path class="fill" class:on={selected === l.key} d="{arc(r(i), 180, 0)}Z" />
    {/each}
    {#each layers as l, i (l.key)}
      {@const h = hole(i)}
      <g class="sh {l.done ? '' : l.tone}" class:on={selected === l.key} style:--j={layers.length - i}>
        {#if l.done}
          <path d={arc(r(i), 180, 0)} pathLength="1" />
        {:else}
          <path d={arc(r(i), 180, h + wide(i))} pathLength="1" />
          <path d={arc(r(i), h - wide(i), 0)} pathLength="1" />
          {@const [gx, gy] = at(r(i), h)}
          <circle class="halo" cx={gx} cy={gy} r="5" /><circle class="hole" cx={gx} cy={gy} r="5" />
        {/if}
      </g>
    {/each}
    {#each drops as deg, i (deg)}
      <g transform="rotate({90 - deg} {X} {Y})"><circle class="drop" cx={X} cy={Y - OUT} r="3.5" style:--i={i} /></g>
    {/each}
    <path class="ground" d="M0 {Y}H{W}" />
  </svg>
  {#each layers as l, i (l.key)}
    <button type="button" class="tag {l.done ? '' : l.tone}" class:on={selected === l.key} aria-pressed={selected === l.key} style:top="{((Y - r(i)) / H) * 100}%" onclick={() => onpick(l.key)}>
      <Icon name={l.icon} size={14} /><b>{l.label}</b><small>{l.value}</small>
    </button>
  {/each}
  <span class="me"><Mascot {mood} size={44} /></span>
</div>

<style>
  .dome {
    position: relative;
    width: 100%;
    max-width: 680px;
    margin: 12px auto 0;
    container: dome / inline-size;
  }
  svg {
    display: block;
    width: 100%;
    height: auto;
    overflow: visible;
  }
  .fill {
    fill: color-mix(in oklch, var(--ink) 2.5%, transparent);
    transition: fill var(--d2) var(--ease);
  }
  .fill.on {
    fill: color-mix(in oklch, var(--ink) 7%, transparent);
  }
  .sh path {
    fill: none;
    stroke: color-mix(in oklch, var(--viz) 34%, var(--surface));
    stroke-width: 5;
    stroke-linecap: round;
    transition: stroke var(--d2) var(--ease), stroke-width var(--d2) var(--ease);
    animation: draw 0.9s calc(0.15s + var(--j, 0) * 90ms) var(--ease) both;
  }
  .sh.on path {
    stroke: var(--viz);
    stroke-width: 8;
  }
  .hole {
    fill: var(--warn);
  }
  .halo {
    fill: var(--warn);
    transform-box: fill-box;
    transform-origin: center;
  }
  .bad :is(.hole, .halo) {
    fill: var(--bad);
  }
  .ground {
    stroke: var(--hl3);
    stroke-width: 1.5;
    stroke-linecap: round;
  }
  .drop {
    fill: var(--ink);
    opacity: 0;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .halo {
      animation: ping 2.8s var(--ease) infinite;
    }
    :global(:root[data-lv]) .drop {
      animation: hit 5.6s calc(1.2s + var(--i) * 0.7s) ease-in infinite;
    }
  }
  @keyframes hit {
    0% {
      opacity: 0;
      transform: translateY(-34px);
    }
    6% {
      opacity: 0.75;
    }
    14% {
      opacity: 0.75;
      transform: translateY(-6px);
    }
    20%,
    100% {
      opacity: 0;
      transform: translateY(-14px);
    }
  }
  .tag {
    position: absolute;
    left: 50%;
    translate: -50% -50%;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    height: 28px;
    padding: 0 12px 0 10px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-cap);
    white-space: nowrap;
    box-shadow: 0 0 0 4px var(--surface);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease), scale var(--d2) var(--ease);
  }
  .tag small {
    color: var(--mute);
    font-size: var(--t-micro);
  }
  .tag.warn::after,
  .tag.bad::after {
    content: "";
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
  }
  .tag.bad::after {
    background: var(--bad);
  }
  .tag:hover {
    scale: 1.04;
  }
  .tag.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .tag.on small {
    color: inherit;
    opacity: 0.7;
  }
  .me {
    position: absolute;
    left: 50%;
    bottom: 3%;
    translate: -50% 0;
    line-height: 0;
  }
  @container dome (max-width: 460px) {
    .tag {
      height: 22px;
      padding: 0 8px;
      gap: 5px;
      font-size: 10.5px;
      box-shadow: 0 0 0 2px var(--surface);
    }
    .tag small {
      display: none;
    }
    .me {
      scale: 0.6;
      transform-origin: bottom;
      bottom: 2%;
    }
  }
</style>
