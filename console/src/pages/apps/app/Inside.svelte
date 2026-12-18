<script lang="ts">
  // For technicians: what runs in an app, one click deeper. Each container
  // with its memory and its log, what happened lately, and every part of
  // its setup as a tile of its own.
  import { prefs } from "../../../lib/prefs.svelte";
  import { shortDigest } from "../../../lib/change";
  import { cores, mb, status, tight } from "../../../lib/container";
  import { given } from "../../../lib/deploy";
  import { plural } from "../../../lib/text";
  import { ago, clock24 } from "../../../lib/time";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Row from "../../../ds/page/Row.svelte";
  import { plain } from "./Events.svelte";
  import type { AppPage } from "./page.svelte";
  import Sure from "./Sure.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  let open = $state<boolean>();
  const shown = $derived(open ?? prefs.tech);
  const all = $derived((s.pods ?? []).flatMap((p) => p.containers.map((c) => ({ p, c }))));
  const top = $derived(Math.max(1, ...all.map(({ c }) => c.memoryUsed ?? 0)));
  const total = $derived(all.reduce((n, { c }) => n + (c.memoryUsed ?? 0), 0));
  const pinned = $derived(s.runs === app.version ? app.digest : undefined);
  type Tile = { icon: IconName; title: string; note: string; go?: () => void; href?: string };
  const tiles = $derived<Tile[]>([
    ...(s.admin ? [{ icon: "log" as const, title: "Use over time", note: "processor, memory, requests", go: () => s.show("history") }] : []),
    ...(s.admin ? [{ icon: "bell" as const, title: "Events", note: s.events.length ? `the newest ${ago(s.events[0]!.last)}` : "nothing happened lately", go: s.events.length ? () => s.show("events") : undefined }] : []),
    ...(s.admin && app.setup ? [{ icon: "sliders" as const, title: "Its setup", note: "settings, database, cache, sign-in", go: () => s.show("setup") }] : []),
    ...(s.adminWay ? [{ icon: "login" as const, title: "Signing in as its admin", note: "how, and the values for it", go: () => s.show("signin") }] : []),
    ...(s.nodes.length > 1 ? [{ icon: "server" as const, title: "Where it runs", note: s.machines.join(", ") || "no machine yet", go: () => s.show("placement") }] : []),
    ...(s.admin && !app.adapted && s.source?.input.kind === "git" && s.source.input.url ? [{ icon: "files" as const, title: "Its source", note: given(s.source), go: () => s.show("source") }] : []),
    ...(s.needs.database && s.admin ? [{ icon: "db" as const, title: "Its database", note: "tables, size, restore points", ...(s.mine ? { go: () => s.show("database") } : { href: `/databases/${encodeURIComponent(app.name)}` }) }] : []),
    ...(s.admin && app.knowledge ? [{ icon: "know" as const, title: "Knowledge", note: app.knowledge.off ? "stays out" : "its content is read", go: () => s.show("knowledge") }] : []),
    ...(s.sees ? [{ icon: "map" as const, title: "Wiring", note: s.wiring ? plural(s.wiring.links.length, "link") : "what uses it, what it uses", go: () => s.show("wiring") }] : []),
    ...(s.source ? [{ icon: "reset" as const, title: "The deploy it came from", note: ago(s.source.createdAt), href: `/deploys/${encodeURIComponent(s.source.name)}` }] : []),
  ]);
  const facts = $derived<[string, string][]>([
    ["Name in the cell", app.name],
    ["Version", pinned ? `${s.runs}, image ${shortDigest(pinned)}` : s.imageApp ? `${s.runs}, by its tag` : s.runs],
    ["Readiness", s.ready ? `${s.ready.status === "True" ? "Ready" : "Not ready"}${s.ready.reason ? `, ${s.ready.reason}` : ""}` : "Not checked yet"],
    ["Phase", app.phase || "Starting"],
    ["Namespace", `app-${app.name}`],
    ...(s.week?.limit ? [["Memory limit", `${mb(s.week.limit)}, most used this week ${mb(s.week.peak)}`] as [string, string]] : []),
    ...(s.machines.length ? [["Runs on", s.machines.join(", ")] as [string, string]] : []),
    ...(app.copyOf ? [["Copied from", `${app.copyOf.app}, backup ${app.copyOf.backup}`] as [string, string]] : []),
  ]);
  const EFFECT = { read: "A command that only reads", add: "A command that only adds", change: "A command that changes data", delete: "A command that deletes data" } as const;
</script>

{#if !shown}
  <div class="dlast"><span>What runs in it, with use and log, is hidden.</span><button class="lk" aria-expanded="false" onclick={() => (open = true)}>Show for technicians</button></div>
{:else}
  <section class="dsec wide" aria-label="For technicians">
    <div class="ch"><span class="ct"><Icon name="server" /><span>For technicians</span></span><button class="lk" aria-expanded="true" onclick={() => (open = false)}>Hide technical detail</button></div>
    {#if s.admin}
      <div class="ds-b"><b>{all.length ? `${plural(all.length, "container")}${total ? `, ${mb(total)} of memory` : ""}` : s.paused ? "Nothing runs while it is paused" : "Nothing runs right now"}</b><span>Each with its live log; the bars show who uses the memory.</span></div>
      {#if all.length}
        <div class="cs">
          {#each all as { p, c }, i (p.name + c.name)}
            {@const st = status(c)}
            <button type="button" class="c" class:hot={tight(c) || st.tone === "warn"} onclick={() => ((s.inspect = { pod: p, c }), s.show("container"))}>
              <span><b>{c.name}</b><small>{plain(st.word)}{c.restarts ? `, restarted ${plural(c.restarts, "time")}` : ""}{c.cpuUsed !== undefined ? `, ${cores(c.cpuUsed)} cores` : ""}</small></span>
              <i><u style:width="{((c.memoryUsed ?? 0) / top) * 100}%" style:--j={i}></u></i>
              <em>{c.memoryUsed !== undefined ? mb(c.memoryUsed) : ""}</em><span class="lk">Log ›</span>
            </button>
          {/each}
        </div>
      {/if}
      {#if s.events.length}
        <div class="lg">{#each s.events.slice(0, 4) as e (e.object + e.reason + e.last)}<span class:w={e.type === "Warning"}><time datetime={e.last}>{clock24(e.last)}</time>{e.message}</span>{/each}</div>
      {/if}
    {:else}<div class="ds-b"><b>What the cell knows of it</b><span>Its containers, log and settings are for admins.</span></div>{/if}
    <div class="ts">
      {#each tiles as t (t.title)}
        {#snippet inner()}<Icon name={t.icon} /><span><b>{t.title}</b><small>{t.note}</small></span>{/snippet}
        {#if t.href}<a class="t" href={t.href}>{@render inner()}</a>{:else}<button type="button" class="t" disabled={!t.go} onclick={t.go}>{@render inner()}</button>{/if}
      {/each}
    </div>
    {#if s.admin && !s.paused && !s.block && app.phase !== "Removing"}
      <Row icon="reset" title="Restart" note={s.restarting ? "A restart is on its way" : "New containers; its data and settings stay"}>
        {#snippet trail()}{#if !s.restarting && !s.asking}<Sure {s} key="restart" label="Restart" run={s.restart} />{/if}{/snippet}
      </Row>
    {/if}
    {#if app.commandRules.length}
      <p class="lg-d">Commands that run by themselves</p>
      <p class="small after">An admin let these run when approving one like it. Anything else Ops runs in it waits for you.</p>
      {#each app.commandRules as r, i (i)}
        <Row icon="tools" title={EFFECT[r.effect]} note="{r.like}{r.user ? `, as ${r.user}` : ''}{r.effect === 'change' || r.effect === 'delete' ? '. Backed up first' : ''}">
          {#snippet trail()}{#if s.admin}<button class="b" onclick={() => s.takeBack(i + 1)}>Take back</button>{/if}{/snippet}
        </Row>
      {/each}
    {/if}
    <div class="ap-t">{#each facts as [l, v] (l)}<div><span>{l}</span><b>{v}</b></div>{/each}</div>
  </section>
{/if}

<style>
  .cs {
    display: grid;
    gap: 4px;
    margin: 0 -8px;
  }
  .c {
    display: grid;
    grid-template-columns: minmax(130px, 0.6fr) minmax(0, 1fr) 4.6em auto;
    align-items: center;
    gap: 12px;
    padding: 8px;
    border-radius: var(--r-md);
    background: none;
    text-align: left;
  }
  .c:hover {
    background: var(--tint);
  }
  .c > span:first-child {
    display: grid;
    min-width: 0;
  }
  .c b {
    font-size: var(--t-sm);
    font-weight: 500;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .c small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .c > i {
    height: 8px;
    border-radius: var(--r-pill);
    background: var(--tint2);
    overflow: hidden;
  }
  .c u {
    display: block;
    height: 100%;
    border-radius: var(--r-pill);
    background: var(--ink);
    transform-origin: 0 50%;
    animation: growx 0.6s calc(0.2s + var(--j) * 60ms) var(--ease) both;
  }
  .hot u {
    background: var(--bad);
  }
  .hot small {
    color: var(--bad);
  }
  .c em {
    font-style: normal;
    font-size: var(--t-sm);
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .c .lk {
    font-size: var(--t-sm);
  }
  .lg {
    display: grid;
    gap: 4px;
    margin: 16px 0;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    line-height: 1.4;
  }
  .lg span {
    display: grid;
    grid-template-columns: 5em minmax(0, 1fr);
    gap: 8px;
    overflow-wrap: anywhere;
  }
  .lg time {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .lg .w {
    color: var(--bad);
  }
  .ts {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 8px;
    margin: 16px 0 12px;
  }
  .t {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-align: left;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .t:not(:disabled):hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .t span {
    display: grid;
    min-width: 0;
  }
  .t :global(svg) {
    color: var(--mute);
  }
  .t b {
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .t small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .after {
    margin: 8px 0;
  }
  .ap-t b {
    overflow-wrap: anywhere;
  }
  @container sec (max-width: 560px) {
    .c {
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 6px 12px;
    }
    .c > i {
      grid-column: 1 / -1;
      grid-row: 2;
    }
    .c .lk {
      display: none;
    }
  }
</style>
