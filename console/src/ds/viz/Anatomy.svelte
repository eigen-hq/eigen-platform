<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  /** One thing a computer tells, where it sits on the computer. */
  export type Part = {
    key: string;
    icon: IconName;
    /** What it is, in two or three words. */
    label: string;
    /** What this computer says, or what one gets from knowing it. */
    say: string;
    tone: "ok" | "warn" | "open";
    /** What happens to people when nobody knows it: told in the middle while it is looked at. */
    story?: string;
    /** 0 to 1: how full, drawn as a bar. */
    full?: number;
  };
</script>

<script lang="ts">
  // One computer, explained (E-623): the laptop in the middle, and lines of
  // light to what it tells about itself. The same picture says what a
  // company gets before devices are on, and how one computer is after. With
  // stories it goes through them by itself until somebody points at one.
  import { onMount } from "svelte";
  import { moves } from "../alive";
  import Icon from "@cell/ui/Icon.svelte";
  import Laptop from "./Laptop.svelte";
  import Strands from "./Strands.svelte";
  import type { Strand } from "./strings";
  import { hue } from "./Wires.svelte";

  let { state: lap, os = "", face = false, parts, first = "", label }: {
    state: "good" | "attention" | "unknown" | "quiet" | "waiting" | "closed" | "lost" | "left" | "erased" | "off";
    os?: string;
    /** The agent's face on the screen instead of the system's logo. */
    face?: boolean;
    parts: Part[];
    /** The part whose story comes first. */
    first?: string;
    /** Read out instead of the picture's lines. */
    label: string;
  } = $props();

  const told = $derived(parts.some((p) => p.story));
  // svelte-ignore state_referenced_locally
  let at = $state(first);
  let held = $state(false);
  const now = $derived(parts.find((p) => p.key === at) ?? (told ? parts[0] : undefined));
  onMount(() => {
    if (!told || !moves()) return;
    const t = setInterval(() => {
      if (held || document.hidden) return;
      const i = parts.findIndex((p) => p.key === now?.key);
      at = parts[(i + 1) % parts.length]!.key;
    }, 4200);
    return () => clearInterval(t);
  });
  const hold = (key: string) => ((at = key), (held = true));
  const free = () => ((held = false), told || (at = ""));

  // Two on the left, the rest on the right; in the picture's own units.
  const W = 1000, H = 400;
  const left = $derived(parts.slice(0, 2)), right = $derived(parts.slice(2));
  const y = (i: number, n: number) => (H * (i + 0.5)) / n - (n > 2 ? 6 : 14);
  const strands = $derived.by((): Strand[] => {
    const one = (p: Part, i: number, n: number, side: -1 | 1): Strand => {
      const x0 = W / 2 + side * 149, x1 = W / 2 + side * 244, y0 = 172 + (i - (n - 1) / 2) * 52, y1 = y(i, n);
      const lit = p.key === now?.key;
      return { id: p.key, d: `M${x0} ${y0}C${x0 + side * 46} ${y0} ${x1 - side * 46} ${y1} ${x1} ${y1}`, color: p.tone === "warn" ? "var(--warn)" : hue(side < 0 ? 0.15 : 0.85), flow: p.tone === "open" ? 0 : lit ? 1 : 0.35, dashed: p.tone === "open", look: p.tone === "open" || (told && !lit) ? undefined : "lit" };
    };
    return [...left.map((p, i) => one(p, i, left.length, -1)), ...right.map((p, i) => one(p, i, right.length, 1))];
  });
</script>

{#snippet part(p: Part, i: number, n: number, side: string)}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <li class="{side} {p.tone}" class:on={p.key === now?.key && told} style:--y="{(y(i, n) / H) * 100}%" tabindex={told ? 0 : undefined} onpointerenter={() => hold(p.key)} onpointerleave={free} onfocus={() => hold(p.key)} onblur={free}>
    <span class="ic"><Icon name={p.icon} size={18} /></span>
    <span class="tx"><b>{p.label}</b><small>{p.say}</small>{#if p.full !== undefined}<i class="bar"><i style:width="{Math.round(p.full * 100)}%"></i></i>{/if}</span>
  </li>
{/snippet}

<div class="an" class:told>
  <div class="stage">
    <span class="ln"><Strands {strands} width={W} reach={110} /></span>
    <span class="glow {lap}"></span>
    <span class="pc"><Laptop state={lap} {os} {face} size={360} /></span>
    <ul aria-label={label}>
      {#each left as p, i (p.key)}{@render part(p, i, left.length, "l")}{/each}
      {#each right as p, i (p.key)}{@render part(p, i, right.length, "r")}{/each}
    </ul>
  </div>
  {#if told && now?.story}<p class="story">{#key now.key}<span>{now.story}</span>{/key}</p>{/if}
</div>

<style>
  .an {
    container: an / inline-size;
  }
  .stage {
    position: relative;
    max-width: 1040px;
    margin: 0 auto;
    aspect-ratio: 1000 / 400;
  }
  .ln {
    position: absolute;
    inset: 0;
  }
  .pc {
    position: absolute;
    left: 50%;
    top: 47%;
    width: 36%;
    translate: -50% -50%;
    display: grid;
    justify-items: center;
  }
  .glow {
    position: absolute;
    left: 50%;
    top: 78%;
    width: 52%;
    height: 34%;
    translate: -50% -50%;
    border-radius: 50%;
    background: radial-gradient(closest-side, color-mix(in oklch, var(--vz2) 26%, transparent), transparent);
    pointer-events: none;
  }
  .glow:is(.attention, .closed) {
    background: radial-gradient(closest-side, color-mix(in oklch, var(--warn) 22%, transparent), transparent);
  }
  .glow:is(.quiet, .off, .unknown, .lost, .erased) {
    background: none;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: absolute;
    top: var(--y);
    width: 24.5%;
    translate: 0 -50%;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 12px;
    border-radius: var(--r-lg);
    transition: background var(--d2) var(--ease);
  }
  li.l {
    left: 0;
    flex-direction: row-reverse;
    text-align: right;
  }
  li.r {
    right: 0;
  }
  li:focus-visible {
    outline: 2px solid var(--focus);
  }
  li.on {
    background: var(--bg-page);
  }
  .ic {
    flex: none;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--mute);
    transition: background var(--d2) var(--ease), color var(--d2) var(--ease);
  }
  .told .ic,
  .ok .ic {
    color: var(--ink);
  }
  .on .ic {
    background: var(--primary);
    color: var(--on-primary);
  }
  .warn .ic {
    background: color-mix(in oklch, var(--warn) 18%, transparent);
    color: var(--warn);
  }
  .tx {
    min-width: 0;
    flex: 1 1 0;
  }
  b {
    display: block;
    font-size: var(--t-body);
    font-weight: 600;
    line-height: 1.3;
  }
  small {
    display: block;
    margin-top: 1px;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    text-wrap: balance;
    overflow-wrap: anywhere;
  }
  .warn small {
    color: var(--warn-ink);
  }
  .bar {
    display: block;
    height: 4px;
    margin-top: 6px;
    border-radius: 2px;
    background: var(--tint2);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    border-radius: 2px;
    background: var(--viz);
  }
  .warn .bar i {
    background: var(--warn);
  }
  .story {
    display: grid;
    place-items: center;
    min-height: 3em;
    max-width: 46ch;
    margin: var(--s2) auto 0;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.3;
    text-align: center;
    text-wrap: balance;
  }
  .story span {
    animation: tell 0.5s var(--ease) both;
  }
  @keyframes tell {
    from {
      opacity: 0;
      translate: 0 6px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .story span {
      animation: none;
    }
  }
  /* Narrow: the computer on top, what it tells under it. */
  @container an (max-width: 759px) {
    .stage {
      aspect-ratio: auto;
    }
    .ln {
      display: none;
    }
    .pc {
      position: static;
      width: min(100%, 220px);
      margin: 0 auto var(--s5);
      translate: none;
    }
    .glow {
      top: 130px;
      width: 90%;
      height: 120px;
    }
    ul {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr));
      gap: 4px;
    }
    li,
    li.l,
    li.r {
      position: static;
      width: auto;
      translate: none;
      flex-direction: row;
      text-align: left;
    }
    .story {
      margin-top: var(--s5);
      font-size: var(--t-lead);
    }
  }
</style>
