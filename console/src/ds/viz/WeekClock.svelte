<script lang="ts">
  // The week as a picture (E-552, E-587): seven days side by side, the night
  // on top and the evening below, a light for each change. An agent's has
  // color, a person's is white; many at one time move close together, and
  // where that is too close their number stands there. What the filter leaves
  // out fades. A day is a button that narrows the list.
  import { theme } from "@cell/ui/theme";
  import { plural } from "../../lib/text";
  import { clusters, type Day, type Mark } from "../../lib/weeklog";

  // plan: what is planned for the next days, one more column at the right, its lights still out.
  // unit: what a mark is; a week of tasks is the agent's alone, so it needs no key.
  let { days, picked = "", onpick, plan, unit = "change", counts }: { days: Day[]; picked?: string; onpick: (key: string) => void; plan?: Mark[]; unit?: "change" | "task"; /** How many changes each made, for the key. */ counts?: { agents: number; people: number } } = $props();
  const did = (n: number) => (unit === "task" ? plural(n, "task") : plural(n, "change"));
  const now = new Date();
  const nowAt = ((now.getHours() + now.getMinutes() / 60) / 24) * 100;
  let w = $state(0);
  const narrow = $derived(w > 0 && w < 440);
  // How far two lights of one time stand apart: side by side while the day has room, then closer.
  const room = $derived(w / (days.length + (plan?.length ? 1 : 0) + (narrow ? 0.4 : 0.7)) - 20);
  const apart = (n: number) => Math.min(11, room / Math.max(1, n - 1));
  // A mark at midnight or late in the evening stays whole inside its day.
  const top = (h: number) => `clamp(6px, ${((h / 24) * 100).toFixed(1)}%, calc(100% - 8px))`;
</script>

{#snippet lights(marks: Mark[], c?: string)}
  {#each clusters(marks, narrow ? 4 : undefined) as g, gi (gi)}
    {#if apart(g.length) < 4}<b class="wk-n" class:off={!g.some((m) => m.hit)} style:top={top(g[0]!.hour)} style:--c={c} data-i={g.length}></b>{:else}{#each g as m, j (j)}<i class="wk-m" class:ag={m.agent && marks !== plan} class:hu={!m.agent && marks !== plan} class:pl={marks === plan} class:off={!m.hit} style:top={top(g[0]!.hour)} style:--x="{(j - (g.length - 1) / 2) * apart(g.length)}px" style:--c={c} title={m.text}></i>{/each}{/if}
  {/each}
{/snippet}

<div class="wkp" bind:clientWidth={w} role="group" aria-label="The week by day and time of day" style:--n={days.length + (plan?.length ? 1 : 0)}>
  <div class="wk-ax" aria-hidden="true"><span data-h="0">Night</span><span data-h="6">Morning</span><span data-h="12">Afternoon</span><span data-h="18">Evening</span></div>
  {#each days as d, i (d.key)}
    <button type="button" class="wk-c" class:now={d.today} class:on={picked === d.key} aria-pressed={picked === d.key} title="{d.title}: {did(d.hits)}" aria-label="{d.label}{d.label === d.title ? '' : d.title.replace(/^\S+/, '')}: {did(d.hits)}" onclick={() => onpick(picked === d.key ? "" : d.key)}>
      <span class="wk-b" style:--nw={d.today ? `${nowAt}%` : undefined}>
        {@render lights(d.marks, theme.level ? theme.ramp((0.45 * i) / Math.max(1, days.length - 1)) : undefined)}
        {#if d.today}<i class="wk-now" style:top="{nowAt}%"></i>{/if}
      </span>
      <span class="wk-l">{d.label}</span>
    </button>
  {/each}
  {#if plan?.length}
    {@const hits = plan.filter((m) => m.hit).length}
    <button type="button" class="wk-c fut" class:on={picked === "plan"} aria-pressed={picked === "plan"} title="Planned: {hits} of {plan.length}" aria-label="{narrow ? 'Next' : 'Planned'}: {hits} of {plan.length} planned" onclick={() => onpick(picked === "plan" ? "" : "plan")}>
      <span class="wk-b">
        {@render lights(plan)}
      </span>
      <span class="wk-l">{narrow ? "Next" : "Planned"}</span>
    </button>
  {/if}
</div>
{#if unit === "change"}
  <div class="wk-k"><span><i class="wk-m ag"></i>Agents {#if counts}<b>{counts.agents}</b>{/if}</span><span><i class="wk-m hu"></i>People {#if counts}<b>{counts.people}</b>{/if}</span>{#if plan?.length}<span><i class="wk-m pl"></i>Planned <b>{plan.filter((m) => m.hit).length}</b></span>{/if}</div>
{/if}

<style>
  .wkp {
    display: grid;
    grid-template-columns: auto repeat(var(--n, 7), minmax(0, 1fr));
    gap: 0 4px;
    margin-top: var(--s4);
  }
  .wk-ax {
    display: grid;
    grid-template-rows: repeat(4, 1fr);
    height: 156px;
    font-size: var(--t-micro);
    color: var(--mute);
    padding-right: 8px;
  }
  .wk-ax span {
    align-self: center;
    white-space: nowrap;
  }
  .wk-c {
    appearance: none;
    border: 0;
    background: none;
    padding: 0;
    margin: 0;
    font: inherit;
    color: inherit;
    cursor: pointer;
    display: grid;
    grid-template-rows: 156px auto;
    gap: 6px;
    min-width: 0;
    outline: 0;
  }
  .wk-b {
    position: relative;
    border-radius: var(--r-sm);
    overflow: hidden;
    background: linear-gradient(to bottom, var(--tint2), var(--tint-ink) 40%);
    transition: box-shadow var(--d1) var(--ease);
  }
  .wk-c:hover .wk-b,
  .wk-c:focus-visible .wk-b {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .wk-c.on .wk-b {
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--ink) 55%, transparent);
  }
  .wk-l {
    font-size: var(--t-micro);
    color: var(--mute);
    text-align: center;
    white-space: nowrap;
  }
  .wk-c.now .wk-l,
  .wk-c.on .wk-l {
    color: var(--ink);
    font-weight: 600;
  }
  .wk-c.now .wk-b::after {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: var(--nw);
    bottom: 0;
    background: var(--bg-page);
    opacity: 0.72;
  }
  .wk-now {
    position: absolute;
    left: 0;
    right: 0;
    height: 2px;
    background: linear-gradient(90deg, transparent, var(--ink) 20% 80%, transparent);
    opacity: 0.7;
    z-index: 1;
  }
  .wk-m {
    position: absolute;
    left: calc(50% - 4px + var(--x, 0px));
    width: 8px;
    height: 8px;
    margin-top: -4px;
    border-radius: 50%;
    box-sizing: border-box;
    z-index: 2;
    display: block;
    background: var(--c, var(--ink));
    box-shadow: 0 0 7px color-mix(in oklch, var(--c, transparent) 55%, transparent);
  }
  .wk-m.hu {
    z-index: 3;
    background: var(--ink);
    box-shadow: 0 0 7px color-mix(in oklch, var(--ink) 45%, transparent);
  }
  .wk-m.ag {
    background: var(--c, linear-gradient(90deg, var(--g1), var(--g2)));
  }
  /* Without color an agent's light is a ring. */
  :global(:root:not([data-lv])) .ag {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .wk-m.pl {
    background: color-mix(in oklch, var(--ink) 22%, transparent);
  }
  .wk-c.fut .wk-l {
    font-style: italic;
  }
  .wk-m.off,
  .wk-n.off {
    opacity: 0.16;
  }
  .wk-n {
    position: absolute;
    left: 50%;
    z-index: 3;
    min-width: 20px;
    margin-top: -5px;
    padding: 0 4px;
    border-radius: var(--r-pill);
    background: var(--c, var(--ink));
    box-shadow: 0 0 9px color-mix(in oklch, var(--c, transparent) 55%, transparent);
    color: var(--bg-page);
    font-size: var(--t-micro);
    font-weight: 600;
    line-height: 14px;
    text-align: center;
    translate: -50% 0;
  }
  .wk-k {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    align-items: center;
    margin-top: var(--s3);
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .wk-k span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .wk-k .wk-m {
    position: static;
    margin: 0;
  }
  .wk-k b {
    font-weight: 600;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  @container sec (max-width: 520px) {
    .wk-ax {
      padding-right: 4px;
    }
    .wk-ax span {
      font-size: 0;
      align-self: start;
      justify-self: end;
      line-height: 1;
    }
    .wk-ax span::before {
      content: attr(data-h);
      font-size: var(--t-micro);
    }
    .wk-m {
      left: calc(50% - 3px + var(--x, 0px));
      width: 6px;
      height: 6px;
    }
  }
</style>
