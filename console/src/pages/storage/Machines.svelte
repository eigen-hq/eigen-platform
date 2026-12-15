<script lang="ts">
  // Machines (E-552): the answer to "are the machines all right?", how busy
  // they were over the last day, what happens if one fails, where they
  // stand, and adding one more, with its price where the host names one
  // (E-564). Every role reads; planned work, sites, removing and adding are
  // the admins'.
  import { api, must } from "../../lib/api/client";
  import { money } from "../../lib/deploy";
  import type { components } from "../../lib/api/schema";
  import { sizeOf as big } from "../../lib/room";
  import { healthOf, onMachine, plannedLine, plannedTag, plannedWords } from "../../lib/health";
  import { coalesce } from "../../lib/newest";
  import { machineName, plural } from "../../lib/text";
  import { ago, clock24 } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import MachineLoad from "../../ds/viz/MachineLoad.svelte";
  import MachineSites from "../../ds/viz/MachineSites.svelte";
  import { logoKeys, mark } from "../../lib/logos";
  import type { PageProps } from "../page";
  import { parts } from "../backups/shared";
  import { busy, down, head, ifFails, load as loadOf, pct, siteOf } from "./machines";

  type S = components["schemas"];
  type Node = S["Node"];
  type App = S["App"];
  type Data = { nodes: Node[]; apps: App[]; cap?: S["Capacity"]; health: S["CellHealth"] | null; usage: Map<string, S["Usage"]>; trends?: S["Trends"] };

  let { admin, plan }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  async function load() {
    try {
      const [nodes, apps] = await Promise.all([api.GET("/v0/nodes").then(must), api.GET("/v0/apps").then(must)]);
      const ready = nodes.filter((n) => n.ready);
      const p = await parts({
        cap: api.GET("/v0/capacity").then(must),
        health: healthOf(),
        usage: Promise.all(ready.map((n) => api.GET("/v0/nodes/{name}/usage", { params: { path: { name: n.name }, query: { range: "24h" } } }).then(must))),
        trends: api.GET("/v0/trends", { params: { query: { range: "24h" } } }).then(must),
      });
      d = { nodes, apps, cap: p.got.cap, health: p.got.health ?? null, usage: new Map((p.got.usage ?? []).map((u, i) => [ready[i]!.name, u])), trends: p.got.trends };
      missed = p.missed;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  // Machines are not on the event stream: the poll finds them, quickly while a join key is out or one leaves.
  let join = $state<S["Join"] | null>(null);
  const moving = $derived(!!d?.nodes.some((n) => n.leaving));
  $effect(() => {
    const reload = coalesce(load);
    reload.run();
    const t = setInterval(reload.run, join || moving ? 5000 : 30000);
    return () => (clearInterval(t), reload.stop());
  });

  const title = (app: string) => d?.apps.find((a) => a.name === app)?.title || app;
  const found = (n: Node) => onMachine(d?.health ?? null, n.name);
  const cores = $derived((d?.nodes ?? []).filter((n) => n.ready).reduce((s, n) => s + n.cpu, 0));
  const series = $derived(d ? loadOf([...d.usage.values()], cores) : []);
  const shares = $derived(series.map((p) => p.share));
  const h = $derived(d ? head(d.nodes, d.cap, found, shares) : null);
  $effect(() => dots.set("/machines", h?.dot === "bad" ? "bad" : h?.dot === "warn" || h?.acting ? "warn" : undefined));
  const marks = $derived([...(d?.usage.values() ?? [])].flatMap((u) => (u.actions ?? []).map((a) => ({ at: Date.parse(a.startedAt), text: `${a.actor}: ${a.detail || a.action}` }))));
  const shifts = $derived((d?.trends?.shifts ?? []).filter((s) => s.target.startsWith("node/") && (s.figure === "cpu" || s.figure === "memory")));

  const memory = $derived((d?.nodes ?? []).reduce((s, n) => s + n.memory, 0));
  const memoryUsed = $derived((d?.nodes ?? []).reduce((s, n) => s + (n.memoryUsed ?? 0), 0));
  const cpuNow = $derived((d?.nodes ?? []).reduce((s, n) => s + (n.cpuUsed ?? 0), 0));
  const oldest = $derived([...(d?.nodes ?? [])].sort((x, y) => x.joined.localeCompare(y.joined))[0]);

  // Sites (E-350): a zone per site, the apps kept there.
  let opened = $state("");
  const sites = $derived.by(() => {
    if (!d) return [];
    const names = [...new Set(d.nodes.map((n) => n.site ?? ""))].sort((a, b) => (a === "" ? 1 : b === "" ? -1 : a.localeCompare(b)));
    return names.map((site) => ({
      site,
      kept: site ? d!.apps.filter((a) => siteOf(a) === site).map((a) => a.name) : [],
      machines: d!.nodes.filter((n) => (n.site ?? "") === site).map((n) => ({ name: n.name, title: machineName(n.name), note: `${n.role === "server" ? "runs the cell" : n.apps.length ? plural(n.apps.length, "app") : "no app"}${!n.ready ? ", away" : ""}`, trusted: !!n.trusted, bad: down(n) })),
    }));
  });

  // What an admin does with one machine.
  const m = $derived(d?.nodes.find((n) => n.name === opened));
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let doing = $state("");
  async function act(key: string, run: () => Promise<void>) {
    doing = key;
    delete tried[key];
    try {
      await run();
      await load();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      doing = "";
    }
  }
  const path = (name: string) => ({ params: { path: { name } } });
  let hours = $state<"1" | "2" | "4" | "8">("2");
  const plannedFor = (n: Node, until: Date) => act("plan", async () => void must(await api.PUT("/v0/nodes/{name}/planned", { ...path(n.name), body: { until: until.toISOString() } })));
  const endPlanned = (n: Node) => act("plan", async () => void must(await api.DELETE("/v0/nodes/{name}/planned", path(n.name))));
  // One more hour, never past the day a window may last.
  const later = (n: Node) => new Date(Math.min(Date.parse(n.planned!.until!) + 3600_000, Date.now() + 24 * 3600_000 - 60_000));

  let site = $state("");
  let trusted = $state(false);
  let editing = $state(false);
  function edit(n: Node) {
    site = n.site ?? "";
    trusted = !!n.trusted;
    editing = true;
  }
  const describe = (n: Node) =>
    act("describe", async () => {
      must(await api.PATCH("/v0/nodes/{name}", { ...path(n.name), body: { site: site.trim(), trusted } }));
      editing = false;
    });

  let removal = $state<S["RemovalPlan"] | null>(null);
  const planRemoval = (n: Node) => act("remove", async () => void (removal = must(await api.GET("/v0/nodes/{name}/removal", path(n.name)))));
  const remove = (n: Node) =>
    act("remove", async () => {
      must(await api.POST("/v0/nodes/{name}/removal", path(n.name)));
      removal = null;
    });
  const keep = (n: Node) => act("remove", async () => void must(await api.DELETE("/v0/nodes/{name}/removal", path(n.name))));
  let declaring = $state(false);
  const AWAY = 30 * 60_000;
  const canDeclare = (n: Node) => admin && n.role !== "server" && !n.ready && !n.gone && Date.now() - Date.parse(n.since) >= AWAY;
  const declare = (n: Node) =>
    act("gone", async () => {
      must(await api.POST("/v0/nodes/{name}/gone", path(n.name)));
      declaring = false;
    });
  function open(name: string) {
    opened = name;
    removal = null;
    editing = declaring = false;
    tried = {};
  }

  // One more machine (E-44): a key for one machine, valid an hour.
  const addMachine = () => act("join", async () => void (join = must(await api.POST("/v0/nodes/joins"))));
  let copied = $state("");
  async function copy(text: string, what: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = what;
    } catch {
      copied = `${what}-failed`;
    }
    setTimeout(() => (copied = ""), 1600);
  }

  const logo = (a: App) => mark(logoKeys(a));
  const standing = (n: Node) => (n.leaving ? "being emptied" : n.planned ? plannedWords(n.planned) : !n.ready ? `away; it stopped answering ${ago(n.since)}` : `ready; it came up ${ago(n.since)}`);
  const meters = (n: Node) => [
    { label: "Processor", p: pct(n.cpuUsed, n.cpu), text: n.cpuUsed === undefined ? "not measured" : `${+n.cpuUsed.toFixed(1)} of ${n.cpu} cores` },
    { label: "Memory", p: pct(n.memoryUsed, n.memory), text: n.memoryUsed === undefined ? "not measured" : `${big(n.memoryUsed)} of ${big(n.memory)}` },
    { label: "Disk", p: pct(n.diskUsed, n.disk), text: n.diskUsed === undefined ? `${big(n.disk)}` : `${big(n.diskUsed)} of ${big(n.disk)}` },
  ];
  const figure = (s: S["Trends"]["shifts"][number]) => (s.figure === "cpu" ? `processor ${+s.before.toFixed(1)} → ${+s.now.toFixed(1)} cores` : `memory ${big(s.before)} → ${big(s.now)}`);
</script>

{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key]!.error} onretry={tried[key]!.again} /></div>{/if}{/snippet}

{#if failed}
  <div class="head"><Failure error={failed} doing="reading the machines" onretry={load} /></div>
{:else if !d || !h}
  <Head title="Looking at the machines …" />
{:else}
  <Head title={h.title} sub={h.sub} dot={h.dot} acting={h.acting} about="Machines">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}
  </Head>

  <div class="dh"><span class="ct"><Icon name="server" /><span>{d.nodes.length === 1 ? machineName(d.nodes[0]!.name) : plural(d.nodes.length, "machine")}</span></span></div>
  <div class="dwrap">
    <section class="dsec st-top">
      <div>
        <div class="ds-b first">
          <b>{busy(shares) || "No load measured yet"}</b>
          <span>{series.length ? "The processors over the last 24 hours, now at the right." : "The line shows once the machines report their load."}{d.cap ? ` ${d.cap.summary}` : ""}</span>
        </div>
        <div class="foot">
          <div><span>Processor now</span><b>{cores ? `${Math.round((100 * cpuNow) / cores)} %` : "–"}</b></div>
          <div><span>Memory</span><b>{memoryUsed ? `${big(memoryUsed)} of ${big(memory)}` : big(memory)}</b></div>
          {#if oldest}<div><span>Running since</span><b>{ago(oldest.joined)}</b></div>{/if}
        </div>
      </div>
      <div class="st-ch">
        <MachineLoad points={series} {marks} label="Share of all processor cores in use over the last 24 hours" />
        {#each shifts as s (s.target + s.figure)}
          <p class="shift" class:worse={s.worse}><Icon name={s.worse ? "up" : "check"} size={13} />{machineName(s.target.slice(5))}: {figure(s)} against the day before</p>
        {/each}
      </div>
    </section>
  </div>

  <div class="dgrid">
    <AskBand title="Something slow?" sub="Ask what keeps the machines busy, or whether they have room for more." placeholder="What would you like to know?" about="Machines" suggest={["Why was everything slow yesterday afternoon?", "Is there room for more apps?", "What happens if a machine fails?"]} />

    <Section icon="server" title="Health and failure" statement={d.nodes.some(down) ? "One is away" : d.cap?.spare ? "One would be missed" : "All in good health"} caption="Each machine, how it is, and what happens if it fails. Tap one for its details." wide need={d.nodes.some(down)}>
      <div class="mgrid">
        {#each d.nodes as n (n.name)}
          <button type="button" class="mc" class:bad={down(n)} onclick={() => open(n.name)} aria-label="{machineName(n.name)}: open">
            <span class="mc-h"><span class="mt neu"><Icon name="server" /></span><span class="nm">{machineName(n.name)}<small>{n.role === "server" ? "runs the cell" : "runs apps"}{n.site ? ` · ${n.site}` : ""}</small></span>
              {#if down(n)}<span class="cflag bad"><i></i>away</span>{:else if (pct(n.diskUsed, n.disk) ?? 0) >= 85}<span class="cflag bad"><i></i>disk nearly full</span>{:else if n.leaving || n.planned}<span class="cflag warn"><i></i>{n.leaving ? "leaving" : n.planned ? plannedTag(n.planned) : ""}</span>{:else}<Ok text="healthy" />{/if}</span>
            {#each meters(n) as x (x.label)}
              <span class="mtr"><span>{x.label}</span><Bar pct={x.p ?? 0} bad={(x.p ?? 0) >= 85} label="{x.label}: {x.text}" /><em>{x.text}</em></span>
            {/each}
            <small class="fails">{ifFails(n, d.nodes, d.apps, d.cap)}</small>
          </button>
        {/each}
      </div>
      <div class="all">
        <span class="small">If the whole cell is lost, every app comes back from the backups on a new one.</span>
        <a class="lk" href="/backups">Backups ›</a>
      </div>
    </Section>

    <Section icon="map" title="Where they stand" statement={sites.some((s) => s.site) ? `${plural(sites.filter((s) => s.site).length, "site")}` : "No site named yet"} caption="An app whose data must stay in one place, say in Germany, runs only on the machines of that site. A lock marks machines trusted with sensitive data. Where an app is kept is set on its page.">
      <MachineSites {sites} onopen={open}>
        {#snippet apps(names)}<span class="kept">{#each names.slice(0, 5) as a (a)}{@const x = d!.apps.find((y) => y.name === a)}{#if x}<a href="/apps/{encodeURIComponent(a)}" title={title(a)}><AppIcon title={title(a)} mark={logo(x)} size={20} /></a>{/if}{/each}</span>{/snippet}
      </MachineSites>
    </Section>

    {#if admin}
      {#if plan}
        <Ghost title="Add a machine" sub={plan.machine ? `${plan.name} provides one more for ${money(plan.machine.price, plan.machine.currency)} a month, with ${big(plan.machine.disk)} of disk` : `${plan.name} provides more machines for your plan`} href={plan.url} />
      {:else if !join}
        <Ghost title="Add a machine" sub="Any server with Ubuntu LTS that reaches this one; it joins in a few minutes" onclick={addMachine} />
        {@render failure("join")}
      {:else}
        <section class="dsec">
          <div class="ch"><span class="ct"><Icon name="plus" /><span>Add a machine</span></span><button class="lk" onclick={() => (join = null)}>Done</button></div>
          <div class="ds-b"><b>Run this on the new machine</b><span>As root, on a server with Ubuntu LTS that reaches this one. It asks for the key, loads everything from the cell, and the machine shows here once it joined. The key works for one machine until {clock24(join.expiresAt)}.</span></div>
          <div class="code"><code>{join.command}</code><button class="b" onclick={() => copy(join!.command, "command")}>{copied === "command" ? "Copied" : copied === "command-failed" ? "Copy failed" : "Copy"}</button></div>
          <div class="code"><code>{join.key}</code><button class="b" onclick={() => copy(join!.key, "key")}>{copied === "key" ? "Copied" : copied === "key-failed" ? "Copy failed" : "Copy key"}</button></div>
          {#if ask.can}<p class="small">Unsure which server to get? <button class="lk" onclick={() => ask.open(`What machine should we add? ${d!.cap?.summary ?? ""}`, "Machines", true)}>Ask me</button></p>{/if}
        </section>
      {/if}
    {/if}

    <Last text={oldest ? `Last here: ${machineName([...d.nodes].sort((x, y) => y.joined.localeCompare(x.joined))[0]!.name)} joined, ${ago([...d.nodes].sort((x, y) => y.joined.localeCompare(x.joined))[0]!.joined)}` : "No machine yet"} label="machines" />
  </div>
{/if}

{#if m && d}
  <Sheet title={machineName(m.name)} icon="server" wide onclose={() => (opened = "")}>
    <p class="says">{m.role === "server" ? "It runs the cell itself, and apps too." : "It runs apps."} {m.planned ? plannedLine(m.planned) : `${standing(m)[0]!.toUpperCase() + standing(m).slice(1)}.`}</p>
    {#each meters(m) as x (x.label)}
      <div class="mtr wide"><span>{x.label}</span><Bar pct={x.p ?? 0} bad={(x.p ?? 0) >= 85} label="{x.label}: {x.text}" /><em>{x.text}</em></div>
    {/each}
    <p class="fails">{ifFails(m, d.nodes, d.apps, d.cap)}</p>
    {#each found(m) as f (f.id)}<Row icon="warn" title={f.confirmed ? "A check failed" : "A warning"} note={f.detail ?? f.id} />{/each}

    {#if m.apps.length}
      <h3 class="sh">Runs</h3>
      <div class="apps">{#each m.apps as a (a)}{@const x = d.apps.find((y) => y.name === a)}<a class="ap" href="/apps/{encodeURIComponent(a)}">{#if x}<AppIcon title={title(a)} mark={logo(x)} size={24} />{/if}<span>{title(a)}</span></a>{/each}</div>
    {/if}

    {#if admin}
      <h3 class="sh">Planned work</h3>
      {#if m.planned?.kind === "window"}
        <Row icon="wrench" title="Until {clock24(m.planned.until!)}" note="The cell leaves it alone and sends no alarm meanwhile." />
        <div class="pact"><button class="b" disabled={doing === "plan"} onclick={() => plannedFor(m, later(m))}>One hour more</button><button class="b" disabled={doing === "plan"} onclick={() => endPlanned(m)}>End now</button></div>
      {:else}
        <div class="pline0"><span class="cap2">For an update, a disk swap or the hoster's maintenance: no alarm while it lasts.</span><Seg bind:value={hours} options={[["1", "1 h"], ["2", "2 h"], ["4", "4 h"], ["8", "8 h"]]} label="How long" /><button class="b" disabled={doing === "plan"} onclick={() => plannedFor(m, new Date(Date.now() + Number(hours) * 3600_000))}>Start</button></div>
      {/if}
      {@render failure("plan")}

      <h3 class="sh">Where it stands</h3>
      {#if editing}
        <form class="pline0" onsubmit={(e) => (e.preventDefault(), describe(m))}>
          <input class="in" bind:value={site} list="sites" maxlength="63" placeholder="A site, such as Germany or Office Berlin" aria-label="Site" />
          <datalist id="sites">{#each sites.filter((s) => s.site) as s (s.site)}<option value={s.site}></option>{/each}</datalist>
          <label class="chk"><input type="checkbox" bind:checked={trusted} />Trusted with sensitive data</label>
          <button class="b p" disabled={doing === "describe"}>Save</button><button type="button" class="b" onclick={() => (editing = false)}>Cancel</button>
        </form>
      {:else}
        <Row icon="map" title={m.site || "No site named"} note={m.trusted ? "Trusted with sensitive data; personal apps never run here." : "Not trusted with sensitive data."}>
          {#snippet trail()}<button class="b" onclick={() => edit(m)}>Change</button>{/snippet}
        </Row>
      {/if}
      {@render failure("describe")}

      {#if m.role !== "server"}
        <h3 class="sh">Let it go</h3>
        {#if m.leaving}
          <Row icon="out" title="Being emptied" note={`Started ${ago(m.leaving.since)} by ${m.leaving.by}${m.leaving.data ? `; ${big(m.leaving.data)} still to move` : ""}.`}>
            {#snippet trail()}{#if m.leaving!.stage === "moving"}<button class="b" disabled={doing === "remove"} onclick={() => keep(m)}>Keep it</button>{/if}{/snippet}
          </Row>
        {:else if m.ready && !m.gone}
          {#if removal}
            {#if removal.refusal}
              <Row icon="warn" title="It cannot go yet" note={removal.refusal} />
            {:else}
              <p class="says">{removal.apps.length ? `${plural(removal.apps.length, "app")} move to the other machines` : "Nothing runs on it alone"}{removal.data ? `, with ${big(removal.data)} of data` : ""}. It takes about {plural(removal.minutes, "minute")}.</p>
              {#each removal.risks as r (r)}<Row icon="warn" title="Note" note={r} />{/each}
              <div class="pact"><button class="b p" disabled={doing === "remove"} onclick={() => remove(m)}>Empty it and let it go</button><button class="b" onclick={() => (removal = null)}>Cancel</button></div>
            {/if}
          {:else}
            <Row icon="out" title="Remove this machine" note="To replace it or to cut costs: I move everything off it first and say up front what that means.">
              {#snippet trail()}<button class="b" disabled={doing === "remove"} onclick={() => planRemoval(m)}>See what happens</button>{/snippet}
            </Row>
          {/if}
        {:else if canDeclare(m) || m.gone}
          {#if declaring}
            <p class="says">Its apps start on the other machines. Data that lived only on it comes back from each app's newest backup; what no backup holds starts empty.</p>
            <div class="pact"><button class="b p" disabled={doing === "gone"} onclick={() => declare(m)}>It is gone for good</button><button class="b" onclick={() => (declaring = false)}>Cancel</button></div>
          {:else if m.gone}
            <Row icon="out" title="Declared gone" note="Its apps run on the other machines; if it comes back it takes work again. If moving an app failed, declare it again.">
              {#snippet trail()}<button class="b" onclick={() => (declaring = true)}>Declare gone again</button>{/snippet}
            </Row>
          {:else}
            <Row icon="warn" title="Gone for good?" note={`It stopped answering ${ago(m.since)}. If it will not come back, say so and I move its apps.`}>
              {#snippet trail()}<button class="b" onclick={() => (declaring = true)}>It is gone</button>{/snippet}
            </Row>
          {/if}
        {/if}
        {@render failure("remove")}{@render failure("gone")}
      {/if}
    {/if}

    <Tech cells={[["Name", m.name], ["Address", m.address6 ? `${m.address}, ${m.address6}` : m.address], ["System", m.os], ["Kubernetes", m.version], ["Architecture", m.arch], ["Joined", new Date(m.joined).toLocaleDateString()]]} />
  </Sheet>
{/if}

<style>
  .head {
    padding: calc(var(--s8) + var(--s4)) var(--pad) 0;
  }
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .foot {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3) var(--s6);
    margin-top: var(--s4);
  }
  .foot div {
    display: grid;
    gap: 2px;
  }
  .foot span {
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .foot b {
    font-size: var(--t-lead);
    font-variant-numeric: tabular-nums;
  }
  .shift {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 8px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .shift.worse {
    color: var(--warn);
  }
  .mgrid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
    gap: var(--s2);
    margin-top: var(--s4);
  }
  .mc {
    display: grid;
    gap: 10px;
    align-content: start;
    padding: var(--s4);
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    outline: 0;
    transition: box-shadow var(--d1) var(--ease);
  }
  .mc:hover,
  .mc:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .mc.bad {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .mc-h {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .mc-h .mt.neu {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    background: var(--surface);
    flex: none;
  }
  .nm {
    flex: 1;
    min-width: 0;
    font-weight: 600;
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  .nm small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .mtr {
    /* Bar paints with the tiles' gradient in the lively look; outside a tile it is the plain color. */
    --vizg: var(--viz);
    display: grid;
    grid-template-columns: 72px minmax(0, 1fr);
    gap: 2px 10px;
    align-items: center;
    font-size: var(--t-cap);
  }
  .mtr span {
    color: var(--t2);
  }
  .mtr em {
    grid-column: 2;
    font-style: normal;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .mtr.wide {
    margin-bottom: 10px;
  }
  .fails {
    font-size: var(--t-cap);
    color: var(--t2);
    line-height: 1.35;
  }
  p.fails {
    margin: var(--s3) 0;
  }
  .all {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 6px 12px;
    margin-top: var(--s3);
    padding-top: var(--s3);
    border-top: 1px solid var(--hl);
  }
  .kept {
    display: inline-flex;
    gap: 4px;
  }
  .code {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 8px;
  }
  .code code {
    flex: 1;
    min-width: 0;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-family: var(--mono, ui-monospace, monospace);
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .sh {
    margin: var(--s4) 0 var(--s1);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  /* The card that adds a machine stays its own height beside a tall one. */
  .dgrid > :global(.gh) {
    align-self: start;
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
  @media (max-width: 720px) {
    .head {
      padding: var(--s6) var(--s4) 0;
    }
  }
</style>
