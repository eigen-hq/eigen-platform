<script lang="ts">
  // One app in the page of who gets in and what leaves (E-511): who may
  // open it and who did, how it is reached, the outside places it looked
  // up, what it sent to AI providers. An admin narrows who opens it, cuts
  // or allows its internet, moves its models or asks Ops; an auditor reads.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import {
    appOfUse,
    audience,
    money,
    nameOf,
    providerPlace,
    providerTitle,
    signedInWords,
    skips,
    tokens,
    wayIn,
    wayInIcon,
    type BApp,
    type BHost,
    type Boundary,
  } from "../lib/boundary";
  import type { Change } from "../lib/change";
  import { reachLabel, reaches, type Reach } from "../lib/phase";
  import { itemPath } from "../lib/route";
  import { plural } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import Code from "../lib/ui/Code.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import BoundaryHosts from "./BoundaryHosts.svelte";
  import Composer from "./Composer.svelte";

  let {
    b,
    a,
    admin,
    onchanged,
    onnavigate,
  }: { b: Boundary; a: BApp; admin: boolean; onchanged: () => void; onnavigate: (href: string) => void } = $props();

  let busy = $state(false);
  let failed = $state<unknown>("");
  let done = $state("");
  let allPeople = $state(false);
  let groups = $state<components["schemas"]["Group"][] | null>(null);
  let picked = $state<string[] | null>(null);
  let cutting = $state(false);
  let target = $state("");
  let reachPick = $state<Reach | null>(null);

  const company = $derived(!a.owner && !a.copyOf);
  const narrowable = $derived(admin && company && a.wayIn !== "none" && a.kind !== "noWeb");
  const reachable = $derived(admin && company && !!a.reach);
  const signed = $derived(new Set(a.signedIn ?? []));
  const people = $derived([...a.mayOpen].sort((x, y) => Number(signed.has(y)) - Number(signed.has(x)) || nameOf(b, x).localeCompare(nameOf(b, y))));
  const shown = $derived(allPeople ? people : people.slice(0, 24));
  const fresh = $derived(a.hosts.filter((h) => h.new));
  const uses = $derived(b.models.providers.flatMap((p) => p.users.filter((u) => appOfUse(u) === a.name).map((u) => ({ p, u }))));
  const targets = $derived(b.models.targets.filter((t) => !a.models.every((m) => m.model === t.model)));

  async function act(run: () => Promise<string>) {
    busy = true;
    failed = "";
    done = "";
    try {
      done = await run();
      onchanged();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  const outcome = (c: Change) => (c.approval.required && !c.approval.decision ? "Sent for approval. It runs once someone approves it under Changes." : "Running now.");
  const path = $derived({ params: { path: { name: a.name } } });

  async function pickGroups() {
    failed = "";
    try {
      groups = must(await api.GET("/v0/groups"));
      picked = [...a.groups];
    } catch (e) {
      failed = e;
    }
  }
  const toggle = (g: string) => (picked = picked!.includes(g) ? picked!.filter((x) => x !== g) : [...picked!, g]);
  const narrow = () =>
    act(async () => {
      const c = must(await api.PUT("/v0/apps/{name}/access", { ...path, body: { groups: picked ?? [], reason: `who can open ${a.title} changed on In and out` } }));
      picked = null;
      return outcome(c);
    });
  const setReach = () =>
    act(async () => {
      const c = must(await api.PUT("/v0/apps/{name}/reach", { ...path, body: { reach: reachPick!, reason: `${a.title}: ${reachLabel(reachPick!).toLowerCase()}, on In and out` } }));
      reachPick = null;
      return outcome(c);
    });
  const internet = (on: boolean) =>
    act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { needs: { internet: on } }, reason: on ? `${a.title} may reach the internet again` : `${a.title} cut off from the internet on In and out` } }));
      cutting = false;
      return outcome(c);
    });
  const move = () =>
    act(async () => {
      const models = a.models.map((m) => ({ name: m.name, model: target }));
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { needs: { models } }, reason: `${a.title}'s models move to ${target} on In and out` } }));
      target = "";
      return outcome(c);
    });
  const expect = (h: BHost, on: boolean) =>
    act(async () => {
      const hosts = on ? [...a.expected, h.host] : a.expected.filter((x) => x !== h.host);
      must(await api.PUT("/v0/apps/{name}/expected-hosts", { ...path, body: { hosts } }));
      return on ? `${h.host} is expected for ${a.title} from now on.` : `${h.host} is no longer marked expected.`;
    });
  async function ask(h: BHost) {
    busy = true;
    failed = "";
    try {
      const input = `${a.title} (app ${a.name}) looked up ${h.host} ${h.lookups + h.refused} times in the last 7 days${h.new ? ", first on " + h.first.slice(0, 10) + ", which is new for it" : ""}${h.refused ? ", and the cell refused it because the app reaches nothing outside" : ""}. Why does it reach that place, is it expected for this app, and what should we do?`;
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", app: a.name, input } }));
      onnavigate(itemPath("/agents", t.name));
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

{#if failed || done}
  <div class="status">
    {#if failed}<Failure error={failed} />{/if}
    {#if done}<p class="done" role="status"><Icon name="check" size={15} stroke={2} />{done}</p>{/if}
  </div>
{/if}
{#if a.waiting}
  <p class="waiting"><Icon name="clock" size={15} />{plural(a.waiting, "change")} of {a.title} {a.waiting === 1 ? "waits" : "wait"} for a decision. <a href="/changes">Changes</a></p>
{/if}

<section aria-labelledby="h-who">
  <h3 id="h-who">Who can open it</h3>
  <p class="lead"><Tag>{audience(b, a)}</Tag><span>{signedInWords(a)}</span></p>
  {#if people.length && a.wayIn !== "none"}
    <ul class="people" aria-label="People who may open it">
      {#each shown as p (p)}
        <li><span class="dot" class:full={signed.has(p)} aria-hidden="true"></span>{nameOf(b, p)}<span class="vh">{signed.has(p) ? ", signed in within 30 days" : ", not signed in within 30 days"}</span></li>
      {/each}
    </ul>
    {#if people.length > shown.length}<button class="more" type="button" onclick={() => (allPeople = true)}>Show all {people.length}</button>{/if}
    <p class="key"><span class="dot full" aria-hidden="true"></span>signed in within 30 days <span class="dot" aria-hidden="true"></span>not</p>
  {/if}
  <!-- Other apps that read and write in it as the person (E-529). -->
  {#each a.usedBy as u (u.app)}
    <p class="line warn">
      <Icon name="apps" size={16} /><span
        >Also reached through <a href={itemPath("/apps", u.app)}>{u.title}</a>, for {u.groups.length ? u.groups.join(", ") : "everyone who may open both"}: it reads and writes in {a.title} as the person signed in to it, with that person's rights here.</span
      >
    </p>
  {/each}
  {#each a.appTools as u (u.app)}
    <p class="line">
      <Icon name="apps" size={16} /><span>Uses <a href={itemPath("/apps", u.app)}>{u.title}</a> as the person signed in, for {u.groups.length ? u.groups.join(", ") : "everyone who may open both"}{u.tools ? "" : ` (${u.title} offers no tools now)`}.</span>
    </p>
  {/each}
  {#if narrowable}
    {#if picked && groups}
      <fieldset class="pick">
        <legend>Who may open {a.title}</legend>
        {#each groups as g (g.name)}
          <label><input type="checkbox" checked={picked.includes(g.name)} onchange={() => toggle(g.name)} />{g.name}<small>{g.kind}{g.parent ? ` of ${g.parent}` : ""}</small></label>
        {/each}
        <p class="hint">{picked.length ? `Only ${picked.join(", ")}` : "No group ticked: everyone with an account"}. The change waits for an approval like any other.</p>
        <span class="row-acts"><Button size="sm" disabled={busy} onclick={narrow}>Propose</Button><Button kind="plain" size="sm" onclick={() => (picked = null)}>Cancel</Button></span>
      </fieldset>
    {:else}
      <Button kind="outline" size="sm" onclick={pickGroups}><Icon name="users" size={14} />Change who can open it</Button>
    {/if}
  {/if}
</section>

<section aria-labelledby="h-how">
  <h3 id="h-how">How it is reached</h3>
  <p class="line"><Icon name={wayInIcon(a)} size={16} />{wayIn(a, b.reach)}.</p>
  {#each skips(a) as s (s)}<p class="line warn"><Icon name="alert" size={16} />{s}</p>{/each}
  {#if a.domain}<p class="line"><Icon name="globe" size={16} />Also at your own name {a.domain}{a.aliases?.length ? ` and ${a.aliases.join(", ")}` : ""}.</p>{/if}
  {#if reachable}
    {#if reachPick}
      <fieldset class="pick">
        <legend>From where {a.title} opens</legend>
        {#each reaches as r (r.reach)}
          <label><input type="radio" name="reach-{a.name}" checked={reachPick === r.reach} onchange={() => (reachPick = r.reach)} /><span>{r.label}<small>{r.hint}</small></span></label>
        {/each}
        <p class="hint">The change waits for an approval like any other.</p>
        <span class="row-acts"><Button size="sm" disabled={busy || reachPick === a.reach} onclick={setReach}>Propose</Button><Button kind="plain" size="sm" onclick={() => (reachPick = null)}>Cancel</Button></span>
      </fieldset>
    {:else}
      <Button kind="outline" size="sm" onclick={() => (reachPick = a.reach as Reach)}><Icon name="globe" size={14} />Change from where it opens</Button>
    {/if}
  {/if}
</section>

<section aria-labelledby="h-where">
  <h3 id="h-where">Where it goes</h3>
  {#if a.internet}
    <p class="line"><Icon name="globe" size={16} />It may reach websites and services on the internet (ports 80 and 443){a.outbound.length ? `, and ports ${a.outbound.map((o) => (o.port ? `${o.port}/${o.protocol ?? "TCP"}` : "of every kind")).join(", ")}` : ""}.</p>
  {:else}
    <p class="line"><Icon name="lock" size={16} />It reaches nothing on the internet{a.owner ? ` until ${nameOf(b, a.owner)} allows it` : ""}.</p>
  {/if}
  {#each a.devices ?? [] as d (d.address + d.port)}
    <p class="line"><Icon name="building" size={16} />{d.purpose} in your network, {d.address}{d.port ? `, port ${d.port}` : ", every port"}.</p>
  {/each}
  {#if a.hosts.length}
    <p class="sub">Looked up in the last 7 days{fresh.length ? `: ${plural(fresh.length, "new place")} to look at` : ""}. A lookup is not a connection, and an app that connects by address alone is not seen.</p>
    <BoundaryHosts hosts={a.hosts} from={b.lookups.from} {busy} onexpect={admin ? expect : undefined} onask={admin ? ask : undefined} />
  {:else}
    <p class="sub">{b.lookups.since ? "It looked up no place on the internet in the last 7 days." : "Where apps go is recorded from now on."}</p>
  {/if}
  {#if admin && company && a.kind !== "noWeb"}
    {#if a.internet}
      {#if cutting}
        <div class="confirm" role="group" aria-label="Cut its internet">
          <p>{a.title} then reaches nothing on the internet{a.hosts.length ? `, also not ${a.hosts.slice(0, 5).map((h) => h.host).join(", ")}${a.hosts.length > 5 ? ` and ${a.hosts.length - 5} more` : ""}` : ""}. Updates and features that need those places stop working. The change waits for an approval.</p>
          <span class="row-acts"><Button kind="warn" size="sm" disabled={busy} onclick={() => internet(false)}>Propose to cut it</Button><Button kind="plain" size="sm" onclick={() => (cutting = false)}>Cancel</Button></span>
        </div>
      {:else}
        <Button kind="outline" size="sm" onclick={() => (cutting = true)}><Icon name="lock" size={14} />Cut its internet</Button>
      {/if}
    {:else}
      <Button kind="outline" size="sm" disabled={busy} onclick={() => internet(true)}><Icon name="globe" size={14} />Let it reach the internet</Button>
    {/if}
  {/if}
</section>

<section aria-labelledby="h-ai">
  <h3 id="h-ai">AI models</h3>
  {#if uses.length}
    <ul class="uses">
      {#each uses as { p, u } (p.name + u.name)}
        <li>
          <strong>{providerTitle(p)}</strong><small>{providerPlace(p)}</small>
          <span>{tokens(u.input)} in, {tokens(u.output)} out this month, {p.inside ? "free" : money(u.cost, b.models.currency)}</span>
          <small>What goes: {u.data}. No content is kept for this page.</small>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="sub">{a.models.length ? "It used no model this month." : "It asks no AI model."}</p>
  {/if}
  {#if admin && a.models.length && targets.length}
    <label class="field move">
      <span>Move its models to</span>
      <select bind:value={target}>
        <option value="">Choose</option>
        {#each targets as t (t.model)}<option value={t.model}>{t.inside ? `${t.title}, in your cell` : `${t.title} from ${t.provider}`}</option>{/each}
      </select>
    </label>
    {#if target}<Button size="sm" disabled={busy} onclick={move}>Propose the move</Button>{/if}
  {/if}
</section>

<details class="raw">
  <summary>Raw</summary>
  <Code text={JSON.stringify(a, null, 2)} path="{a.name}.json" />
</details>

{#if admin}
  <Composer
    app={a.name}
    title={a.title}
    big={false}
    context={{ label: `${a.title}, in and out`, note: `Asked from the console's page In and out, about app ${a.name}: ${wayIn(a, b.reach)}; ${audience(b, a)}; ${signedInWords(a)}; ${a.hosts.length} outside names looked up in 7 days${fresh.length ? `, new: ${fresh.map((h) => h.host).join(", ")}` : ""}.` }}
    suggestions={[
      { text: `Who should be able to open ${a.title}?`, icon: "users" },
      ...(fresh.length ? [{ text: `Why does ${a.title} reach ${fresh[0]!.host}?`, icon: "globe" as const }] : []),
    ]}
  />
{/if}

<style>
  section {
    display: grid;
    gap: 10px;
    justify-items: start;
    margin-bottom: 28px;
  }
  h3 {
    margin: 0;
    font-size: 15px;
    font-weight: 500;
  }
  .lead {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
    margin: 0;
    font-size: 13.5px;
    color: var(--color-text);
  }
  .people {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 4px 14px;
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 13.5px;
  }
  .people li {
    display: flex;
    align-items: center;
    gap: 8px;
    overflow: hidden;
    white-space: nowrap;
  }
  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    border: 1.5px solid var(--color-line-strong);
    border-radius: 50%;
  }
  .dot.full {
    border-color: var(--color-ink);
    background: var(--color-ink);
  }
  .key {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
    font-size: 12px;
    color: var(--color-muted);
  }
  .key .dot:not(:first-child) {
    margin-left: 8px;
  }
  .more {
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-text);
    font-size: 13px;
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .line {
    display: flex;
    gap: 10px;
    margin: 0;
    font-size: 14px;
    color: var(--color-ink);
  }
  .line > :global(svg) {
    flex: none;
    margin-top: 2px;
    color: var(--color-muted);
  }
  .line.warn > :global(svg) {
    color: var(--color-warn);
  }
  .sub,
  .hint {
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  section :global(.hosts) {
    width: 100%;
  }
  .pick {
    display: grid;
    gap: 6px;
    width: 100%;
    margin: 0;
    padding: 12px 14px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
  }
  .pick legend {
    padding: 0 4px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .pick label {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 14px;
  }
  .pick small {
    color: var(--color-muted);
  }
  .pick span small {
    display: block;
  }
  .row-acts {
    display: flex;
    gap: 6px;
  }
  .confirm {
    display: grid;
    gap: 10px;
    padding: 12px 14px;
    border: 1px solid var(--color-warn-edge);
    border-radius: var(--radius-box);
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
    font-size: 13.5px;
  }
  .confirm p {
    margin: 0;
  }
  .uses {
    display: grid;
    gap: 12px;
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .uses li {
    display: grid;
    gap: 2px;
    font-size: 14px;
  }
  .uses small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .move {
    width: min(100%, 360px);
  }
  .status {
    position: sticky;
    top: 0;
    z-index: 3;
    margin: 0 0 16px;
    padding: 10px 12px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
    background: var(--color-surface);
    box-shadow: var(--shadow-menu);
  }
  .status p {
    margin: 0;
  }
  .done,
  .waiting {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0 0 16px;
    font-size: 13.5px;
  }
  .waiting a {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .raw {
    margin-bottom: 24px;
  }
  .raw summary {
    cursor: pointer;
    font-size: 13px;
    color: var(--color-text);
  }
</style>
