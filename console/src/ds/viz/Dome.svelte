<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  export type Shell = { key: string; icon: IconName; label: string; value: string; done: boolean; tone: "ok" | "warn" | "bad" };
</script>

<script lang="ts">
  // The layers of protection as shells of light around the house, the
  // outermost first (E-587, drawn in shield.ts): one that is complete is
  // closed, one that is not has a tear. What was caught today flies against
  // the outer shell and goes out there. Each shell is a button.
  import { onMount } from "svelte";
  import type { Mood } from "@cell/ui/mascot";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { radius, shield, type Frame } from "./shield";

  let { layers, caught = 0, selected, onpick }: { layers: Shell[]; caught?: number; selected?: string; onpick: (key: string) => void } = $props();

  const F: Frame = { w: 640, h: 344, out: 312, in: 92, base: 336, pad: 44, thick: 5.5, dense: 4.2 };
  const open = $derived(layers.filter((l) => !l.done).length);
  const mood = $derived<Mood>(layers.some((l) => l.tone === "bad") ? "ask" : open ? "neutral" : "happy");

  // Where the card is taller than the shells are round, they stand taller: the picture ends where the card does.
  let w = $state(0), h = $state(0);
  const k = $derived(w / F.w);
  const tall = $derived(w ? Math.max(1, Math.min(1.5, (h - (F.h - F.base) * k - 24) / (F.out * k))) : 1);
  const from = $derived(h - (F.h - F.base) * k);
  const roomy = $derived(((F.out - F.in) / Math.max(1, layers.length - 1)) * k * tall > 42);

  let cv = $state<HTMLCanvasElement>(), light: ReturnType<typeof shield> | undefined;
  const now = $derived({ shells: layers.map((l) => ({ done: l.done, tone: l.tone })), on: layers.findIndex((l) => l.key === selected), caught, tall });
  $effect(() => (void now, light?.kick()));
  onMount(() => ((light = shield(cv!, () => now, F)), () => light?.stop()));

  // A click on a shell itself picks it too; the names do the same for the keyboard.
  function near(e: MouseEvent) {
    const b = cv!.getBoundingClientRect(), r = Math.hypot(e.clientX - b.left - F.pad - (F.w / 2) * k, (e.clientY - b.top - F.pad - from) / tall) / k;
    const i = layers.findIndex((_, i) => Math.abs(radius(F, i, layers.length) - r) < 18);
    if (i >= 0) onpick(layers[i]!.key);
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<div class="dome" role="group" aria-label="{layers.length} layers of protection, {layers.length - open} complete" class:roomy bind:clientWidth={w} bind:clientHeight={h} style:--least="{F.h * k}px" onclick={(e) => e.target === e.currentTarget && near(e)}>
  <canvas bind:this={cv} aria-hidden="true" style:inset="-{F.pad}px" style:width="calc(100% + {F.pad * 2}px)" style:height="calc(100% + {F.pad * 2}px)"></canvas>
  {#each layers as l, i (l.key)}
    <button type="button" class="tag {l.done ? '' : l.tone}" class:on={selected === l.key} aria-pressed={selected === l.key} style:top="{from - radius(F, i, layers.length) * k * tall}px" style:--side={i % 2 ? 1 : -1} onclick={() => onpick(l.key)}>
      <Icon name={l.icon} size={14} /><b>{l.label}</b><small>{l.value}</small>
    </button>
  {/each}
  <span class="me"><Mascot {mood} size={44} /></span>
</div>

<style>
  .dome {
    position: relative;
    width: 100%;
    max-width: 1040px;
    height: 100%;
    min-height: var(--least);
    margin: 0 auto;
    container: dome / inline-size;
  }
  canvas {
    position: absolute;
    pointer-events: none;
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
  .roomy .tag {
    height: 34px;
    padding: 0 16px 0 12px;
    font-size: var(--t-sm);
  }
  .roomy .tag small {
    font-size: var(--t-cap);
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
  /* Where the shells lie too close for a name each, the names stand left
     and right of the middle in turn, each on the side away from its tear. */
  @container dome (max-width: 600px) {
    .tag {
      translate: calc(-50% + var(--side) * (50% + 4px)) -50%;
      max-width: 50cqw;
    }
    .tag :is(b, small) {
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .tag > :global(svg),
    .tag::after {
      flex: none;
    }
    .tag b {
      flex: none;
    }
  }
  /* On a phone the shells take the card's whole width, so each name has room for a finger. */
  @container sec (max-width: 420px) {
    .dome {
      width: auto;
      margin-inline: -18px;
    }
  }
  @container dome (max-width: 460px) {
    .tag {
      height: 24px;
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
