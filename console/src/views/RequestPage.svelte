<script lang="ts">
  // One request under /changes/requests/<id> (E-496): the question while an
  // admin may decide it, then what became of it and where to look on.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { names, open, standing, wants, type Request } from "../lib/request";
  import { itemPath } from "../lib/route";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import GuideHelp from "./GuideHelp.svelte";
  import RequestPeople from "./RequestPeople.svelte";
  import RequestSlip from "./RequestSlip.svelte";

  // seen counts the page's reloads: each reads the request anew.
  let { id, apps, seen, onchange }: { id: string; apps: Map<string, components["schemas"]["App"]>; seen: number; onchange: () => void } = $props();
  let r = $state.raw<Request | null>(null);
  let failed = $state<unknown>("");

  async function load(id: string) {
    try {
      const got = must(await api.GET("/v0/requests/{id}", { params: { path: { id } } }));
      if (id !== current) return;
      r = got;
      failed = "";
    } catch (e) {
      if (id === current) failed = e;
    }
  }
  let current = "";
  $effect(() => {
    void seen;
    current = id;
    load(id);
  });

  const app = $derived(r?.app ?? (r?.plan?.app ? { name: r.plan.app } : undefined));
  const said = $derived(r?.decision?.outcome);
  // The way of a yes: asked, decided, set up, ready.
  const trail = $derived.by(() => {
    if (!r) return [];
    const at = ["approved", "setup"].includes(r.state) ? 2 : r.state === "ready" ? 4 : said || r.state === "withdrawn" ? 1 : 0;
    const last = r.state === "declined" ? "Declined" : r.state === "withdrawn" ? "Taken back" : "";
    return last
      ? [{ step: "Asked", state: "done" }, { step: last, state: "done" }]
      : ["Asked", "Approved", "Set up", "Ready"].map((step, i) => ({ step, state: i < at ? "done" : "open" }));
  });
  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
</script>

<a class="go back" href="/changes"><span class="flip"><Icon name="right" size={13} stroke={2} /></span>All changes</a>
{#if failed}<Failure error={failed} />{/if}
{#if r}
  {@const s = standing(r)}
  <header class="page-head">
    <div>
      <h1>{r.title}</h1>
      <p>{names(r).replace(/^./, (x) => x.toUpperCase())} {wants(r).replace(/^asks?/, "asked").replace(/^offers?/, "offered")} {ago(r.createdAt)}{r.decision ? `, and ${r.decision.by} said ${r.decision.outcome}` : ""}</p>
      {#if r.state === "ready" && r.app?.url}<div class="to"><Button href={r.app.url} external>Open {r.app.title || r.app.name}<Icon name="external" size={14} stroke={2} /></Button></div>{/if}
    </div>
    <GuideHelp slug="requests" here="/changes" admin />
    {#if app}<Logo app={apps.get(app.name) ?? { name: app.name }} title={r.title} size={48} />{/if}
  </header>

  {#if open(r)}
    <section class="sec" aria-labelledby="h-wait">
      <div class="sec-head"><h2 id="h-wait">{r.waits ? "Waiting for your decision" : s.label}</h2>{#if !r.waits}<span>you can decide already</span>{/if}</div>
      <ul class="list">{#key r.id}<li><RequestSlip request={r} {apps} opened ondecided={() => (load(id), onchange())} /></li>{/key}</ul>
    </section>
  {:else}
    <section class="sec" aria-labelledby="h-state">
      <div class="sec-head"><h2 id="h-state">Where it stands</h2><span>changed {ago(r.changedAt)}</span></div>
      <div class="sheet">
        <ol class="trail" aria-label="Steps">
          {#each trail as t (t.step)}<li class={t.state}><span class="mark" aria-hidden="true">{#if t.state === "done"}<Icon name="check" size={12} stroke={2.4} />{/if}</span>{t.step}</li>{/each}
        </ol>
        <dl class="facts">
          <div><dt>State</dt><dd><Tag tone={s.tone}>{s.label}</Tag></dd></div>
          {#if r.decision}<div><dt>Decided by</dt><dd>{r.decision.by}, {full(r.decision.at)}</dd></div>{/if}
          {#if r.decision?.why}<div><dt>{r.state === "declined" ? "Why declined" : "Why"}</dt><dd>{r.decision.why}</dd></div>{/if}
          {#if r.app && apps.has(r.app.name)}<div><dt>App</dt><dd><a href={itemPath("/apps", r.app.name)}>{r.app.title || r.app.name}</a></dd></div>{/if}
          {#if r.deploy}<div><dt>Set up by</dt><dd><a class="go" href={itemPath("/deploys", r.deploy)}>See each step<Icon name="right" size={13} stroke={2} /></a></dd></div>
          {:else if r.change}<div><dt>Carried out by</dt><dd><a class="go" href={itemPath("/changes", r.change)}>See the change<Icon name="right" size={13} stroke={2} /></a></dd></div>{/if}
          <div><dt>Reference</dt><dd class="mono">{r.id}</dd></div>
        </dl>
      </div>
    </section>
    <section class="sec" aria-labelledby="h-said">
      <div class="sec-head"><h2 id="h-said">Who asked</h2></div>
      <div class="sheet"><RequestPeople request={r} /></div>
    </section>
  {/if}
{:else if !failed}
  <p class="empty plain">Reading the request</p>
{/if}

<style>
  .back {
    margin-bottom: 20px;
    font-size: 13px;
  }
  .flip {
    display: inline-flex;
    transform: scaleX(-1);
  }
  .to {
    margin-top: 12px;
  }
  .empty.plain {
    padding: 0;
  }
  .sheet {
    display: grid;
    gap: 24px;
    padding: 22px 24px;
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
  }
  .trail {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .trail li {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 12px 0 7px;
    border: 1px solid var(--color-chip-line);
    border-radius: var(--radius-control);
    font-size: 13px;
  }
  .mark {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    border: 1.5px solid var(--color-line-strong);
  }
  .trail .done .mark {
    border-color: var(--color-ok);
    background: var(--color-ok);
    color: var(--color-on-ink);
  }
  .trail .open {
    color: var(--color-muted);
  }
  .facts {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(240px, 100%), 1fr));
    gap: 18px 32px;
    margin: 0;
  }
  .facts dt {
    font-size: 12px;
    color: var(--color-muted);
  }
  .facts dd {
    margin: 4px 0 0;
    overflow-wrap: anywhere;
  }
  .facts dd.mono {
    font-size: 12.5px;
  }
  @media (max-width: 860px) {
    .sheet {
      padding: 18px;
    }
  }
</style>
