<script lang="ts">
  // How many people use each app, from most to fewest: a bar each with the
  // number over it and the app's logo under it. A pale bar is one hardly
  // anyone uses; each bar opens its app.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";

  let { apps, label }: { apps: { title: string; mark?: Mark; n: number; low: boolean; href: string; note: string }[]; label: string } = $props();
  const top = $derived(Math.max(1, ...apps.map((a) => a.n)));
</script>

<div class="uch" role="group" aria-label={label} style:--n={apps.length}>
  {#each apps as a, i (i)}
    <a href={a.href} class:lo={a.low} title="{a.title}: {a.note}" aria-label="{a.title}: {a.note}">
      <em>{a.n}</em><i style:height="{Math.round(3 + (a.n / top) * 52)}px" style:--j={i}></i><AppIcon title={a.title} mark={a.mark} size={24} />
    </a>
  {/each}
</div>

<style>
  .uch {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    align-items: end;
    gap: 2px;
    margin: var(--s4) 0 8px;
    height: 104px;
    overflow-x: auto;
  }
  a {
    display: grid;
    justify-items: center;
    align-content: end;
    gap: 4px;
    height: 100%;
    min-width: 28px;
    padding: 0 0 2px;
    border-radius: var(--r-sm);
    color: inherit;
    text-decoration: none;
    transition: background var(--d1) var(--ease);
  }
  a:hover,
  a:focus-visible {
    background: var(--tint-ink);
  }
  em {
    font-style: normal;
    font-size: var(--t-micro);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  i {
    display: block;
    width: 8px;
    border-radius: var(--r-xs);
    background: var(--viz);
    transform-origin: 50% 100%;
    animation: growy 0.5s calc(0.2s + var(--j) * 30ms) var(--ease) both;
  }
  .lo i {
    background: color-mix(in oklch, var(--ink) 22%, transparent);
  }
  .lo em {
    color: var(--mute);
  }
</style>
