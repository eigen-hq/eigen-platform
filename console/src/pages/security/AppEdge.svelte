<script lang="ts">
  // One app at the cell's edge (E-511), as a sheet: who may open it and who
  // did, how it is reached, the outside places it looked up and what it
  // sent to AI providers. An admin narrows who opens it, changes from where,
  // cuts or allows its internet, moves its models or asks Ops; a change they
  // may decide takes effect at once, with the way back. An auditor reads.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { appOfUse, audience, money, nameOf, providerPlace, providerTitle, signedInWords, tokens, wayIn, type BApp, type BHost, type Boundary } from "../../lib/boundary";
  import type { Change } from "../../lib/change";
  import { reachLabel, reaches, type Reach } from "../../lib/phase";
  import { itemPath } from "../../lib/route";
  import { failureAsk } from "../../lib/task";
  import { initials } from "../../lib/team";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import { ask as handOver } from "../../shell/ask.svelte";
  import { decided, waits } from "../backups/shared";
  import Hosts from "./Hosts.svelte";

  let { b, a, admin, onchanged }: { b: Boundary; a: BApp; admin: boolean; onchanged: () => unknown } = $props();

  let busy = $state(false);
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let done = $state("");
  /** Takes the last change back, if it took effect. */
  let back = $state<(() => void) | null>(null);
  let allPeople = $state(false);
  let groups = $state<components["schemas"]["Group"][] | null>(null);
  let picked = $state<string[] | null>(null);
  let cutting = $state(false);
  let target = $state("");
  let reachPick = $state<Reach | null>(null);
  let doors = $state(false);

  const company = $derived(!a.owner && !a.copyOf);
  const narrowable = $derived(admin && company && a.wayIn !== "none" && a.kind !== "noWeb");
  const reachable = $derived(admin && company && !!a.reach);
  const signed = $derived(new Set(a.signedIn ?? []));
  const people = $derived([...a.mayOpen].sort((x, y) => Number(signed.has(y)) - Number(signed.has(x)) || nameOf(b, x).localeCompare(nameOf(b, y))));
  const shown = $derived(allPeople ? people : people.slice(0, 24));
  const fresh = $derived(a.hosts.filter((h) => h.new));
  const uses = $derived(b.models.providers.flatMap((p) => p.users.filter((u) => appOfUse(u) === a.name).map((u) => ({ p, u }))));
  const targets = $derived(b.models.targets.filter((t) => !a.models.every((m) => m.model === t.model)));
  const doorIcon: IconName = $derived(a.kind === "block" ? "db" : a.kind === "noWeb" ? "server" : a.wayIn === "none" ? "globe" : a.wayIn === "oidc" ? "key" : "lock");
  const tone = $derived(a.wayIn === "none" && !a.kind ? "warn" : fresh.length || a.ports.length + a.names.length ? "warn" : "");

  async function act(run: () => Promise<string>, undo?: () => void) {
    busy = true;
    failed = null;
    done = "";
    back = null;
    try {
      done = await run();
      if (undo && done === DONE) back = undo;
      onchanged();
    } catch (e) {
      failed = { error: e, again: () => act(run) };
    } finally {
      busy = false;
    }
  }
  const DONE = "Done. It takes effect in a moment.";
  const outcome = async (c: Change) => (waits(await decided(c)) ? "Asked for. It runs once someone says yes under Changes." : DONE);
  const path = $derived({ params: { path: { name: a.name } } });

  async function pickGroups() {
    failed = null;
    try {
      groups = must(await api.GET("/v0/groups"));
      picked = [...a.groups];
    } catch (e) {
      failed = { error: e, again: pickGroups };
    }
  }
  const toggle = (g: string) => (picked = picked!.includes(g) ? picked!.filter((x) => x !== g) : [...picked!, g]);
  const narrow = (to: string[], was?: string[]) =>
    act(
      async () => {
        const c = must(await api.PUT("/v0/apps/{name}/access", { ...path, body: { groups: to, reason: `who can open ${a.title} changed on In and out` } }));
        picked = null;
        return outcome(c);
      },
      was && (() => narrow(was)),
    );
  const setReach = (to: Reach, was?: Reach) =>
    act(
      async () => {
        const c = must(await api.PUT("/v0/apps/{name}/reach", { ...path, body: { reach: to, reason: `${a.title}: ${reachLabel(to).toLowerCase()}, on In and out` } }));
        reachPick = null;
        return outcome(c);
      },
      was && (() => setReach(was)),
    );
  const internet = (on: boolean, again = true) =>
    act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { needs: { internet: on } }, reason: on ? `${a.title} may reach the internet again` : `${a.title} cut off from the internet on In and out` } }));
      cutting = false;
      return outcome(c);
    }, again ? () => internet(!on, false) : undefined);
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
  // A name an app looked up comes from outside: it goes along as data, never as words of the person.
  const ask = (h: BHost) =>
    handOver.open(
      failureAsk([`${a.title} (app ${a.name}) looked up a place on the internet ${h.lookups + h.refused} times in the last 7 days${h.new ? `, first on ${h.first.slice(0, 10)}, which is new for it` : ""}${h.refused ? ", and the cell refused it because the app reaches nothing outside" : ""}. Its name:`], h.host, "Why does it reach that place, is it expected for this app, and what should we do?"),
      `${a.title}, In and out`,
      true,
    );
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-n">{audience(b, a)}</span>
    <span class="ap-z"><span class="zs {tone}"><i></i>{signedInWords(a)}</span></span>
  </div>
  {#if !a.kind || a.kind === "noWeb"}<span class="ap-a"><a class="b" href={itemPath("/apps", a.name)}>The app's page</a></span>{/if}
</div>

{#if done}<p class="said" role="status"><Icon name="check" size={14} />{done}{#if back}<button class="lk" disabled={busy} onclick={() => back?.()}>Undo</button>{/if}</p>{/if}
{#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
{#if a.waiting}<p class="said"><Icon name="todo" size={14} />{plural(a.waiting, "change")} of {a.title} {a.waiting === 1 ? "waits" : "wait"} for a decision. <a class="lk" href="/changes">Changes ›</a></p>{/if}

<span class="cap2 apc">Who gets in</span>
<div class="blk two">
  <Row icon="team" title="Who can open it" note={audience(b, a)}>
    {#snippet trail()}{#if narrowable && !picked}<button class="b sm" onclick={pickGroups}>Change</button>{/if}{/snippet}
  </Row>
  {#if picked && groups}
    <div class="pline chips" role="group" aria-label="Who may open {a.title}">
      {#each groups as g (g.name)}
        {@const on = picked.includes(g.name)}
        <button type="button" class:on aria-pressed={on} onclick={() => toggle(g.name)}>{#if on}<Icon name="check" size={12} />{/if}{g.name}</button>
      {/each}
    </div>
    <div class="pline">
      <span class="hint">{picked.length ? `Only ${picked.join(", ")}` : "No group: everyone with an account"}.</span>
      <span class="acts"><button class="b sm" onclick={() => (picked = null)}>Cancel</button><button class="b p sm" disabled={busy} onclick={() => narrow(picked ?? [], [...a.groups])}>Change it</button></span>
    </div>
  {/if}
  {#if people.length && a.wayIn !== "none"}
    <div class="pline faces" aria-label="People who may open it">
      {#each shown as p (p)}<span class:dim={!signed.has(p)} title="{nameOf(b, p)}, {signed.has(p) ? 'signed in within 30 days' : 'not signed in within 30 days'}"><span class="fa">{initials(nameOf(b, p))}</span>{nameOf(b, p)}</span>{/each}
      {#if people.length > shown.length}<button class="lk" onclick={() => (allPeople = true)}>All {people.length}</button>{/if}
    </div>
  {/if}
  {#each a.usedBy as u (u.app)}
    <Row icon="apps" title="Also through {u.title}" note="for {u.groups.length ? u.groups.join(', ') : 'everyone who may open both'}: it reads and writes in {a.title} as the person signed in" href={itemPath("/apps", u.app)} />
  {/each}
  {#each a.appTools as u (u.app)}
    <Row icon="apps" title="Uses {u.title}" note="as the person signed in, for {u.groups.length ? u.groups.join(', ') : 'everyone who may open both'}{u.tools ? '' : `; ${u.title} offers no tools now`}" href={itemPath("/apps", u.app)} />
  {/each}
  <Row icon={doorIcon} title="How it is reached" note={wayIn(a, b.reach)}>
    {#snippet trail()}{#if reachable && !reachPick}<button class="b sm" onclick={() => (reachPick = a.reach as Reach)}>Change</button>{/if}{/snippet}
  </Row>
  {#if reachPick}
    <div class="pline chips" role="group" aria-label="From where {a.title} opens">
      {#each reaches as r (r.reach)}<button type="button" class:on={reachPick === r.reach} aria-pressed={reachPick === r.reach} title={r.hint} onclick={() => (reachPick = r.reach)}>{r.label}</button>{/each}
    </div>
    <div class="pline">
      <span class="hint">{reaches.find((r) => r.reach === reachPick)?.hint}</span>
      <span class="acts"><button class="b sm" onclick={() => (reachPick = null)}>Cancel</button><button class="b p sm" disabled={busy || reachPick === a.reach} onclick={() => setReach(reachPick!, a.reach as Reach)}>Change it</button></span>
    </div>
  {/if}
  {#if a.ports.length + a.names.length}
    <Row icon="warn" title="{[a.ports.length && plural(a.ports.length, 'port'), a.names.length && plural(a.names.length, 'extra name')].filter(Boolean).join(' and ')} past the sign-in" note="devices and programs reach it without signing in">
      {#snippet trail()}<button class="b sm" aria-expanded={doors} onclick={() => (doors = !doors)}>{doors ? "Hide" : "Show"}</button>{/snippet}
    </Row>
    {#if doors}
      {#each a.ports as p (p.port + p.protocol)}<Row icon="net" title="Port {p.port}, {p.protocol}{p.name ? `, ${p.name}` : ''}" note="open to every device that reaches the cell" />{/each}
      {#each a.names as n (n)}<Row icon="globe" title={n} note="an extra name for devices and programs" />{/each}
    {/if}
  {/if}
  {#if a.domain}<Row icon="globe" title="Your own name" note="{a.domain}{a.aliases?.length ? `, also ${a.aliases.join(', ')}` : ''}" />{/if}
</div>

<span class="cap2 apc">Where it goes</span>
<div class="blk two">
  <Row icon={a.internet ? "globe" : "lock"} title={a.internet ? "Reaches the internet" : "Reaches nothing outside"} note={a.internet ? `websites and services${a.outbound.length ? `, and ports ${a.outbound.map((o) => (o.port ? `${o.port}/${o.protocol ?? "TCP"}` : "of every kind")).join(", ")}` : ""}` : a.owner ? `until ${nameOf(b, a.owner)} allows it` : "nothing on the internet"}>
    {#snippet trail()}
      {#if admin && company && a.kind !== "noWeb" && !cutting}
        {#if a.internet}<button class="b sm" onclick={() => (cutting = true)}>Cut it</button>{:else}<button class="b sm" disabled={busy} onclick={() => internet(true)}>Allow it</button>{/if}
      {/if}
    {/snippet}
  </Row>
  {#if cutting}
    <div class="pline">
      <span class="hint warn">{a.title} then reaches nothing on the internet{a.hosts.length ? `, also not ${a.hosts.slice(0, 3).map((h) => h.host).join(", ")}${a.hosts.length > 3 ? ` and ${a.hosts.length - 3} more` : ""}` : ""}. What needs those places stops working.</span>
      <span class="acts"><button class="b sm" onclick={() => (cutting = false)}>Keep it</button><button class="b p sm" disabled={busy} onclick={() => internet(false)}>Cut it off</button></span>
    </div>
  {/if}
  {#each a.devices ?? [] as dv (dv.address + dv.port)}<Row icon="desktop" title={dv.purpose} note="in your network, {dv.address}{dv.port ? `, port ${dv.port}` : ', every port'}" />{/each}
  {#if a.hosts.length}
    <Hosts hosts={a.hosts} from={b.lookups.from} {busy} onexpect={admin ? expect : undefined} onask={admin ? ask : undefined} />
  {:else}
    <Row icon="net" title="No place looked up" note={b.lookups.since ? "in the last 7 days" : "where apps go is recorded from now on"} />
  {/if}
</div>

<span class="cap2 apc">AI models</span>
<div class="blk two">
  {#each uses as { p, u } (p.name + u.name)}
    <Row icon="spark" title={providerTitle(p)} note="{u.data} · {providerPlace(p)} · {tokens(u.input)} in, {tokens(u.output)} out this month · {p.inside ? 'free' : money(u.cost, b.models.currency)}" />
  {:else}
    <Row icon="spark" title={a.models.length ? "No model used this month" : "Asks no AI model"} note={a.models.length ? "what goes is counted once it does" : "nothing leaves for a provider"} />
  {/each}
  {#if admin && a.models.length && targets.length}
    <div class="pline chips" role="group" aria-label="Move its models to">
      {#each targets as t (t.model)}<button type="button" class:on={target === t.model} aria-pressed={target === t.model} onclick={() => (target = target === t.model ? "" : t.model)}>{t.inside ? `${t.title}, in your cell` : `${t.title}, ${t.provider}`}</button>{/each}
      {#if target}<button class="b p sm" disabled={busy} onclick={move}>Move them</button>{/if}
    </div>
  {/if}
</div>

<Tech cells={[["App", a.name], ["Way in", a.wayIn], ["Opens from", a.reach ?? "the cell's setting"], ["Groups", a.groups.join(", ") || "everyone"], ["Expected places", a.expected.join(", ") || "none"]]} />

<style>
  .ap-h {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    margin: 0 0 var(--s3);
  }
  .ap-s {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  .ap-n {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ap-z {
    font-size: var(--t-sm);
  }
  .ap-a a.b {
    text-decoration: none;
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .zs i {
    width: 7px;
    height: 7px;
    flex: none;
    border-radius: 50%;
    background: var(--ok);
  }
  .zs.warn i {
    background: var(--warn);
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
  }
  .apc {
    display: block;
    margin: var(--s4) 0 8px;
  }
  .blk {
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: 4px 16px;
  }
  .blk :global(.prow .mt.neu) {
    background: var(--surface);
  }
  .chips {
    gap: 6px;
  }
  .chips button {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    min-height: 28px;
    padding: 4px 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
    cursor: pointer;
  }
  .chips button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .faces {
    gap: 6px;
  }
  .faces > span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 10px 0 2px;
    border-radius: var(--r-pill);
    background: var(--surface);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .faces > span.dim {
    color: var(--mute);
  }
  .faces .fa {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: 10px;
    font-weight: 600;
  }
  .faces .dim .fa {
    opacity: 0.5;
  }
  .faces .lk {
    border: 0;
    background: none;
    padding: 0 4px;
    font: inherit;
    font-size: var(--t-cap);
  }
  .hint {
    flex: 1 1 200px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .hint.warn {
    color: var(--ink);
  }
  .acts {
    display: flex;
    gap: 6px;
    margin-left: auto;
  }
  @media (max-width: 520px) {
    .two :global(.prow) {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .two :global(.prow .tr) {
      grid-column: 2;
      justify-self: start;
    }
  }
</style>
