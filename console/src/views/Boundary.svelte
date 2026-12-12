<script lang="ts">
  // Who gets in and what leaves the cell (E-511), for admins and auditors:
  // first the picture, then one drawer per item with its list, its actions
  // and the raw record. Every number is the platform's.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import {
    appOfUse,
    audience,
    counted,
    exitKinds,
    hostLogo,
    money,
    nameOf,
    picture,
    places,
    providerLogo,
    providerPlace,
    providerTitle,
    signedInWords,
    skips,
    summary,
    tokens,
    useKind,
    wayIn,
    type BExit,
    type Boundary,
    type BProvider,
    type BUse,
  } from "../lib/boundary";
  import { newest, STALE } from "../lib/newest";
  import { plural } from "../lib/text";
  import { ago } from "../lib/time";
  import Code from "../lib/ui/Code.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import BoundaryApp from "./BoundaryApp.svelte";
  import BoundaryHosts from "./BoundaryHosts.svelte";
  import BoundaryMap from "./BoundaryMap.svelte";
  import Composer from "./Composer.svelte";
  import GuideHelp from "./GuideHelp.svelte";

  let { admin, onnavigate }: { admin: boolean; onnavigate: (href: string) => void } = $props();
  let b = $state<Boundary | null>(null);
  let apps = $state<components["schemas"]["App"][]>([]);
  let failed = $state("");
  let selected = $state("");
  let drawer = $state("");
  let filter = $state<"all" | "new" | "refused">("all");

  const guard = newest();
  async function load() {
    try {
      const answer = await guard(Promise.all([api.GET("/v0/boundary"), api.GET("/v0/apps")]));
      if (answer === STALE) return;
      b = must(answer[0]);
      apps = must(answer[1]);
      failed = "";
    } catch (e) {
      failed = e instanceof Error ? e.message : String(e);
    }
  }
  $effect(() => {
    load();
  });

  const pic = $derived(b ? picture(b) : { items: [], lines: [] });
  const logo = (id: string) => apps.find((a) => `app:${a.name}` === id);
  const pick = (id: string) => {
    selected = id;
    drawer = id;
  };
  const app = $derived(b && drawer.startsWith("app:") ? b.apps.find((a) => `app:${a.name}` === drawer) : undefined);
  const provider = $derived(b && drawer.startsWith("out:provider:") ? b.models.providers.find((p) => `out:provider:${p.name}` === drawer) : undefined);
  const exitKind = $derived(exitKinds.find((k) => drawer === `out:${k.kind}`));
  const exits = $derived(b && exitKind ? b.exits.filter((e) => e.kind === exitKind.kind) : []);
  const item = $derived(pic.items.find((i) => i.id === drawer));
  const reached = $derived(b ? pic.lines.filter((l) => l.from === drawer && l.to.startsWith("app:")).map((l) => b!.apps.find((a) => `app:${a.name}` === l.to)).filter((a) => !!a) : []);
  const net = $derived(b ? places(b) : null);
  const hostsOf = (hs: components["schemas"]["BoundaryHost"][]) => hs.filter((h) => filter === "all" || (filter === "new" ? h.new : h.refused > 0));
  const byKind = (p: BProvider) => Object.entries(useKind).map(([k, label]) => ({ k, label, users: p.users.filter((u) => u.kind === k) })).filter((g) => g.users.length);
  const titleOfUse = (u: BUse) => (u.kind === "app" ? (b?.apps.find((a) => a.name === u.name)?.title ?? u.name) : u.kind === "person" ? nameOf(b!, u.name) : u.name);
  // What the platform's parts are, by the label of their pods.
  const partNames: Record<string, string> = {
    "cell-models": "The model gateway",
    "cell-api": "The platform's API: pages agents read, outside agents and tools",
    "cell-agent": "The agents",
    "cell-mail": "The mail server",
    "cell-backup-gateway": "Backups",
    "cell-names": "The cell's address",
    "cell-search": "Web search",
    cell: "Other parts of the cell",
  };
  const partName = (p: string) => partNames[p] ?? p;
  const close = () => {
    drawer = "";
    moved = "";
  };

  // One press moves every model of an app to another (E-513): a proposal
  // that waits like any change.
  let busy = $state(false);
  let moved = $state("");
  async function move(a: Boundary["apps"][number], target: string) {
    if (!target) return;
    busy = true;
    moved = "";
    failed = "";
    try {
      const models = a.models.map((m) => ({ name: m.name, model: target }));
      const c = must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: a.name } }, body: { patch: { needs: { models } }, reason: `${a.title}'s models move to ${target} on In and out` } }));
      moved = c.approval.required && !c.approval.decision ? `Moving ${a.title} to ${target} waits for an approval under Changes.` : `${a.title} moves to ${target} now.`;
      load();
    } catch (e) {
      failed = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }
</script>

<header class="page-head">
  <div>
    <h1>In and out</h1>
    {#if b}
      {#each summary(b) as line (line)}<p>{line}</p>{/each}
    {:else}<p>Who gets into your cell, and what leaves it.</p>{/if}
  </div>
  <GuideHelp slug="in-and-out" here="/in-and-out" {admin} />
</header>

{#if failed}<p class="fail" role="alert">{failed}</p>{/if}
{#if b?.problems.length}
  <div class="problems" role="status">
    <Icon name="alert" size={16} />
    <div>
      <p>Some of it is missing, because a part of the cell did not answer:</p>
      <ul>{#each b.problems as p (p)}<li>{p}</li>{/each}</ul>
    </div>
  </div>
{/if}

{#if b}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="stage" onclick={(e) => e.target === e.currentTarget && (selected = "")}>
    <BoundaryMap items={pic.items} lines={pic.lines} place={b.reach === "internet" ? "from the internet" : b.reach === "network" ? "from your network only" : "from nowhere outside"} {selected} {logo} onpick={pick} />
  </div>
  <p class="legend">
    <span><Icon name="lock" size={13} />behind the cell's sign-in</span>
    <span><Icon name="key" size={13} />its own sign-in, cell accounts</span>
    <span><Icon name="globe" size={13} />anyone with the link</span>
    <span>Press an item to see its lines and details.{b.lookups.since ? ` Lookups recorded since ${new Date(b.lookups.since).toLocaleDateString("en", { dateStyle: "medium" })}.` : ""}</span>
  </p>
{:else if !failed}
  <p class="empty plain">Reading who gets in and what leaves</p>
{/if}

{#if b && app}
  <Drawer title={app.title} subtitle={wayIn(app, b.reach)} wide onclose={close}>
    {#key app.name}<BoundaryApp {b} a={app} {admin} onchanged={load} {onnavigate} />{/key}
  </Drawer>
{:else if b && provider}
  <Drawer title={providerTitle(provider)} subtitle={providerPlace(provider)} wide onclose={close}>
    <div class="head">
      <Logo keys={providerLogo(provider)} icon={provider.inside ? "cpu" : "spark"} title={providerTitle(provider)} size={44} />
      <div>
        <p class="big">{tokens(provider.input)} in, {tokens(provider.output)} out <small>tokens since {new Date(b.models.since ?? b.at).toLocaleDateString("en", { dateStyle: "medium" })}</small></p>
        <p class="sub">{provider.inside ? "Free: the cell runs these models on its own machines." : `${money(provider.cost, b.models.currency)} at your cell's prices${provider.unpriced.length ? `, without ${provider.unpriced.join(", ")}, which has no price` : ""}.`}{provider.host ? ` Its address: ${provider.host}.` : ""}</p>
      </div>
    </div>
    {#if !provider.inside && !provider.country && provider.name}
      <p class="note"><Icon name="alert" size={15} />The cell does not know where {provider.name} processes data. Ask the provider, and read its data processing terms.</p>
    {/if}
    {#each byKind(provider) as g (g.k)}
      {@const most = Math.max(1, ...provider.users.map((x) => x.input + x.output))}
      <section class="group" aria-label={g.label}>
        <h3>{g.label}</h3>
        <ul class="uses users">
          {#each g.users as u (u.kind + u.name)}
            {@const a = u.kind === "app" || u.kind === "own" ? b.apps.find((x) => x.name === appOfUse(u)) : undefined}
            <li>
              <span class="share" aria-hidden="true"><span style:--w="{Math.max(2, ((u.input + u.output) / most) * 100)}%"></span></span>
              <div class="who">
                {#if a}<button type="button" class="link" onclick={() => pick(`app:${a.name}`)}>{titleOfUse(u)}</button>{:else}<strong>{titleOfUse(u)}</strong>{/if}
                <small>{u.data}. Models: {u.models.join(", ")}</small>
              </div>
              <span class="num">{tokens(u.input)} in, {tokens(u.output)} out<br /><strong>{provider.inside ? "free" : money(u.cost, b.models.currency)}</strong></span>
              {#if admin && a && !a.owner && a.models.length}
                <label class="move"
                  ><span class="vh">Move {a.title}'s models to</span>
                  <select disabled={busy} onchange={(e) => move(a, e.currentTarget.value)}>
                    <option value="">Move to</option>
                    {#each b.models.targets.filter((t) => !a.models.every((m) => m.model === t.model)) as t (t.model)}<option value={t.model}>{t.inside ? `${t.title}, in your cell` : `${t.title} from ${t.provider}`}</option>{/each}
                  </select></label
                >
              {/if}
            </li>
          {/each}
        </ul>
      </section>
    {:else}
      <p class="sub">Nobody used it this month.</p>
    {/each}
    {#if moved}<p class="done" role="status"><Icon name="check" size={15} stroke={2} />{moved}</p>{/if}
    <p class="sub">What goes is told by who sent it: the cell never reads or keeps what was sent for this page. To move an app to another model, press the app.</p>
    <details class="raw"><summary>Raw</summary><Code text={JSON.stringify(provider, null, 2)} path="provider.json" /></details>
    {#if admin}
      <Composer big={false} context={{ label: `${providerTitle(provider)}, in and out`, note: `Asked from the console's page In and out, about the model provider ${providerTitle(provider)} (${providerPlace(provider)}): ${counted(provider).length} users this month.` }} suggestions={[{ text: `Should we use a model in our own cell instead of ${providerTitle(provider)}?`, icon: "spark" }]} />
    {/if}
  </Drawer>
{:else if b && drawer === "out:internet" && net}
  <Drawer title="The internet" subtitle="The outside places apps and the platform looked up in the last 7 days" wide onclose={close}>
    <Segmented label="Show" value={filter} options={[["all", "All"], ["new", `New (${net.fresh.length})`], ["refused", `Refused (${net.refused.length})`]] as const} onpick={(v) => (filter = v)} />
    {#each net.apps as a (a.name)}
      {@const hs = hostsOf(a.hosts)}
      {#if hs.length}
        <section class="group" aria-label={a.title}>
          <h3><button type="button" class="link" onclick={() => pick(`app:${a.name}`)}>{a.title}</button><small>{a.internet ? "may reach the internet" : "reaches nothing outside"}</small></h3>
          <BoundaryHosts hosts={hs} from={b.lookups.from} />
        </section>
      {/if}
    {/each}
    {#each b.platform as part (part.part)}
      {@const hs = hostsOf(part.hosts)}
      {#if hs.length}
        <section class="group" aria-label={partName(part.part)}>
          <h3>{partName(part.part)}<small>the platform itself</small></h3>
          <BoundaryHosts hosts={hs} from={b.lookups.from} />
        </section>
      {/if}
    {/each}
    <p class="sub">The cell sees the names apps look up before they connect, not what they send. An app that connects by address alone is not seen. Press an app to mark a place expected, cut its internet or ask Ops.</p>
  </Drawer>
{:else if b && exitKind}
  <Drawer title={exitKind.label} subtitle={exits[0]?.data ?? ""} onclose={close}>
    <ul class="exits">
      {#each exits as e, i (i)}
        {@render exit(e)}
      {/each}
    </ul>
    {#if admin}
      <Composer big={false} context={{ label: `${exitKind.label}, in and out`, note: `Asked from the console's page In and out, about ${exitKind.label}: ${exits.map((e) => `${e.name}${e.host ? ` (${e.host})` : ""}`).join(", ")}.` }} suggestions={[]} />
    {/if}
  </Drawer>
{:else if b && item}
  <Drawer title={item.label} subtitle={item.sub} onclose={close}>
    {#if drawer === "in:assistants" || drawer === "in:support"}
      <ul class="exits">
        {#each b.exits.filter((e) => e.kind === (drawer === "in:support" ? "support" : "assistant")) as e, i (i)}
          {@render exit(e)}
        {/each}
      </ul>
      <p class="sub">{drawer === "in:support" ? "Support staff reach the console until their access ends; End it on Organization." : "An assistant works in the cell with its person's rights. Each person signs theirs out on Your assistant."}</p>
    {:else if drawer === "cell:agents" || drawer === "cell:platform"}
      {@const kinds = drawer === "cell:agents" ? ["agent", "person"] : ["key", "knowledge"]}
      {#each b.models.providers as p (p.name)}
        {@const us = p.users.filter((u) => kinds.includes(u.kind))}
        {#if us.length}
          <section class="group" aria-label={providerTitle(p)}>
            <h3><button type="button" class="link" onclick={() => pick(`out:provider:${p.name}`)}>{providerTitle(p)}</button><small>{providerPlace(p)}</small></h3>
            <ul class="uses">
              {#each us as u (u.kind + u.name)}
                <li><strong>{titleOfUse(u)}</strong><span class="num">{tokens(u.input)} in, {tokens(u.output)} out, {p.inside ? "free" : money(u.cost, b.models.currency)}</span><small>{useKind[u.kind]}: {u.data}</small></li>
              {/each}
            </ul>
          </section>
        {/if}
      {/each}
      {#if drawer === "cell:platform"}
        {#each b.platform as part (part.part)}
          <section class="group" aria-label={partName(part.part)}>
            <h3>{partName(part.part)}</h3>
            <BoundaryHosts hosts={part.hosts} from={b.lookups.from} />
          </section>
        {/each}
      {:else}
        <ul class="exits">
          {#each b.exits.filter((e) => e.kind === "agent" || e.kind === "tool" || e.kind === "web") as e, i (i)}
            {@render exit(e)}
          {/each}
        </ul>
      {/if}
    {:else}
      {#if drawer === "in:anyone"}<p class="note"><Icon name="alert" size={15} />These apps have no sign-in: anyone who has the link opens them {b.reach === "internet" ? "from anywhere on the internet" : "from your network"}. Anything private needs the cell's sign-in or the app's own.</p>{/if}
      <ul class="reached">
        {#each reached as a (a.name)}
          <li>
            <Logo app={apps.find((x) => x.name === a.name) ?? { name: a.name }} title={a.title} size={36} />
            <div>
              <button type="button" class="link" onclick={() => pick(`app:${a.name}`)}>{a.title}</button>
              <small>{drawer === "in:devices" ? skips(a).join("; ") : `${audience(b, a)}. ${signedInWords(a)}.`}</small>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  </Drawer>
{/if}

{#snippet exit(e: BExit)}
  <li>
    <Logo keys={[e.service ?? "", ...(e.host ? hostLogo(e.host) : [])].filter(Boolean)} icon={exitKinds.find((k) => k.kind === e.kind)?.icon ?? (e.kind === "assistant" ? "spark" : "help")} title={e.name} size={36} />
    <div>
      <p class="name"><strong>{e.name}</strong>{#if e.encrypted}<Tag tone="ok">Encrypted before it leaves</Tag>{/if}</p>
      <small>{e.data}{e.host ? `. To ${e.host}` : ""}{e.region ? `, region ${e.region}` : ""}.</small>
      {#if e.who?.length}<small>{e.kind === "assistant" ? `Of ${e.who.map((w) => nameOf(b!, w)).join(", ")}` : e.kind === "service" ? `Who may sign in: ${e.who.join(", ")}` : e.kind === "support" ? `Let in by ${e.who.join(", ")}` : `Used by ${e.who.join(", ")}`}{e.lastUsed ? `, last used ${ago(e.lastUsed)}` : e.since ? `, since ${new Date(e.since).toLocaleDateString("en", { dateStyle: "medium" })}` : ""}{e.until ? `, until ${new Date(e.until).toLocaleString("en", { dateStyle: "medium", timeStyle: "short" })}` : ""}</small>{/if}
    </div>
  </li>
{/snippet}

<style>
  .page-head p + p {
    margin-top: 2px;
  }
  .stage {
    margin-top: 8px;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin: 22px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .legend span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .problems {
    display: flex;
    gap: 10px;
    margin-bottom: 20px;
    padding: 12px 14px;
    border: 1px solid var(--color-warn-edge);
    border-radius: var(--radius-box);
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
    font-size: 13.5px;
  }
  .problems > :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .problems p,
  .problems ul {
    margin: 0;
  }
  .problems ul {
    padding-left: 18px;
  }
  .head {
    display: flex;
    gap: 14px;
    align-items: flex-start;
    margin-bottom: 18px;
  }
  .big {
    margin: 0;
    font-size: 20px;
    font-weight: 500;
  }
  .big small {
    font-size: 13px;
    font-weight: 400;
    color: var(--color-muted);
  }
  .sub {
    margin: 4px 0 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .note {
    display: flex;
    gap: 8px;
    margin: 0 0 18px;
    padding: 10px 12px;
    border-radius: var(--radius-box);
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
    font-size: 13.5px;
  }
  .note > :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .group {
    margin: 14px 0 18px;
  }
  .group h3 {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 10px;
    margin: 0 0 8px;
    font-size: 15px;
    font-weight: 500;
  }
  .group h3 small {
    font-size: 12.5px;
    font-weight: 400;
    color: var(--color-muted);
  }
  .uses,
  .exits,
  .reached {
    display: grid;
    gap: 14px;
    margin: 0 0 18px;
    padding: 0;
    list-style: none;
  }
  .uses li {
    display: grid;
    gap: 2px;
    font-size: 14px;
  }
  .users li {
    grid-template-columns: 64px minmax(0, 1fr) auto auto;
    align-items: center;
    gap: 14px;
  }
  .share {
    height: 8px;
    border-radius: 4px;
    background: var(--color-track);
  }
  .share span {
    display: block;
    width: var(--w);
    height: 100%;
    border-radius: 4px;
    background: var(--color-ink);
  }
  .who {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .num {
    font-size: 13px;
    text-align: right;
    white-space: nowrap;
  }
  .move select {
    padding: 4px 8px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    color: var(--color-ink);
    font: inherit;
    font-size: 13px;
  }
  .done {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13.5px;
  }
  @media (max-width: 640px) {
    .users li {
      grid-template-columns: 40px minmax(0, 1fr);
    }
    .num,
    .move {
      grid-column: 2;
      text-align: left;
    }
  }
  small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .exits li,
  .reached li {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }
  .exits div,
  .reached div {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .name {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 8px;
    margin: 0;
    font-size: 14px;
  }
  .name strong {
    font-weight: 500;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-ink);
    font: inherit;
    font-weight: 500;
    text-align: left;
    text-decoration: underline;
    text-decoration-color: var(--color-line-strong);
    text-underline-offset: 3px;
  }
  .link:hover {
    text-decoration-color: var(--color-ink);
  }
  .raw {
    margin: 8px 0 22px;
  }
  .raw summary {
    cursor: pointer;
    font-size: 13px;
    color: var(--color-text);
  }
</style>
