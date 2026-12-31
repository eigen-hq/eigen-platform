<script lang="ts">
  // One disk to look into (E-1770): solid, lit, and true to scale. The apps
  // stand in it with their logos on them. Everything it shows stands in the
  // list under it too, for the keyboard and for who listens.
  import { onMount, type Snippet } from "svelte";
  import { letters } from "../../lib/appcolor";
  import { hueOf } from "../../lib/appcolor.svelte";
  import type { Mark } from "../../lib/logos";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import { solid } from "../../ds/viz/solid";
  import { CASE, GAP, seen, RIM, SYSTEM, type Plan } from "./driveplan";

  export type Face = { title: string; mark?: Mark; /** What is no app of its own. */ icon?: IconName; gone?: boolean };
  let { label, a, b, plan: p, high, dead = false, face, short = false, hot = $bindable(""), onpick, otherwise }: { /** What the picture says, in words. */ label: string; a: number; b: number; plan: Plan; /** How high the picture is, the same for all in a row. */ high: number; /** Nobody knows what is on it. */ dead?: boolean; face: (key: string) => Face; short?: boolean; hot?: string; onpick: (key: string, of?: string[]) => void; /** Where this browser cannot draw in 3D. */ otherwise?: Snippet } = $props();

  const wide = $derived(Math.ceil(seen(a + 2 * RIM, b + 2 * RIM, CASE).w) + 90);
  const paint = (key: string, few?: string[]) => {
    const f = few ? undefined : face(key), m = f?.mark;
    if (f?.gone) return "color-mix(in oklab, var(--app-mono), var(--surface) 50%)";
    if (!m) return few || f?.icon ? "var(--app-mono)" : `var(--app-${hueOf(f!.title)})`;
    return "url" in m ? "var(--white)" : `#${m.hex}`;
  };
  const colors = $derived(p.tiles.map((t) => paint(t.key, t.of)));
  let over = $state("");
  function point(e?: PointerEvent) {
    const k = (e && live?.at(e)) || "";
    if (k !== over) hot = over = k;
  }
  const pick = (e: MouseEvent) => {
    const k = live?.at(e), t = p.tiles.find((x) => x.key === k);
    if (t) onpick(t.key, t.of);
  };
  const initials = (s: string) => letters(s).split(/\s+/).map((w) => w[0] ?? "").join("").slice(0, 2).toUpperCase();

  let cv = $state<HTMLCanvasElement>();
  let flat = $state(false);
  const tops: HTMLElement[] = $state([]);
  let system = $state<HTMLElement>();
  const lay = (el: HTMLElement | undefined, matrix: string, shown: number) => el && ((el.style.transform = matrix), (el.style.opacity = String(shown)));
  const own = $derived(Math.min(p.own - 6, b - 6));
  const data = $derived({ a, b, plan: p, colors, short, dead });
  const now = $derived({ data, hot, lift: 13 });
  let live: ReturnType<typeof solid> | undefined;
  $effect(() => (void now, live?.kick()));
  $effect(() => (void p.tiles, live?.lay()));
  onMount(() => {
    // No 3D in this browser: the list under it says it all.
    const none = () => (flat = true);
    try {
      live = solid(cv!, "disk", () => now, (key, matrix, shown) => lay(key === SYSTEM ? system : tops[p.tiles.findIndex((t) => t.key === key)], matrix, shown), none);
    } catch {
      none();
    }
    return () => live?.stop();
  });
</script>

{#if !flat}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
  <div class="dr" class:go={over} role="img" aria-label={label} style:height="{high}px" style:--w="{wide}px" onpointermove={point} onpointerdown={point} onpointerleave={() => point()} onclick={pick}>
    <div class="in">
      <canvas bind:this={cv}></canvas>
      {#if !dead && own > 11}
        {@const s = Math.min(own, 44)}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <span bind:this={system} class="top" style:width="{p.own}px" style:height="{b}px" style:margin="{-b / 2}px 0 0 {-p.own / 2}px" style:transform-origin="{p.own / 2}px {b / 2}px" onclick={() => onpick("rest")}><Icon name="server" size={Math.round(s * 0.62)} /></span>
      {/if}
      {#each p.tiles as t, i (t.key)}
        {@const f = face(t.key)}
        {@const w = t.w - GAP}
        {@const h = t.h - GAP}
        {@const s = Math.min(w, h, 64)}
        <span bind:this={tops[i]} class="top part" style:width="{w}px" style:height="{h}px" style:margin="{-h / 2}px 0 0 {-w / 2}px" style:transform-origin="{w / 2}px {h / 2}px" style:--s="{s}px">
          {#if s < 13}<!-- too narrow to write on -->
          {:else if t.of}<b data-i="+{t.of.length}"></b>
          {:else if f.icon}<Icon name={f.icon} size={Math.round(s * 0.5)} />
          {:else if f.mark && !f.gone && "url" in f.mark}<img src={f.mark.url} alt="" draggable="false" />
          {:else if f.mark && "path" in f.mark}<svg viewBox="0 0 24 24"><path d={f.mark.path} /></svg>
          {:else}<b data-i={initials(f.title)}></b>{/if}
        </span>
      {/each}
    </div>
  </div>
{:else}{@render otherwise?.()}{/if}

<style>
  .dr {
    position: relative;
  }
  .in {
    position: absolute;
    left: 50%;
    top: 0;
    width: var(--w);
    height: 100%;
    margin-left: calc(var(--w) / -2);
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    /* Until it is drawn for a new size, the last one keeps its shape. */
    object-fit: contain;
    pointer-events: none;
  }
  .top {
    position: absolute;
    left: 0;
    top: 0;
    display: grid;
    place-items: center;
    opacity: 0;
    color: var(--white);
    backface-visibility: hidden;
  }
  /* The pointer finds the solid part under it itself. The list under it is what the keyboard and a finger use; this is a shortcut for the mouse. */
  .part {
    pointer-events: none;
  }
  .go,
  .top:hover {
    cursor: pointer;
  }
  .top > svg {
    width: calc(var(--s) * 0.56);
    height: calc(var(--s) * 0.56);
    fill: currentColor;
  }
  .top > img {
    width: calc(var(--s) * 0.66);
    height: calc(var(--s) * 0.66);
    object-fit: contain;
  }
  .top > b {
    font-size: calc(var(--s) * 0.36);
    font-weight: 700;
    line-height: 1;
  }
</style>
