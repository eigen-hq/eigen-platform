<script lang="ts">
  // The week as a picture (E-552, the design's weekPic): seven days side by
  // side, the night on top and the evening below. A ring is an agent's
  // change, a dot a person's; what the filter leaves out fades. A day is a
  // button that narrows the list to it.
  import { clusters, type Day, type Mark } from "../../lib/weeklog";

  // plan: what is planned for the next days, one more column at the right, its marks dashed rings.
  // unit: what a mark is; a week of tasks is the agent's alone, so it needs no key.
  let { days, picked = "", onpick, plan, unit = "change", counts }: { days: Day[]; picked?: string; onpick: (key: string) => void; plan?: Mark[]; unit?: "change" | "task"; /** How many changes each made, for the key. */ counts?: { agents: number; people: number } } = $props();
  const now = new Date();
  const nowAt = ((now.getHours() + now.getMinutes() / 60) / 24) * 100;
  // Where a day is too narrow for marks side by side, a crowd is its number.
  let w = $state(0);
  const narrow = $derived(w > 0 && w < 440);
  // A number is taller than a mark, so it gathers more of the day.
  const near = $derived(narrow ? 4 : undefined);
  // A cluster shows as many marks as its day has room for; the rest is a count beside them.
  const MAX = $derived(Math.max(2, Math.min(4, Math.floor((w / (days.length + 2) - 44) / 12))));
  // A mark at midnight or late in the evening stays whole inside its day.
  const top = (h: number) => `clamp(6px, ${((h / 24) * 100).toFixed(1)}%, calc(100% - 8px))`;
</script>

<div class="wkp" bind:clientWidth={w} role="group" aria-label="The week by day and time of day" style:--n={days.length + (plan?.length ? 1 : 0)}>
  <div class="wk-ax" aria-hidden="true"><span data-h="0">Night</span><span data-h="6">Morning</span><span data-h="12">Afternoon</span><span data-h="18">Evening</span></div>
  {#each days as d (d.key)}
    <button type="button" class="wk-c" class:now={d.today} class:on={picked === d.key} aria-pressed={picked === d.key} title="{d.title}: {d.hits} {d.hits === 1 ? unit : `${unit}s`}" aria-label="{d.title}: {d.hits} {d.hits === 1 ? unit : `${unit}s`}" onclick={() => onpick(picked === d.key ? "" : d.key)}>
      <span class="wk-b" style:--nw={d.today ? `${nowAt}%` : undefined}>
        {#each clusters(d.marks, near) as g, gi (gi)}
          {@const shown = narrow && g.length > 2 ? [] : g.slice(0, MAX)}
          {#each shown as m, j (j)}
            <i class="wk-m {m.agent ? 'ag' : 'hu'}" class:off={!m.hit} style:top={top(g[0]!.hour)} style:--o={j - (shown.length - 1) / 2} title={m.text}></i>
          {/each}
          {#if !shown.length}<b class="wk-n all" class:off={!g.some((m) => m.hit)} style:top={top(g[0]!.hour)}>{g.length}</b>{:else if g.length > MAX}<b class="wk-n" style:top={top(g[0]!.hour)}>+{g.length - MAX}</b>{/if}
        {/each}
        {#if d.today}<i class="wk-now" style:top="{nowAt}%"></i>{/if}
      </span>
      <span class="wk-l">{d.label}</span>
    </button>
  {/each}
  {#if plan?.length}
    {@const hits = plan.filter((m) => m.hit).length}
    <button type="button" class="wk-c fut" class:on={picked === "plan"} aria-pressed={picked === "plan"} title="Planned: {hits} of {plan.length}" aria-label="Planned: {hits} of {plan.length}" onclick={() => onpick(picked === "plan" ? "" : "plan")}>
      <span class="wk-b">
        {#each clusters(plan, near) as g, gi (gi)}
          {@const shown = narrow && g.length > 2 ? [] : g.slice(0, MAX)}
          {#each shown as m, j (j)}
            <i class="wk-m pl" class:off={!m.hit} style:top={top(g[0]!.hour)} style:--o={j - (shown.length - 1) / 2} title={m.text}></i>
          {/each}
          {#if !shown.length}<b class="wk-n all" class:off={!g.some((m) => m.hit)} style:top={top(g[0]!.hour)}>{g.length}</b>{:else if g.length > MAX}<b class="wk-n" style:top={top(g[0]!.hour)}>+{g.length - MAX}</b>{/if}
        {/each}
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
    background: linear-gradient(to bottom, var(--tint2) 0 25%, var(--tint-ink) 25%);
    transition: box-shadow var(--d1) var(--ease);
  }
  .wk-c:hover .wk-b,
  .wk-c:focus-visible .wk-b {
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .wk-c.on .wk-b {
    box-shadow: inset 0 0 0 1.5px var(--ink);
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
    border-top: 1.5px solid var(--ink);
    z-index: 1;
  }
  .wk-m {
    position: absolute;
    left: calc(50% - 5px + var(--o, 0) * 12px);
    width: 10px;
    height: 10px;
    margin-top: -4px;
    border-radius: 50%;
    box-sizing: border-box;
    z-index: 2;
    display: block;
  }
  .wk-m.hu {
    background: var(--ink);
  }
  .wk-m.ag {
    background: linear-gradient(45deg, var(--g1), var(--g2), var(--g3), var(--g4));
    -webkit-mask: radial-gradient(farthest-side, transparent calc(100% - 2.6px), #000 calc(100% - 2.1px));
    mask: radial-gradient(farthest-side, transparent calc(100% - 2.6px), #000 calc(100% - 2.1px));
  }
  .wk-m.pl {
    border: 1.5px dashed var(--t2);
    background: none;
  }
  .wk-c.fut .wk-l {
    font-style: italic;
  }
  .wk-m.off {
    opacity: 0.16;
  }
  .wk-n {
    position: absolute;
    right: 4px;
    margin-top: -5px;
    line-height: 12px;
    font-size: var(--t-micro);
    font-weight: 600;
    color: var(--t2);
    z-index: 2;
  }
  /* The line of now runs behind a count, not through it. */
  .wk-c.now .wk-n:not(.all) {
    padding: 0 2px;
    border-radius: 4px;
    background: var(--bg-page);
  }
  .wk-n.all {
    right: auto;
    left: 50%;
    min-width: 18px;
    margin-top: -5px;
    padding: 0 4px;
    border-radius: var(--r-pill);
    background: var(--ink);
    color: var(--bg-page);
    line-height: 14px;
    text-align: center;
    transform: translateX(-50%);
  }
  .wk-n.all.off {
    opacity: 0.16;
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
      left: calc(50% - 4px + var(--o, 0) * 9px);
      width: 8px;
      height: 8px;
    }
  }
</style>
