<script lang="ts" module>
  import { theme } from "@cell/ui/theme";
  export type Wire = {
    /** The data-at of the two things it joins; light runs from the first to the second. */
    from: string;
    to: string;
    /** works: light runs; rest: it is there, nothing runs; cut: it does not work. */
    state?: "works" | "rest" | "cut";
    /** It is asked and answered. */
    both?: boolean;
    /** It leaves the cell, or is not there yet. */
    dashed?: boolean;
    /** Its own color, at rest too; without one it takes one between green and blue, by its place, while light runs. */
    color?: string;
  };
  /** Green to blue by place, 0 to 1: the rest of the gradient is close to what means something to do. */
  export const hue = (k: number) => (theme.level ? `color-mix(in oklch, var(--g2) ${Math.round(Math.min(1, Math.max(0, k)) * 100)}%, var(--g1))` : "var(--ink)");
</script>

<script lang="ts">
  // The living lines between the things of a picture (E-584, E-587), all on
  // one canvas. Things say who they are with data-at; a line leaves one at
  // its side and meets the next, or runs downward where the picture stands
  // in a column, so a narrow screen needs nothing of its own. The picture
  // around it is position: relative.
  import Strands from "./Strands.svelte";
  import type { Strand } from "./strings";

  let { wires, mid = false }: { wires: Wire[]; /** Each line leaves and meets at the middle, where several run together into one thing. */ mid?: boolean } = $props();
  type Box = { l: number; t: number; r: number; b: number; group: Element | null };
  let el = $state<HTMLElement>(), w = $state(0), at = $state.raw(new Map<string, Box>());

  $effect(() => {
    void wires;
    const pic = el!.parentElement!, things = [...pic.querySelectorAll<HTMLElement>("[data-at]")];
    const measure = () => {
      w = pic.clientWidth;
      // Where things are laid out, not where they are while they arrive.
      at = new Map(things.filter((n) => n.offsetParent).map((n) => {
        let l = 0, t = 0;
        for (let x: HTMLElement | null = n; x && x !== pic; x = x.offsetParent as HTMLElement | null) (l += x.offsetLeft), (t += x.offsetTop);
        return [n.dataset.at!, { l, t, r: l + n.offsetWidth, b: t + n.offsetHeight, group: n.parentElement }];
      }));
    };
    const sized = new ResizeObserver(measure);
    for (const n of [pic, ...things]) sized.observe(n);
    return () => sized.disconnect();
  });

  // Where two sides face each other: straight at the middle of the shorter one if it lies there, else straight across if they do, else from the nearest point to the other's middle.
  function face(a0: number, a1: number, b0: number, b1: number): [number, number] {
    if (mid) return [(a0 + a1) / 2, (b0 + b1) / 2];
    const pa = Math.min(16, (a1 - a0) / 2), pb = Math.min(16, (b1 - b0) / 2), lo = Math.max(a0 + pa, b0 + pb), hi = Math.min(a1 - pa, b1 - pb);
    const c = b1 - b0 <= a1 - a0 ? (b0 + b1) / 2 : (a0 + a1) / 2;
    if (lo <= c && c <= hi) return [c, c];
    if (lo <= hi) return [(lo + hi) / 2, (lo + hi) / 2];
    const m = (b0 + b1) / 2;
    return [Math.min(a1 - pa, Math.max(a0 + pa, m)), m];
  }
  const strands = $derived(
    wires.flatMap((x): Strand[] => {
      const a = at.get(x.from), b = at.get(x.to);
      if (!a || !b || !w) return [];
      const is = x.state ?? "works";
      let d: string;
      if (b.l >= a.r - 1 || b.r <= a.l + 1) {
        const [y0, y1] = face(a.t, a.b, b.t, b.b), [x0, x1] = b.l >= a.r - 1 ? [a.r, b.l] : [a.l, b.r], k = (x1 - x0) / 2;
        d = `M${x0} ${y0}C${x0 + k} ${y0} ${x1 - k} ${y1} ${x1} ${y1}`;
      } else {
        // In a column the nearest of a group holds the line; the others' would run over it.
        const top = Math.min(a.b, b.b), low = Math.max(a.t, b.t);
        if (a.group !== b.group && [...at.values()].some((c) => c !== a && c !== b && (c.group === a.group || c.group === b.group) && c.t >= top && c.b <= low && c.l < Math.min(a.r, b.r) && c.r > Math.max(a.l, b.l))) return [];
        const [x0, x1] = face(a.l, a.r, b.l, b.r), [y0, y1] = b.t >= a.b - 1 ? [a.b, b.t] : [a.t, b.b], k = (y1 - y0) / 2;
        d = `M${x0} ${y0}C${x0} ${y0 + k} ${x1} ${y1 - k} ${x1} ${y1}`;
      }
      return [{ id: `${x.from}>${x.to}`, d, both: x.both, dashed: x.dashed, color: x.color ?? hue((a.r + b.l) / 2 / w), flow: is === "works" ? 0.5 : 0, look: is === "cut" ? "cut" : is === "works" || x.color ? "lit" : undefined }];
    }),
  );
</script>

<span class="wi" bind:this={el} aria-hidden="true">{#if w}<Strands {strands} width={w} area={el?.parentElement ?? undefined} />{/if}</span>

<style>
  .wi {
    position: absolute;
    inset: 0;
    pointer-events: none;
  }
</style>
