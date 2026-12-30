<script lang="ts">
  // How the agents' work went (E-772): what it was for, as strings of light
  // lit as far as it helped, what it cost, and what did not help, each a
  // step away from its conversation.
  import type { components } from "../../lib/api/schema";
  import { quoted } from "../../lib/onboard";
  import { plain } from "../../lib/prose";
  import { task as line, type Task } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Icon from "@cell/ui/Icon.svelte";
  import Details from "../../ds/page/Details.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import { missedOf, purpose, signOf } from "./team";
  import { pretty } from "./words";

  type Report = components["schemas"]["AIReport"];
  let { report, tasks, title }: { report: Report; tasks: Task[]; title: (app: string) => string } = $props();
  const FEW = 3;
  let every = $state(false);

  const cents = (v: number) => new Intl.NumberFormat("en", { style: "currency", currency: report.currency, maximumFractionDigits: v !== 0 && Math.abs(v) < 10 ? 2 : 0 }).format(v);
  /** An amount below a cent still says that it cost something. */
  const money = (v: number) => (v > 0 && v < 0.01 ? `under ${cents(0.01)}` : cents(v));
  // What ended by itself: one under way or stopped says nothing yet.
  const ended = (x: { tasks: number; open: number; stopped: number }) => x.tasks - x.open - x.stopped;
  const took = (s: number) => (s < 90 ? plural(Math.max(1, Math.round(s)), "second") : s < 5400 ? `${Math.round(s / 60)} minutes` : `${Math.round(s / 3600)} hours`);
  const each = $derived(ended(report) ? report.spent / report.tasks : 0);
  const name = (m: Report["missed"][number]) => {
    const t = tasks.find((x) => x.name === m.task);
    return t ? line(t, title(m.app)) : m.app ? `${purpose(m.kind)}: ${title(m.app)}` : purpose(m.kind);
  };
  const said = (m: Report["missed"][number]) => {
    const words = plain(m.said).split("\n")[0]!.trim();
    if (m.why === "down") return words ? quoted([words]) : "Someone said the answer did not help.";
    return words || "It could not finish.";
  };
  const missed = $derived(every ? report.missed : report.missed.slice(0, FEW));
</script>

{#if ended(report)}<div class="all"><Bar pct={(report.helped / ended(report)) * 100} label="{report.helped} of {ended(report)} helped" /></div>{/if}
{#if missed.length}
  <h3 class="lg-d">What did not help</h3>
  {#each missed as m (m.task)}
    <a class="ms" href="/agents/{encodeURIComponent(m.task)}">
      <span class="tx"><b>{name(m)}</b><small>{said(m)}</small></span>
      <time datetime={m.at}>{ago(m.at)}</time>
    </a>
  {/each}
  {#if report.missed.length > FEW}<p class="small more"><button type="button" class="lk" onclick={() => (every = !every)}>{every ? "Show fewer" : `${report.missed.length - FEW} more`}</button></p>{/if}
{:else if missedOf(report) === 0 && ended(report)}
  <p class="small">Nothing went wrong.</p>
{/if}

<Details>
<div class="sums">
  <div><b>{money(report.spent)}</b><span>in {plural(report.days, "day")}{report.spent ? `, about ${money(each)} a task` : ""}</span></div>
  {#if report.seconds}<div><b>{took(report.seconds)}</b><span>for a usual task</span></div>{/if}
  {#if report.up + report.down}<div><b>{report.up} of {report.up + report.down}</b><span>rated answers were good</span></div>{/if}
</div>
{#if report.unpriced.length}<p class="small">I guess what {report.unpriced.map(pretty).join(", ")} {report.unpriced.length === 1 ? "costs" : "cost"}, rather high. <a class="lk" href="/ai">Set one ›</a></p>{/if}

<ul class="for">
  {#each report.purposes as p, i (p.kind)}
    {@const n = ended(p)}
    <li style:--i={i}>
      <span class="ic"><Icon name={signOf(p.kind)} size={19} /></span>
      <span class="nm"><b>{purpose(p.kind)}</b><small>{n ? (p.helped === n ? (n === 1 ? "One, and it helped" : `All ${n} helped`) : `${p.helped} of ${n} helped`) : p.open ? "Still under way" : "Stopped"}{p.open && n ? `, ${p.open} under way` : ""}</small></span>
      <span class="br"><Bar pct={n ? (p.helped / n) * 100 : 0} label="{purpose(p.kind)}: {p.helped} of {n} helped" /></span>
      <span class="mn"><b>{money(p.spent)}</b><small>{plural(p.tasks, "task")}</small></span>
    </li>
  {/each}
</ul>

{#if report.traces.length}
  <p class="small steps">Every answer step by step: {#each report.traces as t, i (t.app)}{i ? ", " : ""}<a class="lk" href="/apps/{encodeURIComponent(t.app)}">{title(t.app)} ›</a>{/each}{report.traces.some((t) => !t.last) ? " The first ones arrive within a few minutes." : ""}</p>
{/if}
</Details>

<style>
  .steps { margin-top: 12px; }
  .all {
    margin: var(--s2) 0 var(--s5);
  }
  .sums {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s4) var(--s6);
    margin: var(--s4) 0 var(--s5);
  }
  .sums div {
    display: grid;
    gap: 2px;
  }
  .sums b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-d);
    font-variant-numeric: tabular-nums;
  }
  .sums span,
  small,
  time {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .for {
    display: grid;
    gap: 4px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .for li {
    display: grid;
    grid-template-columns: 40px minmax(130px, 1fr) minmax(0, 2fr) 84px;
    align-items: center;
    gap: 14px;
    padding: 8px 0;
  }
  .ic {
    width: 40px;
    height: 40px;
    border-radius: 9px;
    display: grid;
    place-items: center;
    background: var(--bg-page);
  }
  .nm,
  .mn {
    display: grid;
    min-width: 0;
  }
  .nm b,
  .mn b,
  .tx b {
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .mn {
    text-align: right;
  }
  .lg-d {
    padding-top: var(--s5);
  }
  .ms {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: baseline;
    gap: 14px;
    margin: 0 -12px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    color: inherit;
  }
  .ms:hover {
    background: var(--tint-ink);
  }
  .tx {
    min-width: 0;
  }
  .tx b {
    display: block;
    overflow-wrap: anywhere;
  }
  .tx small {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
  }
  .more {
    margin-top: var(--s3) !important;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .for li {
      animation: rise 0.4s var(--ease) calc(var(--i) * 50ms) backwards;
    }
  }
  @container sec (max-width: 560px) {
    .for li {
      grid-template-columns: 40px minmax(0, 1fr) auto;
      row-gap: 6px;
    }
    .br {
      grid-column: 2 / -1;
      grid-row: 2;
    }
  }
</style>
