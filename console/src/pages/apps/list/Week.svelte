<script lang="ts">
  // The last seven days as one line (E-552, E-577): whole where every app
  // answered, broken where one did not, and that app sits in the gap with
  // how long it was away.
  import type { Mark } from "../../../lib/logos";
  import { took } from "../../../lib/apps";
  import AppIcon from "../../../ds/AppIcon.svelte";

  let { days }: { days: { label: string; out: { title: string; mark?: Mark; href: string; s: number }[] }[] } = $props();
</script>

<ol class="ow" aria-label="Outages on each of the last seven days">
  {#each days as d, i (i)}
    <li class:bad={d.out.length} style:--j={i}>
      <span class="at">
        {#if d.out.length > 2}
          <span class="many">{#each d.out.slice(0, 8) as o (o.title)}<a href={o.href} aria-label="{d.label}: {o.title} could not be opened for {took(o.s)}" title="{o.title}, {took(o.s)}"><AppIcon title={o.title} mark={o.mark} size={18} /></a>{/each}{#if d.out.length > 8}<small>+{d.out.length - 8}</small>{/if}</span>
          <small>{took(d.out[0]!.s)}</small>
        {:else}{#each d.out as o (o.title)}<a href={o.href} aria-label="{d.label}: {o.title} could not be opened for {took(o.s)}" title="{o.title}, {took(o.s)}"><AppIcon title={o.title} mark={o.mark} size={30} /><small>{took(o.s)}</small></a>{/each}{/if}
      </span>
      <i></i>
      <em>{d.label}{#if !d.out.length}<span class="vh">: every app answered</span>{/if}</em>
    </li>
  {/each}
</ol>

<style>
  .ow {
    list-style: none;
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    margin: var(--s5) 0 0;
    padding: 0;
  }
  li {
    display: grid;
    grid-template-rows: 1fr auto auto;
    gap: 10px;
    min-height: 168px;
    text-align: center;
  }
  .at {
    display: grid;
    justify-items: center;
    align-content: end;
    gap: 6px;
  }
  a {
    display: grid;
    justify-items: center;
    gap: 4px;
    color: inherit;
    text-decoration: none;
    transition: transform var(--d2) var(--ease);
  }
  a:hover {
    transform: translateY(-3px);
  }
  .many {
    display: grid;
    grid-template-columns: repeat(3, 18px);
    justify-content: center;
    align-items: center;
    gap: 4px;
  }
  small {
    font-size: var(--t-micro);
    line-height: 1.2;
    color: var(--mute);
  }
  i {
    display: block;
    height: 6px;
    background: var(--viz);
    transform-origin: 0 50%;
  }
  li:first-child i {
    border-radius: 3px 0 0 3px;
  }
  li:last-child i {
    border-radius: 0 3px 3px 0;
  }
  .bad i {
    background: linear-gradient(90deg, var(--viz) 0 24%, transparent 0 76%, var(--viz) 0);
  }
  em {
    font-style: normal;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    i {
      animation: growx 0.3s calc(var(--j) * 70ms) var(--ease) both;
    }
    a {
      animation: pop 0.4s calc(0.3s + var(--j) * 70ms) var(--ease) backwards;
    }
  }
</style>
