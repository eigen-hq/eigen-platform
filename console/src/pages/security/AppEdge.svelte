<script lang="ts">
  // One app at the cell's edge (E-511), as a sheet: who may open it and who
  // did, how it is reached, the outside places it looked up and what it
  // sent to AI providers. An admin narrows who opens it, changes from where,
  // cuts or allows its internet, moves its models or asks Ops; a change they
  // may decide takes effect at once, with the way back. An auditor reads.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { appOfUse, audience, money, nameOf, providerLogo, providerTitle, tokens, wayIn, type BApp, type BHost, type Boundary } from "../../lib/boundary";
  import type { Change } from "../../lib/change";
  import { mark as logoMark, type Mark } from "../../lib/logos";
  import { reachLabel, reaches, type Reach } from "../../lib/phase";
  import { itemPath } from "../../lib/route";
  import { failureAsk } from "../../lib/task";
  import { initials } from "../../lib/team";
  import { andList } from "../../lib/deploy";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import { ask as handOver } from "../../shell/ask.svelte";
  import { waits } from "../backups/shared";
  import EdgeLine from "./EdgeLine.svelte";
  import Hosts from "./Hosts.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { groupName, groupNames } from "../../lib/groupname";

  let { b, a, admin, mark, onchanged }: { b: Boundary; a: BApp; admin: boolean; mark?: Mark; onchanged: () => unknown } = $props();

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
  const uses = $derived(b.models.providers.flatMap((p) => p.users.filter((u) => appOfUse(u) === a.name).map((u) => ({ p, u }))));
  const targets = $derived(b.models.targets.filter((t) => !a.models.every((m) => m.model === t.model)));
  const doorIcon: IconName = $derived(a.kind === "block" ? "db" : a.kind === "noWeb" ? "server" : a.wayIn === "none" ? "globe" : a.wayIn === "oidc" ? "key" : "lock");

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
  const DONE = "Done.";
  const outcome = async (c: Change) => (waits(c) ? "Asked for. Someone says yes under Changes." : DONE);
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
      failureAsk([`The app ${a.name} looked up a place on the internet ${plural(h.lookups + h.refused, "time")} in the last 7 days${h.new ? `, first on ${h.first.slice(0, 10)}, which is new for it` : ""}${h.refused ? ", and the cell refused it because the app reaches nothing outside" : ""}. Its name:`], h.host, "Why does it reach that place, is it expected for this app, and what should we do?"),
      `the app ${a.name}, In and out`,
      true,
    );
</script>

<EdgeLine {a} {mark} />

{#if done}<Notice>{done}{#if back}<button class="lk" disabled={busy} onclick={() => back?.()}>Undo</button>{/if}</Notice>{/if}
{#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
{#if a.waiting}<Notice kind="note">{plural(a.waiting, "change")} of {a.title} {a.waiting === 1 ? "waits" : "wait"} for a decision. <a class="lk" href="/changes">Changes ›</a></Notice>{/if}

<span class="cap2 apc">Who gets in</span>
<div class="blk">
  <Row icon="team" title="Who can open it" note={audience(b, a)}>
    {#snippet trail()}{#if narrowable && !picked}<button class="b sm" onclick={pickGroups}>Change</button>{/if}{/snippet}
  </Row>
  {#if picked && groups}
    <div class="pline chips" role="group" aria-label="Who may open {a.title}">
      {#each groups as g (g.name)}
        {@const on = picked.includes(g.name)}
        <button type="button" class:on aria-pressed={on} onclick={() => toggle(g.name)}>{#if on}<Icon name="check" size={12} />{/if}{groupName(g.name)}</button>
      {/each}
    </div>
    <div class="pline">
      <span class="hint">{picked.length ? `Only ${groupNames(picked).join(", ")}` : "No group: everyone who works here"}.</span>
      <span class="acts"><button class="b sm" onclick={() => (picked = null)}>Cancel</button><button class="b p sm" disabled={busy} onclick={() => narrow(picked ?? [], [...a.groups])}>Change it</button></span>
    </div>
  {/if}
  {#if people.length && a.wayIn !== "none"}
    <div class="pline faces" aria-label="People who may open it">
      {#each shown as p (p)}<span class:dim={!signed.has(p)} title="{nameOf(b, p)}, {signed.has(p) ? 'signed in within 30 days' : 'not signed in within 30 days'}"><span class="fa" data-i={initials(nameOf(b, p))}></span>{nameOf(b, p)}</span>{/each}
      {#if people.length > shown.length}<button class="lk" onclick={() => (allPeople = true)}>All {people.length}</button>{/if}
    </div>
  {/if}
  {#if a.guests?.length}
    <Row icon="login" title="From outside" note={andList(a.guests.map((g) => g.name || g.username))} href={a.guests.length === 1 ? itemPath("/team", a.guests[0]!.username) : "/team"} />
  {/if}
  {#each a.usedBy as u (u.app)}
    <Row icon="apps" title="Also through {u.title}" note="as the person signed in{u.groups.length ? `, for ${groupNames(u.groups).join(', ')}` : ''}" href={itemPath("/apps", u.app)} />
  {/each}
  {#each a.appTools as u (u.app)}
    <Row icon="apps" title="Uses {u.title}" note="as the person signed in{u.groups.length ? `, for ${groupNames(u.groups).join(', ')}` : ''}{u.tools ? '' : u.here ? '; no tools now' : '; not in the cell yet'}" href={u.here ? itemPath("/apps", u.app) : undefined} />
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
    <Row icon="warn" title="{[a.ports.length && plural(a.ports.length, 'port'), a.names.length && plural(a.names.length, 'extra name')].filter(Boolean).join(' and ')} without a sign-in">
      {#snippet trail()}<button class="b sm" aria-expanded={doors} onclick={() => (doors = !doors)}>{doors ? "Hide" : "Show"}</button>{/snippet}
    </Row>
    {#if doors}
      {#each a.ports as p (p.port + p.protocol)}<Row icon="net" title="Port {p.port}, {p.protocol}{p.name ? `, ${p.name}` : ''}" />{/each}
      {#each a.names as n (n)}<Row icon="globe" title={n} />{/each}
    {/if}
  {/if}
  {#if a.domain}<Row icon="globe" title="Your own name" note="{a.domain}{a.aliases?.length ? `, also ${a.aliases.join(', ')}` : ''}" />{/if}
</div>

<span class="cap2 apc">Where it goes</span>
<div class="blk">
  <Row icon={a.internet ? "globe" : "lock"} title={a.internet ? "Reaches the internet" : "Reaches nothing outside"} note={a.internet ? `${a.outbound.length ? `ports ${a.outbound.map((o) => (o.port ? `${o.port}/${o.protocol ?? "TCP"}` : "of every kind")).join(", ")}` : ""}` : a.owner ? `until ${nameOf(b, a.owner)} allows it` : ""}>
    {#snippet trail()}
      {#if admin && company && a.kind !== "noWeb" && !cutting}
        {#if a.internet}<button class="b sm" onclick={() => (cutting = true)}>Cut it</button>{:else}<button class="b sm" disabled={busy} onclick={() => internet(true)}>Allow it</button>{/if}
      {/if}
    {/snippet}
  </Row>
  {#if cutting}
    <div class="pline">
      <span class="hint warn">{a.title} loses {a.hosts.length ? `${a.hosts.slice(0, 3).map((h) => h.host).join(", ")}${a.hosts.length > 3 ? ` and ${a.hosts.length - 3} more` : ""}` : "every place on the internet"}.</span>
      <span class="acts"><button class="b sm" onclick={() => (cutting = false)}>Keep it</button><button class="b p sm" disabled={busy} onclick={() => internet(false)}>Cut it off</button></span>
    </div>
  {/if}
  {#each a.devices ?? [] as dv (dv.address + dv.port)}<Row icon="desktop" title={dv.purpose} note="in your network, {dv.address}{dv.port ? `, port ${dv.port}` : ', every port'}" />{/each}
  {#if a.hosts.length}
    <Hosts hosts={a.hosts} from={b.lookups.from} {busy} onexpect={admin ? expect : undefined} onask={admin ? ask : undefined} />
  {:else}
    <Row icon="net" title="No place looked up" note={b.lookups.since ? "in 7 days" : "recorded from now on"} />
  {/if}
</div>

<span class="cap2 apc">AI models</span>
<div class="blk">
  {#each uses as { p, u } (p.name + u.name)}
    {@const m = p.inside ? undefined : logoMark(providerLogo(p))}
    {@const note = `${u.data} · ${tokens(u.input + u.output)} tokens · ${p.inside ? "in your cell" : money(u.cost, b.models.currency)}`}
    {#if m}
      <Row title={providerTitle(p)} {note}>{#snippet lead()}<AppIcon title={providerTitle(p)} mark={m} size={32} />{/snippet}</Row>
    {:else}
      <Row icon="spark" title={providerTitle(p)} {note} />
    {/if}
  {:else}
    <Row icon="spark" title={a.models.length ? "No model used this month" : "Asks no AI model"} />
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
</style>
