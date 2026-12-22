<script lang="ts">
  // People's computers (E-623): who has which, and whether each is healthy,
  // up to date and encrypted. Admins and auditors see everyone's; everybody
  // else sees their own and adds one here. Off until an admin switches it on.
  // What a computer tells stands on the page, as the API words it.
  import { api, must } from "../../lib/api/client";
  import { nameOf, peopleOf, type User } from "../../lib/team";
  import { ago } from "../../lib/time";
  import { visit } from "../../lib/visit";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Folk from "../../ds/viz/Folk.svelte";
  import Laptop from "../../ds/viz/Laptop.svelte";
  import type { PageProps } from "../page";
  import AddDevice from "./AddDevice.svelte";
  import DeviceSheet from "./DeviceSheet.svelte";
  import { head, joinOf, mailTo, noteOf, signs, titleOf, type Code, type Device, type Devices } from "./devices";

  let { role, admin, me }: PageProps = $props();
  const mine = $derived(role !== "admin" && role !== "auditor");

  let d = $state<Devices | null>(null);
  let users = $state<User[]>([]);
  let failed = $state<unknown>(null);
  async function load(from = api) {
    try {
      const [v, u] = await Promise.all([mine ? from.GET("/v0/me/devices").then(must) : from.GET("/v0/devices").then(must), mine ? [] : from.GET("/v0/users").then(must)]);
      d = v;
      users = u;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  const reload = visit(load);
  $effect(() => () => reload.stop());

  // One more computer: the reader's own, told apart from those before it.
  let code = $state<Code | null>(null);
  let adding = $state(false);
  let before = $state<string[]>([]);
  let joined = $state<Device>();
  const first = $derived(!!d?.devices.some((x) => x.state === "waiting"));
  $effect(() => {
    reload.run();
    const t = setInterval(reload.run, code || first ? 5000 : 30000);
    return () => clearInterval(t);
  });
  function add() {
    adding = true;
    if (code) return;
    joined = undefined;
    before = (d?.devices ?? []).map(joinOf);
  }
  $effect(() => {
    const x = code && d?.devices.find((y) => y.person === me.username && !before.includes(joinOf(y)));
    if (!x) return;
    joined = x;
    code = null;
    moment.show("happy", `${titleOf(x)} joined.`);
  });

  const h = $derived(!d ? null : d.enabled ? head(d.devices, mine) : { title: "Devices are switched off.", dot: "" as const });
  $effect(() => dots.set("/devices", h?.dot || undefined));
  const people = $derived(peopleOf(users).filter((u) => u.active && !u.machine));
  const person = (name: string) => users.find((u) => u.username === name);
  const whose = (x: Device) => (person(x.person) ? nameOf(person(x.person)!) : x.person);
  const without = $derived(people.filter((u) => !d?.devices.some((x) => x.person === u.username)));
  const sub = $derived(!d?.enabled ? "" : !mine && people.length ? `${people.length - without.length} of ${people.length} people have a computer here` : "");
  // What needs a hand first, then by person.
  const RANK = { attention: 0, quiet: 1, unknown: 2, waiting: 3, good: 4 };
  const sorted = $derived([...(d?.devices ?? [])].sort((x, y) => RANK[x.state] - RANK[y.state] || whose(x).localeCompare(whose(y))));

  let opened = $state("");
  const shown = $derived(d?.devices.find((x) => x.id === opened));

  const offers = $derived.by((): (Offer | false | undefined)[] =>
    !d?.enabled || !admin ? [] : sorted.filter((x) => x.state === "attention").map((x) => {
      const u = person(x.person);
      const to = whose(x).split(/\s+/)[0]!;
      return u?.email && u.username !== me.username
        ? { key: `device-${x.id}`, say: `${to}'s computer: ${x.issues[0]!.say}.`, why: "Only the person at the computer can do it. The mail says how.", yes: `Write to ${to}`, href: mailTo(x, u.email, to) }
        : { key: `device-${x.id}`, say: `${titleOf(x)}: ${x.issues[0]!.say}.`, why: x.issues[0]!.do, yes: "Show me", open: () => (opened = x.id) };
    }),
  );

  let turning = $state(false);
  let turned = $state<{ error: unknown; on: boolean } | null>(null);
  let sure = $state(false);
  async function turn(on: boolean) {
    turning = true;
    turned = null;
    try {
      d = must(await api.PUT("/v0/devices/switch", { body: { enabled: on } }));
      sure = false;
      if (on) moment.show("happy", "Computers can join now.");
    } catch (error) {
      turned = { error, on };
    } finally {
      turning = false;
    }
  }
</script>

{#snippet missed()}{#if turned}<div class="tf"><Failure error={turned.error} doing={turned.on ? "switching devices on" : "switching devices off"} onretry={() => turn(turned!.on)} /></div>{/if}{/snippet}

{#if failed}
  <div class="head"><Failure error={failed} doing="reading the computers" onretry={() => load()} /></div>
{:else if !d || !h}
  <Waiting title={mine ? "Looking for your computer" : "Looking at the computers"} />
{:else}
  <Head title={h.title} {sub} dot={h.dot} about="Devices" />

  <div class="dgrid top">
    {#if !d.enabled}
      <section class="dsec wide off">
        <Laptop state="off" size={180} />
        <div>
          <h2>{d.devices.length ? "Nothing new comes in right now" : "See every computer at one look"}</h2>
          <p>{admin ? "People add their own computers. Each then says whether it is encrypted, up to date and has room left, and nothing else." : "An admin switches this on. Until then no computer joins."}</p>
          {#if admin}<button class="b p" disabled={turning} onclick={() => turn(true)}>Switch devices on</button>{@render missed()}{/if}
        </div>
      </section>
    {/if}
    <Offers {offers} about="Devices" />

    {#if d.enabled || d.devices.length}
      <section class="dsec wide" class:still={!d.enabled} aria-label={mine ? "Your computers" : "Everyone's computers"}>
        <ul class="desk">
          {#each sorted as x, i (x.id)}
            <li class="cp {x.state}" style:--i={i}>
              <Laptop state={x.state} os={x.os} />
              <button type="button" class="pick" onclick={() => (opened = x.id)}><b>{mine ? titleOf(x) : whose(x)}</b><small>{noteOf(x, ago)}</small></button>
              {#if x.state !== "waiting"}
                <span class="signs" role="img" aria-label={signs(x).map((s) => s.say).join(", ")}>{#each signs(x) as s (s.key)}<span class={s.tone} title={s.say}><Icon name={s.icon} size={15} /></span>{/each}</span>
              {/if}
            </li>
          {/each}
          {#if d.enabled}
            <li class="slot"><button type="button" onclick={add}><Icon name="plus" size={20} /><b>{d.devices.some((x) => x.person === me.username) ? "Add another of yours" : "Add your computer"}</b><small>One line, about a minute</small></button></li>
          {/if}
        </ul>
      </section>
    {/if}

    {#if d.enabled && !mine && without.length}
      <Section icon="team" title="No computer here yet" statement="{without.length} of {people.length} people">
        <Folk who={without.map((u) => ({ key: u.username, name: nameOf(u), dim: true, href: `/team/${encodeURIComponent(u.username)}` }))} />
        <p class="small">Each adds their own, signed in on it: Settings, Your computers.</p>
      </Section>
    {/if}

    <Section icon="eye" title="What a computer tells" statement="This, and nothing else">
      <dl class="tells">{#each d.reports as r (r.what)}<div><dt>{r.what}</dt><dd>{r.why}</dd></div>{/each}</dl>
      <p class="small">No files, no websites, no programs, no place. The question is fixed on the computer; nobody can ask it another one from here.</p>
      {#if admin && d.enabled}
        {#if sure}
          <p class="small">What computers send is thrown away then. The list stays as it is.</p>
          <div class="acts"><button class="b warn" disabled={turning} onclick={() => turn(false)}>Switch off</button><button class="b" onclick={() => (sure = false)}>Keep it on</button></div>
          {@render missed()}
        {:else}<button type="button" class="lk sm" onclick={() => (sure = true)}>Switch devices off</button>{/if}
      {/if}
    </Section>
  </div>
{/if}

{#if shown && d}
  <DeviceSheet d={shown} mine={mine || shown.person === me.username} who={whose(shown)} email={person(shown.person)?.email} removeCommand={d.removeCommand} removable={mine || admin || shown.person === me.username} onclose={() => (opened = "")} onremoved={() => ((opened = ""), reload.run())} />
{/if}
{#if adding}<AddDevice bind:code {joined} onclose={() => (adding = false)} onshow={(id) => ((adding = false), (opened = id))} />{/if}

<style>
  .head {
    padding: calc(var(--s8) + var(--s4)) var(--pad) 0;
  }
  .top {
    margin-top: var(--s8);
  }
  .off {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s5) var(--s8);
  }
  .off > div {
    flex: 1 1 280px;
    min-width: 0;
  }
  .off h2 {
    margin: 0;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .off p {
    max-width: 52ch;
    margin: 6px 0 var(--s4);
    color: var(--t2);
  }
  .desk {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 200px), 1fr));
    gap: var(--s3);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .still .cp {
    opacity: 0.6;
  }
  .cp {
    position: relative;
    display: grid;
    justify-items: center;
    align-content: start;
    gap: var(--s3);
    min-width: 0;
    padding: var(--s5) var(--s3) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    text-align: center;
    transition: translate var(--d2) var(--ease);
  }
  .cp:hover {
    translate: 0 -3px;
  }
  .pick {
    display: grid;
    gap: 2px;
    max-width: 100%;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    text-align: center;
    cursor: pointer;
  }
  .pick::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: var(--r-lg);
  }
  .pick:focus-visible {
    outline: 0;
  }
  .pick:focus-visible::after {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .pick b {
    font-size: var(--t-body);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .pick small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .attention .pick small {
    color: var(--warn-ink);
  }
  .signs {
    display: flex;
    gap: 14px;
    color: var(--mute);
  }
  .signs span {
    display: grid;
    opacity: 0.55;
  }
  .signs .ok {
    color: var(--ok);
    opacity: 1;
  }
  .signs .warn {
    color: var(--warn);
    opacity: 1;
  }
  .slot button {
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 4px;
    width: 100%;
    height: 100%;
    min-height: 200px;
    padding: var(--s4);
    border: 0;
    border-radius: var(--r-lg);
    background: color-mix(in oklch, var(--ink) 3%, transparent);
    color: inherit;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .slot button:hover {
    background: var(--tint-ink);
  }
  .slot b {
    margin-top: 6px;
    font-size: var(--t-body);
    font-weight: 600;
  }
  .slot small,
  .small {
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .small {
    margin: var(--s3) 0;
  }
  .tells {
    display: grid;
    gap: var(--s3);
    margin: var(--s4) 0 0;
  }
  .tells dt {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .tells dd {
    margin: 1px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .acts {
    display: flex;
    gap: 8px;
  }
  .tf {
    margin-top: var(--s3);
  }
</style>
