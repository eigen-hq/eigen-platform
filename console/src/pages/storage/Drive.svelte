<script lang="ts">
  // One disk to look into (E-1770): solid, lit, and true to scale. The apps
  // stand in it with their logos on them. Everything it shows stands in the
  // list under it too, for the keyboard and for who listens.
  import { onMount } from "svelte";
  import type { Mark } from "../../lib/logos";
  import { CASE, GAP, plan, seen, RIM } from "./driveplan";
  import type { Lies } from "./disklay";

  export type Face = { title: string; mark?: Mark; gone?: boolean };
  let { a, b, size, used, lies, high, words, face, bad = false, hot = $bindable(""), onpick }: { a: number; b: number; size: number; /** Undefined where nobody knows. */ used?: number; lies: Lies[]; /** How high the picture is, the same for all in a row. */ high: number; /** Large enough in this row for what lies in it to be written on it. */ words: boolean; face: (key: string) => Face; bad?: boolean; hot?: string; onpick: (key: string, of?: string[]) => void } = $props();

  const p = $derived(plan(a, b, size, used ?? 0, lies));
  const wide = $derived(Math.ceil(seen(a + 2 * RIM, b + 2 * RIM, CASE).w) + 90);
  const paint = (key: string, few?: string[]) => {
    const f = few ? undefined : face(key), m = f?.mark;
    if (!m || f?.gone) return "var(--app-mono)";
    return "url" in m ? "var(--white)" : `#${m.hex}`;
  };
  const colors = $derived(p.tiles.map((t) => paint(t.key, t.of)));
  const initials = (s: string) => s.replace(/[()]/g, "").trim().split(/\s+/).map((w) => w[0] ?? "").join("").slice(0, 2).toUpperCase();

  let cv = $state<HTMLCanvasElement>();
  let flat = $state(false);
  const tops: HTMLElement[] = $state([]);
  let system = $state<HTMLElement>(), free = $state<HTMLElement>();
  const lay = (el: HTMLElement | undefined, matrix: string, shown: number) => el && ((el.style.transform = matrix), (el.style.opacity = String(shown)));
  // A word where it has room to lie.
  const roomFree = $derived(words && used !== undefined && a - p.level > 92), roomSystem = $derived(words && p.level > 112 && b - p.ah > 60);
  const now = $derived({ a, b, plan: p, colors, bad, dead: used === undefined, hot });
  let live: { kick(): void; stop(): void } | undefined;
  $effect(() => (void now, live?.kick()));
  onMount(() => {
    let gone = false;
    void import("./drive").then(
      (m) => {
        if (gone) return;
        try {
          live = m.drive(cv!, () => now, (i, matrix, shown) => lay(tops[i], matrix, shown), (of, matrix, shown) => lay(of === "free" ? free : system, matrix, shown));
        } catch {
          flat = true; // no 3D in this browser: the list under it says it all
        }
      },
      () => (flat = true),
    );
    return () => ((gone = true), live?.stop());
  });
</script>

{#if !flat}
  <div class="dr" aria-hidden="true" style:height="{high}px" style:--w="{wide}px">
    <div class="in">
      <canvas bind:this={cv}></canvas>
      {#if roomSystem}<small bind:this={system} class="on">System</small>{/if}
      {#if roomFree}<small bind:this={free}>Free</small>{/if}
      {#each p.tiles as t, i (t.key)}
        {@const f = face(t.key)}
        {@const w = t.w - GAP}
        {@const h = t.h - GAP}
        {@const s = Math.min(w, h, 64)}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <span bind:this={tops[i]} class="top" style:width="{w}px" style:height="{h}px" style:margin="{-h / 2}px 0 0 {-w / 2}px" style:transform-origin="{w / 2}px {h / 2}px" style:--s="{s}px" onpointerenter={() => (hot = t.key)} onpointerleave={() => (hot = "")} onclick={() => onpick(t.key, t.of)}>
          {#if t.of}<b data-i="+{t.of.length}"></b>
          {:else if f.mark && "url" in f.mark}<img src={f.mark.url} alt="" draggable="false" />
          {:else if f.mark}<svg viewBox="0 0 24 24"><path d={f.mark.path} /></svg>
          {:else}<b data-i={initials(f.title)}></b>{/if}
        </span>
      {/each}
    </div>
  </div>
{/if}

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
    pointer-events: none;
  }
  small {
    position: absolute;
    left: 0;
    top: 0;
    opacity: 0;
    transform-origin: 0 0;
    font-size: 13px;
    font-weight: 600;
    line-height: 1.2;
    color: var(--t2);
    pointer-events: none;
    white-space: nowrap;
  }
  .on {
    color: var(--ink);
  }
  .top {
    position: absolute;
    left: 0;
    top: 0;
    display: grid;
    place-items: center;
    opacity: 0;
    color: var(--white);
    cursor: pointer;
    backface-visibility: hidden;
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
