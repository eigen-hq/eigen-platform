<script lang="ts">
  // The map itself: as much of the world as holds the points, or what lies around the
  // one it is about. Points that would touch are one.
  import * as Popover from "$lib/components/ui/popover";
  import MachineIcon from "phosphor-svelte/lib/HardDrivesIcon";
  import { many } from "$lib/words";
  import { opened, router } from "../../shell/router.svelte";
  import Line from "../../parts/Line.svelte";
  import { at, type Earth, type Spot } from "./earth";
  import { stands, type Machine } from "./machines";

  type Point = { spot: Spot; name: string; machines: Machine[] };
  let { earth, points, n }: { earth?: Earth; points: Point[]; n?: Machine } = $props();
  let wide = $state(0), high = $state(0);

  /** At least this much is seen, in units: about from Hamburg to Milan. */
  const LEAST = 900;
  /** Room for the points at the edge and their names, in pixels. */
  const EDGE = 72;
  const EUROPE = at(51, 10);
  const mine = $derived(n && points.find((p) => p.machines.includes(n)));
  const view = $derived.by(() => {
    const spots = mine ? [mine.spot] : points.length ? points.map((p) => p.spot) : [EUROPE];
    const xs = spots.map((s) => s[0]), ys = spots.map((s) => s[1]);
    const [left, right, top, bottom] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)];
    // Units a pixel holds.
    const by = Math.max((right - left) / Math.max(1, wide - 2 * EDGE), (bottom - top) / Math.max(1, high - 2 * EDGE), LEAST / Math.max(1, Math.min(wide, high * 1.5)));
    return { x: (left + right) / 2 - (wide * by) / 2, y: (top + bottom) / 2 - (high * by) / 2, by };
  });

  const NEAR = 28;
  /** Where they stand in the box, those too near each other as one, and the side their name has room on. */
  const marks = $derived.by(() => {
    const out: { x: number; y: number; names: string[]; machines: Machine[] }[] = [];
    for (const p of mine ? [mine, ...points.filter((q) => q !== mine)] : points) {
      const x = (p.spot[0] - view.x) / view.by, y = (p.spot[1] - view.y) / view.by;
      if (x < 12 || y < 12 || x > wide - 12 || y > high - 12) continue;
      const by = out.find((o) => Math.hypot(o.x - x, o.y - y) < NEAR);
      if (by) {
        by.names.push(p.name);
        by.machines.push(...p.machines);
      } else out.push({ x, y, names: [p.name], machines: [...p.machines] });
    }
    const taken = out.map((o) => ({ l: o.x - 12, r: o.x + 12, y: o.y }));
    return out.map((o) => {
      const name = o.names.join(", "), long = name.length * 7.5 + 16;
      const sides = [{ side: "right", l: o.x + 14, r: o.x + 14 + long }, { side: "left", l: o.x - 14 - long, r: o.x - 14 }] as const;
      const free = sides.find((s) => s.l > 0 && s.r < wide && !taken.some((t) => Math.abs(t.y - o.y) < 24 && t.l < s.r && t.r > s.l));
      if (free) taken.push({ l: free.l, r: free.r, y: o.y });
      const away = o.machines.filter((m) => stands(m).tone === "bad");
      return { ...o, name, side: free?.side, bad: away.length > 0, dim: !!mine && !o.machines.includes(n!), says: [name, many(o.machines.length, "machine"), ...away.map((m) => `${m.name}: ${stands(m).say}`)].join(", ") };
    });
  });

  let shown = $state("");
  // One went to a machine from it.
  $effect(() => {
    void router.open;
    shown = "";
  });
</script>

<div bind:clientWidth={wide} bind:clientHeight={high} class="map relative w-full shrink-0 overflow-hidden rounded-lg bg-muted/60">
  {#if earth && wide}
    <svg viewBox="{view.x} {view.y} {wide * view.by} {high * view.by}" class="absolute inset-0 size-full" aria-hidden="true">
      <path d={earth.land} class="fill-foreground/15" />
      <path d={earth.borders} class="fill-none stroke-background" stroke-width="1" vector-effect="non-scaling-stroke" />
    </svg>
    {#each marks as m (m.name)}
      <Popover.Root bind:open={() => shown === m.name, (v) => (shown = v ? m.name : "")}>
        <Popover.Trigger aria-label={m.says} title={m.says} class={["mark group absolute flex size-6 cursor-pointer items-center justify-center outline-none", m.dim && "opacity-60"]} style="left: {m.x}px; top: {m.y}px">
          <span class={["flex size-6 items-center justify-center rounded-full font-mono text-xs font-medium ring-2 ring-background group-hover:ring-foreground/40 group-focus-visible:ring-foreground/60", m.bad ? "bg-destructive text-white" : "bg-foreground text-background"]}>{m.machines.length}</span>
          {#if m.side}<span class={["absolute top-1/2 -translate-y-1/2 rounded-md bg-background/85 px-1.5 text-xs leading-5 font-medium whitespace-nowrap", m.side === "right" ? "left-full ml-1.5" : "right-full mr-1.5"]}>{m.name}</span>{/if}
        </Popover.Trigger>
        <Popover.Content collisionPadding={8} aria-label={m.name} class="max-h-72 gap-1 overflow-y-auto p-1">
          <p class="px-1.5 py-1.5 text-muted-foreground">{m.name}</p>
          {#each m.machines as x (x.name)}
            <Line text={x.name} stands={stands(x)} more={many(x.apps.length, "app")} href={opened(x.name)}>{#snippet mark()}<MachineIcon class="size-5" />{/snippet}</Line>
          {/each}
        </Popover.Content>
      </Popover.Root>
    {/each}
  {/if}
</div>

<style>
  /* Rows of the page's grid. */
  .map {
    height: calc(14 * var(--line) - 0.25rem);
  }
  @container (width < 40rem) {
    .map {
      height: calc(11 * var(--line) - 0.25rem);
    }
  }
  .map :global(.mark) {
    translate: -50% -50%;
    /* A finger needs more than the point. */
    &::after {
      content: "";
      position: absolute;
      inset: -0.5rem;
    }
  }
</style>
