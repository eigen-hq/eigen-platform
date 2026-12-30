<script lang="ts">
  // The move to a new server as it is (E-1864): this server with its apps,
  // the new one with a free place for each, and what is saved going over.
  import { untrack } from "svelte";
  import type { Mark } from "../../lib/logos";
  import Diorama, { type Top } from "../../ds/viz/Diorama.svelte";
  import { groundOf } from "../../ds/viz/tile";
  import { lying, TURN } from "../../ds/viz/view";
  import Along from "./Along.svelte";
  import { shiftAt, UP } from "./shiftplan";

  let { apps, says, note, part }: { apps: { title: string; mark?: Mark }[]; says: string; note: string; /** How much went over, 0 to 1, once it moves. */ part?: number } = $props();

  let wide = $state(0);
  const shown = $derived(apps.length > 9 ? apps.slice(0, 8) : apps);
  const keys = $derived([...shown.map((_, i) => `${i}`), ...(apps.length > 9 ? ["more"] : [])]);
  const l = $derived(wide ? shiftAt(wide, keys) : undefined);
  const gone = $derived(Math.floor((part ?? 0) * keys.length));
  let last = 0;
  const scene = $derived.by(() => {
    if (!l) return undefined;
    const were = untrack(() => Math.min(last, gone));
    last = gone;
    return { l, tints: keys.map((_, i) => (shown[i] ? groundOf(shown[i].title, shown[i].mark) : "var(--app-mono)")), gone, were, runs: part !== undefined };
  });
  const tops = $derived(l ? keys.map((key, i): Top => ({ key, size: l.tile, /* Saved for there, and not there yet. */ dim: i < gone, ...(shown[i] ? { mark: shown[i].mark, title: shown[i].title } : { text: `+${apps.length - 8}` }) })) : []);
  const flat = (x: number) => lying(TURN, x - l!.a / 2 + 8 * l!.k, -UP * l!.k, l!.b / 2 + 5 * l!.k, l!.width / 2, l!.high / 2);
</script>

<div class="shift" bind:clientWidth={wide} style:height="{l?.high ?? 280}px">
  {#if l && scene}
    <Diorama label="{says} and {note} go from this server to the new one" high={l.high} data={scene} kind="shift" {tops} firm lift={0}>
      {#snippet otherwise()}<Along {apps} {says} {note} ready={part !== undefined} to={{ icons: ["server"], label: "The new server" }} />{/snippet}
    </Diorama>
    <span class="on" style:--k={Math.max(0.72, l.k)} style:transform={flat(l.from)} aria-hidden="true"><b>This server</b></span>
    <span class="on" style:--k={Math.max(0.72, l.k)} style:transform={flat(l.to)} aria-hidden="true"><b>The new server</b></span>
  {/if}
</div>

<style>
  .shift {
    position: relative;
  }
  .on {
    position: absolute;
    left: 0;
    top: 0;
    padding: 0.2em 0;
    transform-origin: 0 0;
    font-size: calc(13px * var(--k));
    line-height: 1.2;
    white-space: nowrap;
    pointer-events: none;
  }
  .on b {
    font-weight: 600;
  }
</style>
