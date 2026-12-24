<script lang="ts">
  // The map in small, on Start (E-584): the apps above, the services they
  // use below, and between them the same living strings as on the map. The
  // pointer plucks them from anywhere on the tile. Decoration of a door, so
  // hidden from screen readers; the tile's words say where it leads.
  import type { Mark } from "../../lib/logos";
  import { icons, type IconName } from "@cell/ui/icons";
  import Strands from "./Strands.svelte";
  import type { Strand } from "./strings";

  let { apps, services, links }: { apps: { title: string; mark?: Mark; down: boolean }[]; services: IconName[]; links: [number, number][] } = $props();
  const W = 330, H = 168, T = 20;
  let box = $state<HTMLElement>();
  const area = $derived(box?.closest<HTMLElement>(".cw") ?? box);
  const step = $derived(Math.min(27, (W - T - 6) / Math.max(1, apps.length - 1)));
  const ax = (i: number) => W / 2 + (i - (apps.length - 1) / 2) * step;
  const sx = (j: number) => W / 2 + (j - (services.length - 1) / 2) * 62;
  const hex = (m?: Mark) => (m && "hex" in m ? m.hex : undefined);
  // A grey or black brand draws in the look's gradient.
  const color = (m?: Mark) => {
    const h = hex(m), v = h && [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16));
    return v && Math.max(...v) - Math.min(...v) > 38 ? `#${h}` : undefined;
  };
  const strands = $derived(
    links.map(([a, s], k): Strand => {
      const on = links.filter((l) => l[1] === s), at = on.findIndex((l) => l[0] === a), x = sx(s) + (at - (on.length - 1) / 2) * Math.min(3, 26 / on.length);
      return { id: `${k}`, d: `M${ax(a)} ${T + 10} C${ax(a)} ${H * 0.55} ${x} ${H * 0.45} ${x} ${H - 38}`, color: color(apps[a]!.mark), flow: apps[a]!.down ? 0 : 0.34, both: true, look: apps[a]!.down ? "cut" : undefined };
    }),
  );
</script>

<div class="mm" bind:this={box} aria-hidden="true">
  <Strands {strands} width={W} {area} reach={110} />
  <svg viewBox="0 0 {W} {H}">
    {#each apps as a, i (i)}
      {@const m = a.mark}
      <g transform="translate({ax(i) - T / 2} 6)" class:down={a.down}>
        <rect width={T} height={T} rx="5.5" style:fill={m && "hex" in m ? `#${m.hex}` : m ? "var(--white)" : "var(--app-mono)"} />
        {#if m && "path" in m}<svg x={T * 0.22} y={T * 0.22} width={T * 0.56} height={T * 0.56} viewBox="0 0 24 24"><path class="w" d={m.path} /></svg>
        {:else if m && "url" in m}<image href={m.url} x={T * 0.17} y={T * 0.17} width={T * 0.66} height={T * 0.66} />
        {:else}<text x={T / 2} y={T * 0.68} text-anchor="middle">{a.title.slice(0, 1).toUpperCase()}</text>{/if}
      </g>
    {/each}
    {#each services as s, j (s)}
      <rect class="ds" x={sx(j) - 19} y={H - 37} width="38" height="31" rx="11" />
      <svg x={sx(j) - 8.5} y={H - 30} width="17" height="17" viewBox="0 0 256 256"><path class="icn" d={icons[s]} /></svg>
    {/each}
  </svg>
</div>

<style>
  .mm {
    position: relative;
    width: 100%;
    aspect-ratio: 330 / 168;
    align-self: center;
  }
  svg {
    position: relative;
    display: block;
    width: 100%;
    height: 100%;
  }
  .w {
    fill: var(--white);
  }
  text {
    font: 700 10px var(--font);
    fill: var(--white);
  }
  .down {
    opacity: 0.4;
  }
  .ds {
    fill: var(--bg-page);
    stroke: var(--hl);
  }
  .icn {
    fill: var(--ink);
  }
</style>
