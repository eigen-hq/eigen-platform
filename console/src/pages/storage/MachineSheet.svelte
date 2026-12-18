<script lang="ts">
  // One machine up close: how full it is and was today, what runs on it,
  // and for an admin what to do with it: planned work without alarms,
  // where it stands, and letting it go.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { onMachine, plannedLine } from "../../lib/health";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf as big } from "../../lib/room";
  import { machineName, plural } from "../../lib/text";
  import { ago, clock24 } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Trend from "../../ds/talk/blocks/Trend.svelte";
  import { canDeclare, ifFails, pct } from "./machines";

  type S = components["schemas"];
  type Node = S["Node"];
  let { m, nodes, apps, cap, health, usage, admin, onload, onclose }: { m: Node; nodes: Node[]; apps: S["App"][]; cap?: S["Capacity"]; health: S["CellHealth"] | null; usage?: S["Usage"]; admin: boolean; onload: () => Promise<void>; onclose: () => void } = $props();

  const title = (app: string) => apps.find((a) => a.name === app)?.title || app;
  const sites = $derived([...new Set(nodes.flatMap((n) => (n.site ? [n.site] : [])))]);

  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let doing = $state("");
  async function act(key: string, run: () => Promise<void>) {
    doing = key;
    delete tried[key];
    try {
      await run();
      await onload();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      doing = "";
    }
  }
  const path = (name: string) => ({ params: { path: { name } } });

  let hours = $state<"1" | "2" | "4" | "8">("2");
  const plannedFor = (until: Date) => act("plan", async () => void must(await api.PUT("/v0/nodes/{name}/planned", { ...path(m.name), body: { until: until.toISOString() } })));
  const endPlanned = () => act("plan", async () => void must(await api.DELETE("/v0/nodes/{name}/planned", path(m.name))));
  // One more hour, never past the day a window may last.
  const later = () => new Date(Math.min(Date.parse(m.planned!.until!) + 3600_000, Date.now() + 24 * 3600_000 - 60_000));

  let site = $state("");
  let trusted = $state(false);
  let editing = $state(false);
  function edit() {
    site = m.site ?? "";
    trusted = !!m.trusted;
    editing = true;
  }
  const describe = () =>
    act("describe", async () => {
      must(await api.PATCH("/v0/nodes/{name}", { ...path(m.name), body: { site: site.trim(), trusted } }));
      editing = false;
    });

  let removal = $state<S["RemovalPlan"] | null>(null);
  const planRemoval = () => act("remove", async () => void (removal = must(await api.GET("/v0/nodes/{name}/removal", path(m.name)))));
  const remove = () =>
    act("remove", async () => {
      must(await api.POST("/v0/nodes/{name}/removal", path(m.name)));
      removal = null;
      moment.show("happy", `I move everything off ${machineName(m.name)} first.`);
    });
  const keep = () => act("remove", async () => void must(await api.DELETE("/v0/nodes/{name}/removal", path(m.name))));
  let declaring = $state(false);
  const declare = () =>
    act("gone", async () => {
      must(await api.POST("/v0/nodes/{name}/gone", path(m.name)));
      declaring = false;
      moment.show("happy", "Its apps start on the other machines now.");
    });

  const standing = $derived(m.gone ? "Declared gone: its apps run on the other machines." : m.leaving ? "It is being emptied." : m.planned ? plannedLine(m.planned) : !m.ready ? `It stopped answering ${ago(m.since)}.` : `It has run without a break since ${ago(m.since)}.`);
  const meters = $derived([
    { label: "Processor", p: pct(m.cpuUsed, m.cpu), text: m.cpuUsed === undefined ? "not measured" : `${+m.cpuUsed.toFixed(1)} of ${m.cpu} cores` },
    { label: "Memory", p: pct(m.memoryUsed, m.memory), text: m.memoryUsed === undefined ? "not measured" : `${big(m.memoryUsed)} of ${big(m.memory)}` },
    { label: "Disk", p: pct(m.diskUsed, m.disk), text: m.diskUsed === undefined ? big(m.disk) : `${big(m.diskUsed)} of ${big(m.disk)}` },
  ]);
  let figure = $state<"cpu" | "memory">("cpu");
  const points = $derived((usage?.points ?? []).flatMap((p) => (p[figure] === undefined ? [] : [{ at: p.at, v: p[figure]! }])));
  const marks = $derived((usage?.actions ?? []).map((a) => ({ at: Date.parse(a.startedAt), label: `${a.actor}: ${a.detail || a.action}`, tone: a.actorKind === "person" ? ("plain" as const) : ("agent" as const) })));
</script>

{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key]!.error} onretry={tried[key]!.again} /></div>{/if}{/snippet}

<Sheet title={machineName(m.name)} icon="server" wide {onclose}>
  <p class="says">{standing} {m.role === "server" ? "It runs the cell itself, and apps too." : ""}</p>
  {#each onMachine(health, m.name) as f (f.id)}<Row icon="warn" title={f.confirmed ? "A check failed" : "A warning"} note={f.detail ?? f.id} />{/each}

  <div class="mts">
    {#each meters as x (x.label)}
      <div class="mt1 hue" class:bad={(x.p ?? 0) >= 85}><span>{x.label}</span><b>{x.p === undefined ? "–" : `${x.p} %`}</b><span class="bar" role="img" aria-label="{x.label}: {x.text}"><i style:width="{x.p ?? 0}%"></i></span><small>{x.text}</small></div>
    {/each}
  </div>

  {#if points.length > 1}
    <div class="tl"><h3 class="sh">The last 24 hours</h3><Seg bind:value={figure} options={[["cpu", "Processor"], ["memory", "Memory"]]} label="What to show" /></div>
    <Trend label={figure === "cpu" ? "Cores in use" : "Memory in use"} {points} step={usage!.step} end={Date.parse(points.at(-1)!.at)} span={864e5} max={figure === "cpu" ? m.cpu : m.memory} limit={figure === "cpu" ? m.cpu : m.memory} format={(v) => (figure === "cpu" ? `${+v.toFixed(1)} cores` : big(v))} {marks} />
  {/if}

  <h3 class="sh">{m.apps.length ? "Runs" : "Runs no app"}</h3>
  <div class="apps">{#each m.apps as a (a)}{@const x = apps.find((y) => y.name === a)}<a class="ap" href="/apps/{encodeURIComponent(a)}">{#if x}<AppIcon title={title(a)} mark={mark(logoKeys(x))} size={24} />{/if}<span>{title(a)}</span></a>{/each}</div>
  {#if m.calls.length}<p class="small">The calls of {m.calls.map(title).join(", ")} run through it.</p>{/if}
  <p class="small">{ifFails(m, nodes, apps, cap)}</p>

  {#if admin}
    <h3 class="sh">Planned work</h3>
    {#if m.planned?.kind === "window"}
      <Row icon="wrench" title="Until {clock24(m.planned.until!)}" note="The cell leaves it alone and sends no alarm meanwhile." />
      <div class="pact"><button class="b" disabled={doing === "plan"} onclick={() => plannedFor(later())}>One hour more</button><button class="b" disabled={doing === "plan"} onclick={endPlanned}>End now</button></div>
    {:else}
      <div class="pline0"><span class="cap2">For an update, a disk swap or the hoster's maintenance: no alarm while it lasts.</span><Seg bind:value={hours} options={[["1", "1 h"], ["2", "2 h"], ["4", "4 h"], ["8", "8 h"]]} label="How long" /><button class="b" disabled={doing === "plan"} onclick={() => plannedFor(new Date(Date.now() + Number(hours) * 3600_000))}>Start</button></div>
    {/if}
    {@render failure("plan")}

    <h3 class="sh">Where it stands</h3>
    {#if editing}
      <form class="pline0" onsubmit={(e) => (e.preventDefault(), describe())}>
        <input class="in" bind:value={site} list="sites" maxlength="63" placeholder="A site, such as Germany or Office Berlin" aria-label="Site" />
        <datalist id="sites">{#each sites as s (s)}<option value={s}></option>{/each}</datalist>
        <label class="chk"><input type="checkbox" bind:checked={trusted} />Trusted with sensitive data</label>
        <button class="b p" disabled={doing === "describe"}>Save</button><button type="button" class="b" onclick={() => (editing = false)}>Cancel</button>
      </form>
    {:else}
      <Row icon="map" title={m.site || "No site named"} note="{m.site ? 'An app whose data must stay here runs only on the machines of this site. ' : ''}{m.trusted ? 'Trusted with sensitive data; personal apps never run here.' : 'Not trusted with sensitive data.'}">
        {#snippet trail()}<button class="b" onclick={edit}>Change</button>{/snippet}
      </Row>
    {/if}
    {@render failure("describe")}

    {#if m.role !== "server"}
      <h3 class="sh">Let it go</h3>
      {#if m.leaving}
        <Row icon="out" title="Being emptied" note={`Started ${ago(m.leaving.since)} by ${m.leaving.by}${m.leaving.data ? `; ${big(m.leaving.data)} still to move` : ""}.`}>
          {#snippet trail()}{#if m.leaving!.stage === "moving"}<button class="b" disabled={doing === "remove"} onclick={keep}>Keep it</button>{/if}{/snippet}
        </Row>
      {:else if m.ready && !m.gone}
        {#if removal}
          {#if removal.refusal}
            <Row icon="warn" title="It cannot go yet" note={removal.refusal} />
          {:else}
            <p class="says">{removal.apps.length ? `${plural(removal.apps.length, "app")} move to the other machines` : "Nothing runs on it alone"}{removal.data ? `, with ${big(removal.data)} of data` : ""}. It takes about {plural(removal.minutes, "minute")}.</p>
            {#each removal.apps as a (a.name)}{@const x = apps.find((y) => y.name === a.name)}
              <Row title={title(a.name)} note={a.to.length ? `goes to ${a.to.map(machineName).join(" or ")}` : "has nowhere to go yet"}>{#snippet lead()}<AppIcon title={title(a.name)} mark={x ? mark(logoKeys(x)) : undefined} size={28} />{/snippet}</Row>
            {/each}
            {#each removal.risks as r (r)}<Row icon="warn" title="Note" note={r} />{/each}
            <div class="pact"><button class="b p" disabled={doing === "remove"} onclick={remove}>Empty it and let it go</button><button class="b" onclick={() => (removal = null)}>Cancel</button></div>
          {/if}
        {:else}
          <Row icon="out" title="Remove this machine" note="To replace it or to cut costs: I move everything off it first and say up front what that means.">
            {#snippet trail()}<button class="b" disabled={doing === "remove"} onclick={planRemoval}>See what happens</button>{/snippet}
          </Row>
        {/if}
      {:else if canDeclare(m) || m.gone}
        {#if declaring}
          <p class="says">Its apps start on the other machines. Data that lived only on it comes back from each app's newest backup; what no backup holds starts empty.</p>
          <div class="pact"><button class="b p" disabled={doing === "gone"} onclick={declare}>It is gone for good</button><button class="b" onclick={() => (declaring = false)}>Cancel</button></div>
        {:else if m.gone}
          <Row icon="out" title="Declared gone" note="Its apps run on the other machines; if it comes back it takes work again. If moving an app failed, declare it again.">
            {#snippet trail()}<button class="b" onclick={() => (declaring = true)}>Declare gone again</button>{/snippet}
          </Row>
        {:else}
          <Row icon="warn" title="Gone for good?" note={`It stopped answering ${ago(m.since)}. If it will not come back, say so and I move its apps.`}>
            {#snippet trail()}<button class="b" onclick={() => (declaring = true)}>It is gone</button>{/snippet}
          </Row>
        {/if}
      {:else}
        <p class="small">If it stays away for half an hour, you can say here that it is gone, and I move its apps.</p>
      {/if}
      {@render failure("remove")}{@render failure("gone")}
    {/if}
  {/if}

  <Tech cells={[["Name", m.name], ["Address", m.address6 ? `${m.address}, ${m.address6}` : m.address], ["System", m.os], ["Kubernetes", m.version], ["Architecture", m.arch], ["Joined", new Date(m.joined).toLocaleDateString()]]} />
</Sheet>

<style>
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .small {
    margin: var(--s2) 0 0;
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--mute);
  }
  .sh {
    margin: var(--s5) 0 var(--s2);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .mts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
    gap: 8px;
  }
  .mt1 {
    display: grid;
    gap: 4px;
    padding: 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .mt1 b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  .mt1 small {
    font-size: var(--t-micro);
  }
  .bar {
    --tick: repeating-linear-gradient(90deg, #000 0 4px, transparent 4px 7px);
    height: 12px;
    margin: 2px 0;
    background: var(--tint2);
    -webkit-mask: var(--tick);
    mask: var(--tick);
  }
  .bar i {
    display: block;
    height: 100%;
    background: var(--vizg);
    transform-origin: 0 50%;
  }
  .bad b {
    color: var(--bad);
  }
  .bad .bar i {
    background: var(--bad);
  }
  .tl {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: var(--s3);
  }
  .tl .sh {
    margin-bottom: 4px;
  }
  .apps {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .ap {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 4px 12px 4px 4px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .ap:hover {
    color: var(--link);
  }
  .in {
    flex: 1 1 220px;
    height: 32px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--ink);
  }
  .chk {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
  }
  .tf {
    padding: 4px 0 8px;
  }
  @media (prefers-reduced-motion: no-preference) {
    .bar i {
      animation: growx 0.8s 0.2s var(--ease) both;
    }
  }
</style>
