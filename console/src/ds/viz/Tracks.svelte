<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  import type { Mark } from "../../lib/logos";
  /** What was changed on a day: an app by its logo, or a sign for what is none. */
  export type Piece = { key: string; title: string; mark?: Mark; icon?: IconName; /** Someone's own assistant. */ face?: boolean; n: number; bad: number };
  export type TrackDay = { key: string; label: string; title: string; today?: boolean; plan?: boolean; agents: Piece[]; people: Piece[] };
</script>

<script lang="ts">
  // The week as one track per app (E-1795): each change is a block on its
  // day, so a stack is as high as the number, the agents' in the look's
  // color, people's in ink, one that did not work in amber on top. An app, a
  // day or a stack narrows the list under it.
  import Icon from "@cell/ui/Icon.svelte";
  import { plural } from "../../lib/text";
  import AppIcon from "../AppIcon.svelte";

  let { days, day = "", piece = "", who = "all", onpick, label, sums }: { days: TrackDay[]; /** The picked day and app. */ day?: string; piece?: string; /** Whose changes the list shows. */ who?: "all" | "ag" | "pp"; onpick: (day: string, piece: string) => void; label: string; sums: { agents: number; people: number; bad: number } } = $props();

  type Cell = { d: TrackDay; agents: number; people: number; bad: number; n: number };
  type Track = { p: Piece; cells: Cell[]; n: number };
  const tracks = $derived.by((): Track[] => {
    const by = new Map<string, Piece>();
    for (const d of days) for (const p of [...d.agents, ...d.people]) if (!by.has(p.key)) by.set(p.key, p);
    return [...by.values()]
      .map((p) => {
        const cells = days.map((d) => {
          const a = d.agents.find((x) => x.key === p.key), h = d.people.find((x) => x.key === p.key);
          const agents = who === "pp" ? 0 : (a?.n ?? 0), people = who === "ag" ? 0 : (h?.n ?? 0);
          return { d, agents, people, bad: (agents ? a!.bad : 0) + (people ? h!.bad : 0), n: agents + people };
        });
        return { p, cells, n: cells.reduce((n, c) => n + (c.d.plan ? c.n / 100 : c.n), 0) };
      })
      .filter((t) => t.n)
      .sort((x, y) => y.n - x.n);
  });
  const ROWS = 8;
  let all = $state(false);
  const shown = $derived(all || tracks.length <= ROWS + 1 ? tracks : tracks.slice(0, ROWS));
  const rest = $derived(tracks.length - shown.length);

  // A stack holds this many; a higher one says its number.
  const HIGH = 5;
  const blocks = (c: Cell) => {
    const list = [...Array<string>(Math.max(0, c.n - c.bad)).keys()].map((i) => (i < c.agents - Math.min(c.bad, c.agents) ? "ag" : "pp"));
    const room = Math.max(0, HIGH - Math.min(c.bad, 2));
    return [...(list.length > room ? list.filter((_, i) => i % Math.ceil(list.length / room) === 0) : list), ...Array<string>(Math.min(c.bad, 2)).fill("bad")];
  };
  const what = (t: Track, c: Cell) => `${t.p.title}, ${c.d.title}: ${c.d.plan ? `${c.n} planned` : plural(c.n, "change")}${c.bad ? `, ${c.bad} did not work` : ""}`;
</script>

<ul class="key">
  {#if who !== "pp"}<li><i class="ag"></i>Agents <b>{sums.agents}</b></li>{/if}
  {#if who !== "ag"}<li><i class="pp"></i>People <b>{sums.people}</b></li>{/if}
  {#if sums.bad}<li><i class="bad"></i>Did not work <b>{sums.bad}</b></li>{/if}
</ul>
<div class="tr" role="group" aria-label={label} style:--n={days.length}>
  {#each shown as t, i (t.p.key)}
    <div class="row" class:off={!!piece && piece !== t.p.key} style:--i={i}>
      <button type="button" class="app" aria-pressed={piece === t.p.key && !day} onclick={() => (piece === t.p.key && !day ? onpick("", "") : onpick("", t.p.key))}>
        {#if t.p.icon}<span class="sg"><Icon name={t.p.icon} size={16} /></span>{:else}<AppIcon title={t.p.title} mark={t.p.mark} face={t.p.face} size={28} />{/if}<span>{t.p.title}</span>
      </button>
      {#each t.cells as c, k (c.d.key)}
        {#if c.n}
          <button type="button" class="c" class:plan={c.d.plan} class:off={!!day && day !== c.d.key} aria-pressed={day === c.d.key && piece === t.p.key} aria-label={what(t, c)} title={what(t, c)} style:--k={k / Math.max(1, days.length - 1)} onclick={() => (day === c.d.key && piece === t.p.key ? onpick("", "") : onpick(c.d.key, t.p.key))}>
            {#if c.n > HIGH}<b>{c.n}</b>{/if}{#each blocks(c).reverse() as b, j (j)}<i class={b}></i>{/each}
          </button>
        {:else}<span class="c no"></span>{/if}
      {/each}
    </div>
  {/each}
  <div class="row days">
    <span>{#if rest || all}<button type="button" class="lk" onclick={() => (all = !all)}>{rest ? `${rest} more` : "Show fewer"}</button>{/if}</span>
    {#each days as d (d.key)}<button type="button" class="d" class:on={day === d.key} class:now={d.today} aria-pressed={day === d.key} title={d.title} onclick={() => onpick(day === d.key && !piece ? "" : d.key, "")}>{d.label}</button>{/each}
  </div>
</div>

<style>
  .key {
    display: flex;
    flex-wrap: wrap;
    gap: 4px var(--s4);
    margin: var(--s3) 0 var(--s2);
    padding: 0;
    list-style: none;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .key li {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .key b {
    font-weight: 600;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  .tr {
    flex: 1;
    display: flex;
    flex-direction: column;
  }
  .row {
    display: grid;
    grid-template-columns: minmax(120px, 172px) repeat(var(--n), minmax(0, 1fr));
    flex: 1;
    min-height: 56px;
    max-height: 84px;
    border-bottom: 1px solid var(--hl);
    transition: opacity var(--d2) var(--ease);
  }
  .off {
    opacity: 0.22;
  }
  .app,
  .c {
    border: 0;
    background: none;
    color: var(--ink);
  }
  .app {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    padding: 0 8px 0 0;
    font-size: var(--t-sm);
    font-weight: 500;
    text-align: left;
  }
  .app span:last-child {
    overflow: hidden;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }
  .sg {
    display: grid;
    place-items: center;
    flex: none;
    width: 28px;
    height: 28px;
    border-radius: 8px;
    background: var(--tint2);
  }
  .c {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: flex-end;
    gap: 2px;
    padding: 0 0 5px;
    border-radius: 6px 6px 0 0;
    transition:
      background var(--d1) var(--ease),
      opacity var(--d2) var(--ease);
  }
  button.c:hover,
  .c[aria-pressed="true"] {
    background: linear-gradient(0deg, var(--tint2), transparent);
  }
  i {
    display: block;
    width: min(32px, 70%);
    height: 7px;
    border-radius: 2.5px;
    background: var(--b);
    box-shadow:
      inset 0 1px 0 color-mix(in oklch, var(--b), white 38%),
      0 0 10px -2px color-mix(in oklch, var(--b) 45%, transparent);
  }
  .key i {
    width: 16px;
  }
  .ag {
    --b: var(--g2, var(--accent));
  }
  .pp {
    --b: color-mix(in oklch, var(--ink) 82%, var(--surface));
  }
  .bad {
    --b: var(--warn);
  }
  .plan i {
    background: none;
    box-shadow: inset 0 0 0 1.25px color-mix(in oklch, var(--b) 80%, transparent);
  }
  .c b {
    font-size: var(--t-micro);
    font-weight: 600;
    line-height: 1.1;
    font-variant-numeric: tabular-nums;
  }
  .days {
    flex: none;
    min-height: 40px;
    border: 0;
    align-items: center;
  }
  .days .lk {
    border: 0;
    background: none;
    padding: 4px 0;
    font-size: var(--t-sm);
  }
  .d {
    justify-self: center;
    height: 26px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    color: var(--mute);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .d:hover,
  .now {
    color: var(--ink);
    font-weight: 700;
  }
  .d.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  @media (prefers-reduced-motion: no-preference) {
    .tr i {
      animation: land 0.45s calc(var(--k) * 260ms + var(--i) * 24ms) cubic-bezier(0.3, 1.5, 0.5, 1) backwards;
    }
  }
  @keyframes land {
    from {
      opacity: 0;
      transform: translateY(-14px);
    }
  }
</style>
