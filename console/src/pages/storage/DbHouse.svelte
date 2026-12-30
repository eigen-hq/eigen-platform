<script lang="ts">
  // The databases as they stand (E-1760, E-1820): each server a plate, on it
  // every database as a drum, as large as its room and with as much light in
  // it as it holds, its app's logo on the lid. Under it the same as a list,
  // with the tools from outside that read there. Everything opens.
  import { sizeOf } from "../../lib/room";
  import { machineName, plural } from "../../lib/text";
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Diorama from "../../ds/viz/Diorama.svelte";
  import Lines from "../../ds/viz/Lines.svelte";
  import { groundOf } from "../../ds/viz/tile";
  import { seen } from "../../ds/viz/view";
  import { reach } from "./databases";
  import { boards, PLATE, type Barrel } from "./drumplan";
  import type { House, Housed } from "./housed";

  let { houses, named, logo, onopen }: { houses: House[]; named: (app: string) => string; logo: (app: string) => Mark | undefined; onopen: (app: string) => void } = $props();

  let wide = $state(0);
  const GAP = 32, FEW = "few";
  // Of many on one server the small ones stand together as one, until they are asked for.
  let all = $state<string[]>([]);
  const MOST = 6;
  const alone = (h: House) => (h.dbs.length <= MOST || all.includes(h.machine) ? h.dbs : h.dbs.slice(0, MOST - 1));
  const rest = (h: House) => h.dbs.slice(alone(h).length);
  const sum = (l: Housed[], f: (d: Housed) => number) => l.reduce((n, d) => n + f(d), 0);
  const says = (used: number | undefined, room: number) => (used === undefined ? `${sizeOf(room)} of room` : `${sizeOf(used)} of ${sizeOf(room)}`);
  const barrels = (h: House): Barrel[] => [
    ...alone(h).map((d) => ({ key: d.db.app, room: d.room, used: d.db.size ?? undefined })),
    // One of their middle size stands for the small ones.
    ...(rest(h).length ? [{ key: FEW, back: true, room: sum(rest(h), (d) => d.room) / rest(h).length, used: sum(rest(h), (d) => d.db.size ?? 0) / rest(h).length }] : []),
  ];
  // Side by side while each has room to be looked at; one alone has its list beside it.
  const cols = $derived(Math.max(1, Math.min(houses.length, 3, Math.floor((wide + GAP) / (290 + GAP)))));
  const beside = $derived(houses.length === 1 && wide >= 760);
  const room = $derived(beside ? wide * 0.56 : (wide - GAP * (cols - 1)) / cols);
  const plates = $derived(wide ? boards(houses.map(barrels), room - 34, beside ? 58 : 42) : []);
  const highs = $derived(plates.map((p) => Math.max(0, ...p.drums.map((d) => d.h))));
  const high = $derived(plates.length ? Math.ceil(seen(plates[0]!.a, plates[0]!.b, PLATE + Math.max(...highs)).h) + 40 : 0);
  let hot = $state<Record<string, string>>({});
  const pick = (h: House) => (key: string) => (key === FEW ? (all = [...all, h.machine]) : onopen(key));
  const nameOf = (h: House) => (h.machine ? machineName(h.machine) : "Your cell");
</script>

<div class="hs" class:beside bind:clientWidth={wide} style:--n={cols} style:--gap="{GAP}px" role="group" aria-label="Where the databases stand">
  {#each houses as h, i (h.machine)}
    {@const p = plates[i]}
    {@const used = sum(h.dbs, (d) => d.db.size ?? 0)}
    <section class="d" aria-label={nameOf(h)}>
      {#if p && !(phone.current && !h.dbs.length)}
        <Diorama label="{nameOf(h)}: {plural(h.dbs.length, 'database')}, {sizeOf(used)}" {high} data={{ board: p, colors: p.drums.map((x) => (x.key === FEW ? "var(--app-mono)" : groundOf(named(x.key), logo(x.key)))) }} load={() => import("./drums")} tops={p.drums.map((x) => ({ key: x.key, size: Math.round(x.r * 2), ...(x.key === FEW ? { text: `+${rest(h).length}` } : { mark: logo(x.key), title: named(x.key) }) }))} bind:hot={() => hot[h.machine] ?? "", (k) => (hot[h.machine] = k)} onpick={pick(h)} />
      {/if}
      <div>
        <svelte:element this={h.machine ? "a" : "div"} class="nm" href={h.machine ? `/machines/${h.machine}` : undefined}><b>{nameOf(h)}</b><small>{h.dbs.length ? `${plural(h.dbs.length, "database")}, ${sizeOf(used)}` : "no database of its own"}</small></svelte:element>
        <Lines
          items={[
            ...alone(h).map((d) => ({ key: d.db.app, title: named(d.db.app), mark: logo(d.db.app), value: says(d.db.size ?? undefined, d.room), warn: !!d.db.size && d.db.size >= d.room * 0.9 })),
            ...(rest(h).length ? [{ key: FEW, title: `${rest(h).length} smaller ones`, few: rest(h).length, value: sizeOf(sum(rest(h), (d) => d.db.size ?? 0)) }] : []),
          ]}
          bind:hot={() => hot[h.machine] ?? "", (k) => (hot[h.machine] = k)}
          onpick={pick(h)}
        >
          {#snippet more(key)}
            {@const d = h.dbs.find((x) => x.db.app === key)}
            {@const also = d?.users.filter((u) => u !== key) ?? []}
            {#if d && (also.length || d.tools.length)}
              <p class="also">
                {#each also as u (u)}<span><AppIcon title={named(u)} mark={logo(u)} size={16} />{named(u)}</span>{/each}
                {#each d.tools as t (t.name)}<span class:risk={t.write && t.public}><Icon name={t.public ? "globe" : "lan"} size={14} />{t.name} {reach(t)}</span>{/each}
              </p>
            {/if}
          {/snippet}
        </Lines>
        {#if h.second.length}
          <div class="two"><small>{plural(h.second.length, "second copy", "second copies")}</small>{#each h.second as u (u)}<button type="button" title={named(u)} aria-label={named(u)} onclick={() => onopen(u)}><AppIcon title={named(u)} mark={logo(u)} size={24} /></button>{/each}</div>
        {/if}
      </div>
    </section>
  {/each}
</div>

<style>
  .hs {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: var(--s6) var(--gap);
  }
  .d {
    min-width: 0;
  }
  .beside .d {
    display: grid;
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
    align-items: center;
    gap: var(--s6);
  }
  .nm {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0 12px;
    padding-bottom: 10px;
    border-bottom: 1px solid var(--hl);
    font-size: var(--t-sm);
  }
  .nm b {
    font-size: var(--t-body);
  }
  a.nm:hover b {
    text-decoration: underline;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .also {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
    margin: -2px 0 6px 42px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .also span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .also .risk {
    color: var(--bad);
  }
  .two {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: 8px;
    padding-top: 12px;
    border-top: 1px solid var(--hl);
  }
  .two small {
    margin-right: 4px;
  }
  .two button {
    display: grid;
    padding: 0;
    background: none;
  }
</style>
