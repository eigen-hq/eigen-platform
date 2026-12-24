<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  import type { Phase } from "./living";
  export type CellApp = { id: string; title: string; name: string; mark?: Mark; phase: Phase; /** It did not come up. */ failed?: boolean };
  export type CellPerson = { id: string; name: string; in: boolean };
</script>

<script lang="ts">
  // The cell a company sets up, as one living picture (E-680): its apps and
  // people in a membrane of light, the agent in the middle. living.ts moves
  // it; what is said here is what a screen reader hears.
  import { untrack } from "svelte";
  import { initials } from "../../lib/team";
  import AppIcon from "../AppIcon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Mood } from "@cell/ui/mascot";
  import { living } from "./living";

  let { apps, people = [], mood = "neutral", awake = false, copy = false, line = "", label }: { apps: CellApp[]; people?: CellPerson[]; mood?: Mood; /** The agent has a model to think with. */ awake?: boolean; /** Its data is copied to another place. */ copy?: boolean; /** What goes on, in the middle under the agent. */ line?: string; label: string } = $props();

  let stage = $state<HTMLElement>(), canvas = $state<HTMLCanvasElement>();
  let w = $state(0), h = $state(0);
  const small = $derived(Math.min(w, h) < 420);
  // Names need room between the icons; without it the page beside it says them.
  const named = $derived(!small && apps.length < 9);
  const size = $derived((small ? 38 : 60) - Math.max(0, apps.length - 6) * 2);
  // A picture of a full house, not of each one: past a dozen a number stands for the rest.
  const most = $derived(small ? 6 : 12);
  const crowd = (list: CellPerson[], id: string) => (list.length <= most ? list : [...list.slice(0, most - 1), { id, name: `+${list.length - most + 1}`, in: list[0]!.in }]);
  const seen = $derived([...crowd(people.filter((p) => p.in), "more in"), ...crowd(people.filter((p) => !p.in), "more out")]);
  const face = (name: string) => (name.startsWith("+") ? name : initials(name));
  let life: ReturnType<typeof living> | undefined;
  $effect(() => {
    if (!canvas || !stage) return;
    life = living(canvas, stage);
    untrack(give);
    const sized = new ResizeObserver(() => untrack(give));
    sized.observe(stage);
    return () => (sized.disconnect(), life?.stop(), (life = undefined));
  });
  function give() {
    life?.set(
      [...apps.map((a) => ({ id: `a-${a.id}`, phase: a.phase, size })), ...seen.map((p) => ({ id: `p-${p.id}`, phase: p.in ? ("ready" as const) : ("out" as const), size: small ? 28 : 36, who: true }))],
      { awake, copy },
    );
  }
  $effect(() => give());
  // One that leaves stays a moment, so it is seen going.
  let going = $state.raw<CellApp[]>([]);
  let had: CellApp[] = [];
  $effect(() => {
    const now = apps, left = had.filter((a) => !now.some((b) => b.id === a.id));
    had = now;
    if (!left.length) return;
    untrack(() => (going = [...going.filter((a) => !now.some((b) => b.id === a.id)), ...left]));
    const t = setTimeout(() => (going = going.filter((a) => !left.includes(a))), 500);
    return () => clearTimeout(t);
  });
  const shown = $derived([...apps, ...going.filter((a) => !apps.some((b) => b.id === a.id))]);
  export const beat = (force?: number) => life?.beat(force);
</script>

<div class="lc" bind:this={stage} bind:clientWidth={w} bind:clientHeight={h} role="img" aria-label={label}>
  <canvas bind:this={canvas}></canvas>
  <span class="core" class:awake><Mascot {mood} size={small ? 36 : 56} ring={awake} /></span>
  {#if line}<span class="line" class:small>{line}</span>{/if}
  {#each shown as a (a.id)}
    <span class="thing app" data-body="a-{a.id}"><AppIcon title={a.title} mark={a.mark} {size} state={a.failed ? "need" : a.phase === "work" ? "new" : ""} />{#if named}<small>{a.name}</small>{/if}</span>
  {/each}
  {#each seen as p (p.id)}<span class="thing who" data-body="p-{p.id}" data-i={face(p.name)}></span>{/each}
</div>

<style>
  .lc {
    position: relative;
    container-type: size;
    width: 100%;
    height: 100%;
    min-height: 0;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  .core {
    position: absolute;
    left: 50%;
    top: 50%;
    translate: -50% -50%;
    display: grid;
    transition: scale var(--d3) var(--ease);
  }
  .core.awake {
    scale: 1.12;
  }
  .line {
    position: absolute;
    left: 50%;
    top: calc(50% + 46px);
    translate: -50% 0;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--t2);
    white-space: nowrap;
    animation: rise 0.5s var(--ease) both;
  }
  .line.small {
    top: auto;
    bottom: 0;
    font-size: var(--t-cap);
  }
  .thing {
    position: absolute;
    left: 0;
    top: 0;
    opacity: 0;
    will-change: transform;
  }
  .app small {
    position: absolute;
    left: 50%;
    top: calc(100% + 8px);
    translate: -50% 0;
    font-size: var(--t-cap);
    font-weight: 500;
    color: var(--t2);
    white-space: nowrap;
  }
  .who {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  @container (max-width: 419px) or (max-height: 419px) {
    .who {
      width: 28px;
      height: 28px;
      font-size: var(--t-mark);
    }
  }
</style>
