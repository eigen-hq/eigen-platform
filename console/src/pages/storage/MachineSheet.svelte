<script lang="ts">
  // One machine up close: how full it is and was today, what runs on it,
  // and for an admin what to do with it: planned work without alarms,
  // where it stands, and letting it go.
  import { untrack } from "svelte";
  import { said } from "../../lib/audit";
  import { ask } from "../../shell/ask.svelte";
  import { Whom } from "../../lib/who";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { money } from "../../lib/deploy";
  import { onMachine, plannedLine, what } from "../../lib/health";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf as big } from "../../lib/room";
  import { machineName, plural, decimal } from "../../lib/text";
  import { ago, exact } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Glance from "../../ds/page/Glance.svelte";
  import Opens from "../../ds/page/Opens.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tank from "../../ds/viz/Tank.svelte";
  import Trend from "../../ds/viz/Trend.svelte";
  import { canDeclare, ifFails, pct } from "./machines";
  import { processor } from "../../lib/container";

  type S = components["schemas"];
  type Node = S["Node"];
  let { m, nodes, apps, cap, health, usage, admin, booked, plan, onease, onload, onclose }: { m: Node; nodes: Node[]; apps: S["App"][]; cap?: S["Capacity"]; health: S["CellHealth"] | null; usage?: S["Usage"]; admin: boolean; /** It came from the host, who takes it back (E-660). */ booked?: S["Bookings"]["machines"][number]; plan?: S["Hosting"]["plan"]; /** Has an agent move an app to a machine with room. */ onease?: (name: string) => void; onload: () => Promise<void>; onclose: () => void } = $props();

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
  let open = $state("");
  // A line that opens starts from how it stands, and what a removal means is counted then.
  $effect(() => {
    if (open === "place") untrack(() => ((site = m.site ?? ""), (trusted = !!m.trusted)));
    if (open === "leave") untrack(() => void (m.ready && !removal && planRemoval()));
  });
  const describe = () =>
    act("describe", async () => {
      must(await api.PATCH("/v0/nodes/{name}", { ...path(m.name), body: { site: site.trim(), trusted } }));
      open = "";
    });

  let removal = $state<S["RemovalPlan"] | null>(null);
  const planRemoval = () => act("remove", async () => void (removal = must(await api.GET("/v0/nodes/{name}/removal", path(m.name)))));
  const remove = () =>
    act("remove", async () => {
      must(await api.POST("/v0/nodes/{name}/removal", path(m.name)));
      removal = null;
      open = "";
      moment.show("happy", `I move everything off ${machineName(m.name)} first.`);
    });
  const keep = () => act("remove", async () => void must(await api.DELETE("/v0/nodes/{name}/removal", path(m.name))));
  const declare = () =>
    act("gone", async () => {
      must(await api.POST("/v0/nodes/{name}/gone", path(m.name)));
      open = "";
      moment.show("happy", "Its apps start on the other machines now.");
    });

  // One sentence: what matters most about it now. The platform's own words for a finding wait in Details.
  const found = $derived(onMachine(health, m.name));
  const has = (id: string) => found.find((f) => f.id === `${id}/${m.name}`);
  const waits = $derived(m.gone || m.leaving || !m.ready || m.planned ? undefined : (["disk-failing", "disk", "system-disk", "pressure", "reboot"].map(has).find(Boolean) ?? found[0]));
  const about = $derived(waits?.id.split("/")[0]);
  const standing = $derived(
    m.gone ? "Declared gone. Its apps run on the other machines."
    : m.leaving ? `It is being emptied${m.leaving.data ? `, ${big(m.leaving.data)} still to move` : ""}.`
    : !m.ready && !m.planned ? `It stopped answering ${ago(m.since)}. ${booked && plan ? `A restart at ${plan.name} often brings it back.` : "A restart on your provider's page often brings it back."}`
    : m.planned ? plannedLine(m.planned)
    : about === "disk" || about === "system-disk" ? "Its disk is almost full."
    : about === "pressure" ? "Its memory is almost full."
    : about === "reboot" ? "An update waits for a restart."
    : waits ? `${what(waits)}.`
    : `Running since ${ago(m.since)}, without a break.`,
  );
  const meters = $derived([
    { label: "Processor", p: pct(m.cpuUsed, m.cpu), text: m.cpuUsed === undefined ? "not measured" : `${decimal(m.cpuUsed)} of ${plural(m.cpu, "core")}` },
    { label: "Memory", p: pct(m.memoryUsed, m.memory), text: m.memoryUsed === undefined ? "not measured" : `${big(m.memoryUsed)} of ${big(m.memory)}` },
    { label: "Disk", p: pct(m.diskUsed, m.disk), text: m.diskUsed === undefined ? big(m.disk) : `${big(m.diskUsed)} of ${big(m.disk)}` },
  ]);
  const facts = $derived<[string, string][]>([["Name", m.name], ["Address", m.address6 ? `${m.address}, ${m.address6}` : m.address], ["System", m.os], ["Kubernetes", m.version], ["Architecture", m.arch], ["Joined", exact(m.joined)], ...(booked ? [["Booked by", booked.itself ? "the platform, within the budget" : (booked.by ?? "somebody")] as [string, string], ["Costs", `${money(booked.price, booked.currency)} a month`] as [string, string]] : [])]);
  let figure = $state<"cpu" | "memory">("cpu");
  const points = $derived((usage?.points ?? []).flatMap((p) => (p[figure] === undefined ? [] : [{ at: p.at, v: p[figure]! }])));
  const marks = $derived((usage?.actions ?? []).map((a) => ({ at: Date.parse(a.startedAt), label: `${Whom(a.actor, a.actorKind)}: ${a.detail || said(a.action)}`, tone: a.actorKind === "person" ? ("plain" as const) : ("agent" as const) })));
</script>

{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key]!.error} onretry={tried[key]!.again} /></div>{/if}{/snippet}

{#snippet tanks()}
  <div class="mts">
    {#each meters as x}
      <div class="mt1"><Tank round height={84} pct={x.p ?? 0} bad={(x.p ?? 0) >= 85} label="{x.label}: {x.p === undefined ? '' : `${x.p} %, `}{x.text}"><b>{x.p === undefined ? "–" : `${x.p} %`}</b></Tank><span><b>{x.label}</b><small>{x.text}</small></span></div>
    {/each}
  </div>
{/snippet}

<!-- What settles it, never a way to more reading. -->
{#snippet settle()}
  {#if m.planned?.kind === "window"}
    <button class="b" disabled={doing === "plan"} onclick={endPlanned}>End now</button><button class="b" disabled={doing === "plan"} onclick={() => plannedFor(later())}>One hour more</button>
  {:else if m.leaving}
    {#if m.leaving.stage === "moving"}<button class="b" disabled={doing === "remove"} onclick={keep}>Keep it</button>{/if}
  {:else if about === "disk" || about === "system-disk"}<a class="b p" href="/storage">See what helps</a>
  {:else if about === "pressure" && onease}<button class="b p" onclick={() => onease(m.name)}>Free up memory</button>
  {:else if about === "reboot"}<button class="b p" disabled={doing === "plan"} onclick={() => plannedFor(new Date(Date.now() + 3600_000))}>Pause alarms for the restart</button>
  {:else if waits && ask.can}<button class="b p" onclick={() => ask.open(`${machineName(m.name)}: ${what(waits)}. Find out why and fix it.`, "Machines", true)}>Have it fixed</button>
  {/if}
{/snippet}

{#snippet day()}
  <div class="tl"><Seg bind:value={figure} options={[["cpu", "Processor"], ["memory", "Memory"]]} label="What to show" /></div>
  <Trend label={figure === "cpu" ? "Cores in use" : "Memory in use"} {points} step={usage!.step} end={Date.parse(points.at(-1)!.at)} span={864e5} max={figure === "cpu" ? m.cpu : m.memory} limit={figure === "cpu" ? m.cpu : m.memory} format={(v) => (figure === "cpu" ? processor(+v.toFixed(1)) : big(v))} {marks} />
{/snippet}

{#snippet runs()}
  <div class="apps">{#each m.apps as a (a)}{@const x = apps.find((y) => y.name === a)}<a class="ap" href="/apps/{encodeURIComponent(a)}">{#if x}<AppIcon title={title(a)} mark={mark(logoKeys(x))} size={24} />{/if}<span>{title(a)}</span></a>{/each}</div>
  {#if m.calls.length}<p class="small">The calls of {m.calls.map(title).join(", ")} run through it.</p>{/if}
  <p class="small">{ifFails(m, nodes, apps, cap)}</p>
{/snippet}

{#snippet planned()}
  <div class="pline0"><span class="cap2">No alarm meanwhile.</span><Seg bind:value={hours} options={[["1", "1 h"], ["2", "2 h"], ["4", "4 h"], ["8", "8 h"]]} label="How long" /><button class="b" disabled={doing === "plan"} onclick={() => plannedFor(new Date(Date.now() + Number(hours) * 3600_000))}>Start</button></div>
{/snippet}

{#snippet place()}
  <form class="pline0" onsubmit={(e) => (e.preventDefault(), describe())}>
    <input class="in" bind:value={site} list="sites" maxlength="63" placeholder="A site, such as Germany or Office Berlin" aria-label="Site" />
    <datalist id="sites">{#each sites as s (s)}<option value={s}></option>{/each}</datalist>
    <label class="chk"><input type="checkbox" bind:checked={trusted} />Trusted with sensitive data</label>
    <button class="b p" disabled={doing === "describe"}>Save</button>
  </form>
  {@render failure("describe")}
{/snippet}

{#snippet leave()}
  {#if m.gone || !m.ready}
    <p class="says">Its apps start on the other machines. Data that lived only on it comes back from each app's newest backup; what no backup holds starts empty.</p>
    <div class="pact"><button class="b" disabled={doing === "gone"} onclick={declare}>{m.gone ? "Declare gone again" : "It is gone for good"}</button></div>
  {:else if removal}
    {#if removal.refusal}
      <Row icon="warn" title="It cannot go yet" note={removal.refusal} />
    {:else}
      <p class="says">{removal.apps.length ? `${plural(removal.apps.length, "app")} ${removal.apps.length === 1 ? "moves" : "move"} to the other machines` : "Nothing runs on it alone"}{removal.data ? `, with ${big(removal.data)} of data` : ""}. It takes about {plural(removal.minutes, "minute")}.</p>
      {#each removal.apps as a (a.name)}{@const x = apps.find((y) => y.name === a.name)}
        <Row title={title(a.name)} note={a.to.length ? `goes to ${a.to.map(machineName).join(" or ")}` : "has nowhere to go yet"}>{#snippet lead()}<AppIcon title={title(a.name)} mark={x ? mark(logoKeys(x)) : undefined} size={28} />{/snippet}</Row>
      {/each}
      {#if booked}<Row icon="check" title="Its cost ends" note={`Once it is empty, ${plan?.name ?? "your host"} hears of it, deletes it and stops charging the ${money(booked.price, booked.currency)} a month.`} />{/if}
      {#each removal.risks as r}<Row icon="warn" title="Note" note={r} />{/each}
      <div class="pact"><button class="b p" disabled={doing === "remove"} onclick={remove}>Empty it and let it go</button></div>
    {/if}
  {:else if !tried.remove}
    <p class="small">Looking at what would move.</p>
  {/if}
  {@render failure("remove")}{@render failure("gone")}
{/snippet}

<Sheet title={machineName(m.name)} icon="server" mid {onclose}>
  <Glance says={standing} pic={meters.some((x) => x.p !== undefined) ? tanks : undefined} acts={admin && (m.planned?.kind === "window" || m.leaving?.stage === "moving" || waits) ? settle : undefined}>
    {@render failure("plan")}
    {#if open !== "leave"}{@render failure("remove")}{/if}
    <Opens
      bind:open
      lines={[
        points.length > 1 && { key: "day", icon: "server", name: "The last 24 hours", body: day },
        { key: "runs", icon: "apps", name: "Runs", is: m.apps.length ? plural(m.apps.length, "app") : "no app", body: runs },
        admin && m.planned?.kind !== "window" && { key: "planned", icon: "wrench", name: "Planned work", is: "none planned", body: planned },
        admin && { key: "place", icon: "map", name: "Where it stands", is: `${m.site || "no site named"}${m.trusted ? ", trusted with sensitive data" : ""}`, body: place },
        admin && m.role !== "server" && !m.leaving && (m.ready || m.gone || canDeclare(m)) && { key: "leave", icon: "out", name: m.ready ? "Let it go" : "Gone for good?", body: leave },
      ]}
    />
    {#snippet more()}
      {#each found as f (f.id)}<Row icon="warn" title={f.confirmed ? "A check failed" : what(f)} note={f.detail ?? f.id} />{/each}
      {#if !m.ready && !m.gone && !canDeclare(m)}<p class="small">If it stays away for half an hour, you can say here that it is gone, and I move its apps.</p>{/if}
      <div class="ap-t">{#each facts as [k, v] (k)}<div><span>{k}</span><b>{v}</b></div>{/each}</div>
    {/snippet}
  </Glance>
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
  .mts {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
  }
  .mt1 {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 10px;
    padding: 14px 8px;
    text-align: center;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-lead);
  }
  .mt1 b {
    font-weight: 600;
  }
  .mt1 > span {
    display: grid;
    gap: 2px;
    font-size: var(--t-sm);
  }
  .mt1 small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tl {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: end;
    gap: 8px;
    margin-bottom: var(--s3);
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
</style>
