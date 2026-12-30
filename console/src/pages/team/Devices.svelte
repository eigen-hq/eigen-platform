<script lang="ts">
  // People's computers (E-623, E-740): is every one safe? Before anyone
  // joined, a computer explained says what one gets, with the one button
  // that starts it. After, the whole company sits side by side, each person
  // with their computer or its outline; a question on top lights up whose
  // computer answers it. Everybody else than admins and auditors sees their
  // own, explained. Under it what the company gives every computer and how it
  // keeps them safe (E-830). What a computer tells and does, word for word,
  // is one click deeper.
  import { api, must } from "../../lib/api/client";
  import { nameOf, peopleOf, type Group, type User } from "../../lib/team";
  import { ago } from "../../lib/time";
  import { upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import { plural } from "../../lib/text";
  import Glance from "../../ds/page/Glance.svelte";
  import Opens from "../../ds/page/Opens.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Anatomy from "../../ds/viz/Anatomy.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Laptop from "../../ds/viz/Laptop.svelte";
  import type { PageProps } from "../page";
  import AddDevice from "./AddDevice.svelte";
  import DeviceSetup from "./DeviceSetup.svelte";
  import DeviceSheet from "./DeviceSheet.svelte";
  import { appKeys, day, head, inviteMail, joinOf, lenses, mailTo, noteOf, partsOf, PRIVATE, PROMISE, signs, speaks, titleOf, toCome, type Code, type Device, type Devices, type Lens } from "./devices";
  import { mark } from "../../lib/logos";
  import Folded from "../../ds/page/Folded.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  let { role, admin, me }: PageProps = $props();
  const mine = $derived(role !== "admin" && role !== "auditor");

  let d = $state<Devices | null>(null);
  let users = $state<User[]>([]);
  let groups = $state<Group[]>([]);
  let failed = $state<unknown>(null);
  async function load(from = api) {
    try {
      const [v, u, g] = await Promise.all([mine ? from.GET("/v0/me/devices").then(must) : from.GET("/v0/devices").then(must), mine ? [] : from.GET("/v0/users").then(must), admin ? from.GET("/v0/groups").then(must) : []]);
      d = v;
      users = u;
      groups = g;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  // One more computer: the reader's own, told apart from those before it.
  let code = $state<Code | null>(null);
  let adding = $state(false);
  // Someone says a computer is gone: which one, then its goodbye.
  let picking = $state(false);
  let before = $state<string[]>([]);
  let joined = $state<Device>();
  const first = $derived(!!d?.devices.some((x) => x.state === "waiting"));
  const reload = upToDate(load, { every: () => (code || first ? 5000 : 30000) });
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

  const h = $derived(!d ? null : d.enabled ? head(d.devices, mine) : { title: "Is every computer safe?", dot: "" as const });
  $effect(() => dots.set("/devices", h?.dot || undefined));
  const people = $derived(peopleOf(users).filter((u) => u.active && !u.machine && !u.guest));
  const person = (name: string) => users.find((u) => u.username === name);
  const whose = (x: Device) => (person(x.person) ? nameOf(person(x.person)!) : x.person);
  const without = $derived(people.filter((u) => !d?.devices.some((x) => x.person === u.username)));
  const sub = $derived(
    !d?.enabled ? (admin ? "Nobody can say, until the computers tell it themselves. That takes one click here and a minute per person." : "An admin switches this on. Then you add yours in about a minute.")
    : !d.devices.length ? (mine ? "Add it in about a minute, and see at one look that it is safe." : "The computers can tell now. Each person adds their own in about a minute.")
    : !mine && without.length ? `${people.length - without.length} of ${people.length} people have a computer here` : "",
  );
  // What needs a hand first, then by person.
  const RANK = { lost: 0, left: 0.5, closed: 1, attention: 2, quiet: 3, unknown: 4, waiting: 5, good: 6, erased: 7 };
  const sorted = $derived([...(d?.devices ?? [])].sort((x, y) => RANK[x.state] - RANK[y.state] || whose(x).localeCompare(whose(y))));
  const gone = $derived(sorted.filter((x) => !["waiting", "lost", "erased"].includes(x.state)));

  let opened = $state("");
  let losing = $state(false);
  const open = (id: string, lost = false) => ((losing = lost), (opened = id));
  const shown = $derived(d?.devices.find((x) => x.id === opened));

  // A computer whose person left waits for the one word nobody else can say (E-898).
  const missing = (x: Device): Offer => ({
    key: `left-${x.id}`,
    say: `${titleOf(x)} has to come back: ${whose(x)} left.`,
    why: `${x.locked ? "It is locked" : "It locks itself as soon as it is on"}, so nobody gets at what is on it. Say so once you have it, and it opens for its next person.`,
    yes: "We have it back",
    run: async () => {
      must(await api.DELETE("/v0/devices/{id}/lost", { params: { path: { id: x.id } } }));
      reload.run();
      return { said: `Switch ${titleOf(x)} on: within a minute it unlocks and leaves the list.` };
    },
  });

  const offers = $derived.by((): (Offer | false | undefined)[] =>
    !d?.enabled || !admin ? [] : [...sorted.filter(toCome).map(missing), ...sorted.filter((x) => x.state === "lost" && !toCome(x)).map((x) => ({
      key: `lost-${x.id}`,
      say: `${titleOf(x)} is reported lost.`,
      why: x.erasing ? "It erases itself as soon as it is on." : x.locked ? "It is locked: nobody gets at what is on it." : "It locks itself as soon as it is on. Until then nobody gets into your apps with it.",
      yes: "Open",
      open: () => open(x.id),
    })), ...sorted.filter((x) => x.issues.length && (x.state === "closed" || x.state === "attention")).map((x) => {
      const u = person(x.person);
      const to = whose(x).split(/\s+/)[0]!;
      return u?.email && u.username !== me.username
        ? { key: `device-${x.id}`, say: `${to}'s computer: ${x.issues[0]!.say}.`, why: x.state === "closed" ? "Company apps are closed on it until then. The mail says what to do." : x.closes ? `Company apps close on it on ${day(x.closes)}. The mail says what to do.` : "Only the person at the computer can do it. The mail says how.", yes: `Write to ${to}`, href: mailTo(x, u.email, to) }
        : { key: `device-${x.id}`, say: `${titleOf(x)}: ${x.issues[0]!.say}.`, why: x.issues[0]!.do, yes: "Show me", open: () => open(x.id) };
    })],
  );

  // One question for all of them at once; whose computer answers it lights up.
  const asked = $derived(lenses(d?.devices ?? []));
  let lens = $state<Lens | "">("");
  const answers = (x: Device) => (!speaks(x) ? undefined : signs(x).find((s) => s.key === lens));
  const invited = $derived(without.filter((u) => u.email && u.username !== me.username));
  const link = `${location.origin}/devices`;
  // A large company: those without a computer are a face each only as far as they fit.
  const FEW = 11;
  const outlines = $derived(d?.enabled && !mine ? without.filter((u) => u.username !== me.username).slice(0, FEW) : []);
  const SYSTEMS = ["Ubuntu", "Debian", "Fedora"];
  let words = $state(false);

  let turning = $state(false);
  let turned = $state<{ error: unknown; on: boolean } | null>(null);
  async function turn(on: boolean) {
    turning = true;
    turned = null;
    try {
      d = must(await api.PUT("/v0/devices/switch", { body: { enabled: on } }));
      if (on) moment.show("happy", "Computers can join now.");
      else words = false;
    } catch (error) {
      turned = { error, on };
    } finally {
      turning = false;
    }
  }
</script>

{#snippet missed()}{#if turned}<div class="tf"><Failure error={turned.error} doing={turned.on ? "switching devices on" : "switching devices off"} onretry={() => turn(turned!.on)} /></div>{/if}{/snippet}

{#snippet never()}
  <div class="never">
    <span class="cap">Never leaves the computer</span>
    <ul>{#each PRIVATE as p}<li><span class="no"><Icon name={p.icon} size={16} /></span>{p.label}</li>{/each}</ul>
  </div>
{/snippet}

{#if failed && !d}
  <Unread what={mine ? "your computers" : "the computers"} error={failed} onretry={() => load()} />
{:else if !d || !h}
  <Waiting title={mine ? "Looking for your computer" : "Looking at the computers"} />
{:else}
  <Head title={h.title} {sub} dot={d.enabled && d.devices.length ? h.dot : "none"} about="Devices" />
  {#if failed}<Unread what={mine ? "your computers" : "the computers"} error={failed} stale onretry={() => load()} />{/if}

  <Front>
    {#snippet side()}{#if d}
      <Offers {offers} about="Devices" />
    {/if}{/snippet}
    {#snippet asks()}{#if d}
      {#if d.enabled || d.devices.length}
        <AskBand
          title={mine ? "Something wrong with your computer?" : "Something about a computer?"}
          placeholder={mine ? "My disk is full" : "A laptop was stolen"}
          about="Devices"
          deeds={[
            d.enabled && d.devices.length > 0 && { icon: "plus", label: "Add a computer", go: add },
            gone.length > 0 && { icon: "lock", label: "Lost or stolen", go: () => (gone.length === 1 ? open(gone[0]!.id, true) : (picking = true)) },
            d.enabled && admin && invited.length > 1 && d.devices.length > 0 && { icon: "mail", label: `Invite the ${invited.length} without one`, href: inviteMail(invited.map((u) => u.email!), link) },
          ]}
          suggest={mine ? ["How do I install updates?"] : ["Whose computer is not encrypted?", "Put Firefox on everyone's computer"]}
        />
      {:else if admin}
        <AskBand title="Not sure you need this?" placeholder="Which computers do you use?" about="Devices" suggest={["What happens when a laptop is stolen?", "We use Macs and Windows", "Do my people have to agree?"]} />
      {/if}
    {/if}{/snippet}
    {#if !d.enabled || !d.devices.length}
      <section class="dsec wide hero"><Fence>
        <Anatomy state="good" face parts={PROMISE} first="encryption" label="What a computer tells once it joined" />
        <div class="go">
          {#if d.enabled}
            <button class="b p big" onclick={add}>Add your computer</button>
            {#if !mine && invited.length}<a class="b big" href={inviteMail(invited.map((u) => u.email!), link)}><Icon name="mail" size={16} />Invite everyone</a>{/if}
          {:else if admin}
            <button class="b p big" disabled={turning} onclick={() => turn(true)}>{turning ? "One moment …" : d.devices.length ? "Switch devices on again" : "Turn it on"}</button>
          {/if}
        </div>
        {#if d.enabled && admin && !d.devices.length}<p class="back">No computer is here yet. <button type="button" class="lk" disabled={turning} onclick={() => turn(false)}>Switch devices off</button></p>{/if}
        {@render missed()}
        <div class="foot">
          {@render never()}
          <div class="join">
            <span class="cap">Can join today</span>
            <ul>{#each SYSTEMS as s (s)}<li><AppIcon title={s} mark={mark([s.toLowerCase()])} size={28} />{s}</li>{/each}</ul>
          </div>
        </div>
      </Fence></section>
    {/if}
    {#if mine && d.enabled}
      {#each sorted as x (x.id)}
        <section class="dsec wide own"><Fence>
          <div class="oh"><b>{x.state === "waiting" ? "Your new computer" : titleOf(x)}</b><span class="lks"><button type="button" class="lk" onclick={() => open(x.id)}>{x.issues.length || x.state === "lost" ? "What to do ›" : "Open ›"}</button></span></div>
          {#if x.state === "waiting"}<div class="wait"><Laptop state="waiting" size={200} /><small>It joined. Its first word comes within a minute.</small></div>
          {:else if x.state === "lost" || x.state === "erased"}<div class="wait"><Laptop state={x.state} size={200} /><small>{noteOf(x, ago)}</small></div>
          {:else}
            {#if x.state === "closed" || x.closes}<p class="until"><b>{x.state === "closed" ? "Company apps are closed on it." : `Company apps stay open until ${day(x.closes!)}.`}</b> {x.issues[0]?.say}. {x.issues[0]?.do}</p>{/if}
            <Anatomy state={x.state} os={x.os} parts={partsOf(x, ago)} label="What {titleOf(x)} told" />
            {#if x.apps.length}<div class="got"><span class="cap">From your company</span><ul>{#each x.apps as a (a.id)}<li><AppIcon title={a.name} mark={mark(appKeys(a))} size={28} />{a.name}{#if a.state !== "there"}<small>{a.state === "coming" ? "on its way" : "did not install yet"}</small>{/if}</li>{/each}</ul></div>{/if}
          {/if}
        </Fence></section>
      {/each}
    {:else if d.enabled || d.devices.length}
      <section class="dsec wide" class:still={!d.enabled} aria-label="Everyone's computers"><Fence>
        {#if d.devices.length && !phone.current}
          <div class="lens" role="group" aria-label="Show whose computer is">
            {#each asked as a (a.key)}
              <button type="button" class="q" class:on={lens === a.key} aria-pressed={lens === a.key} onclick={() => (lens = lens === a.key ? "" : a.key)}>
                <span class="q-b"><Bar pct={(a.ok / Math.max(1, a.of)) * 100} warn={a.warn > 0} label="" /></span>
                <span><b>{a.label}</b><small class:warn={a.warn > 0}>{a.ok === a.of ? (a.of === 1 ? "yes" : `all ${a.of}`) : `${a.ok} of ${a.of}`}</small></span>
              </button>
            {/each}
          </div>
        {/if}
        <ul class="desk">
          {#each sorted as x, i (x.id)}
            {@const s = lens ? answers(x) : undefined}
            <li class="cp {x.state}" class:dim={lens && s?.tone !== "warn" && s?.tone !== "open"} style:--i={i}>
              <Laptop state={!lens ? x.state : s?.tone === "ok" ? "good" : s?.tone === "warn" ? "attention" : "unknown"} os={x.os} size={phone.current ? 60 : undefined} />
              <button type="button" class="pick" onclick={() => open(x.id)}><b>{whose(x)}</b><small class={lens ? s?.tone : ""}>{lens ? (s?.say ?? "No word yet") : noteOf(x, ago)}</small></button>
            </li>
          {/each}
          {#each outlines as u (u.username)}
            <li class="cp gone" class:dim={lens}>
              <Laptop state="none" size={phone.current ? 60 : undefined} />
              {#if admin && u.email}<a class="pick" href={inviteMail([u.email], link)}><b>{nameOf(u)}</b><small class="lkc">Invite</small></a>
              {:else}<span class="pick"><b>{nameOf(u)}</b><small>None yet</small></span>{/if}
            </li>
          {/each}
          {#if without.length - outlines.length > 1}<li class="cp gone"><span class="n">+{without.length - outlines.length}</span><span class="pick"><b>more people</b><small>None yet</small></span></li>{/if}
          {#if d.enabled && d.devices.length && !d.devices.some((x) => x.person === me.username)}
            <li class="slot"><button type="button" onclick={add}><span class="plus"><Icon name="plus" size={20} /></span><b>Add your computer</b><small>About a minute</small></button></li>
          {/if}
        </ul>
      </Fence></section>
    {/if}
  </Front>
  <div class="dgrid">

    {#if d.enabled && !mine}<DeviceSetup bind:d {admin} {groups} />{/if}

    {#if d.enabled && d.devices.length}
      <Folded icon="shield" title="What a computer tells" is="never files, websites or messages">
    <section class="dsec wide strip"><Fence>
        {@render never()}
        <button type="button" class="lk" onclick={() => (words = true)}>What a computer tells and does ›</button>
      </Fence></section></Folded>
    {/if}
  </div>
{/if}

{#if shown && d}
  <DeviceSheet d={shown} mine={mine || shown.person === me.username} {admin} lose={losing} who={whose(shown)} email={person(shown.person)?.email} removeCommand={d.removeCommand} removable={mine || admin || shown.person === me.username} onclose={() => (opened = "")} onchanged={reload.run} onremoved={() => ((opened = ""), reload.run())} />
{/if}
{#if adding}<AddDevice bind:code {joined} onclose={() => (adding = false)} onshow={(id) => ((adding = false), open(id))} onwords={() => (words = true)} />{/if}
{#if picking}
  <Sheet title="Which computer is gone?" icon="lock" onclose={() => (picking = false)}>
    <ul class="whom">
      {#each gone as x (x.id)}<li><button type="button" onclick={() => ((picking = false), open(x.id, true))}><Laptop state={x.state} os={x.os} size={56} /><b>{mine ? titleOf(x) : whose(x)}</b></button></li>{/each}
    </ul>
  </Sheet>
{/if}
{#snippet tells()}<dl class="tells">{#each d?.reports ?? [] as r}<div><dt>{r.what}</dt><dd>{r.why}</dd></div>{/each}</dl>{/snippet}
{#snippet can()}
  <dl class="tells">{#each d?.acts ?? [] as r}<div><dt>{r.what}</dt><dd>{r.why}</dd></div>{/each}</dl>
  <p class="small">For this its program runs with full rights on the computer. It does nothing beyond this list.</p>
{/snippet}
{#snippet stop()}
  <p class="small">Nothing comes in any more, and the company's settings go from every computer. Apps stay, and a locked computer stays locked. You can turn it on again at any time.</p>
  <button class="b warn" disabled={turning} onclick={() => turn(false)}>Turn off</button>
  {@render missed()}
{/snippet}
{#if words && d}
  <Sheet title="What a computer tells and does" icon="eye" mid onclose={() => (words = false)}>
    <Glance says="A computer tells how safe it is. Never files, websites or messages.">
      {#snippet pic()}<Anatomy state="good" face parts={PROMISE.map((p) => ({ ...p, story: undefined }))} label="What a computer tells" />{/snippet}
      <Opens
        lines={[
          { key: "tells", icon: "eye", name: "What it tells", is: "once a minute", body: tells },
          { key: "acts", icon: "wrench", name: "What the company can do on it", is: plural(d.acts.length, "thing"), body: can },
          admin && d.enabled && { key: "off", icon: "x", name: "Switch devices off", body: stop },
        ]}
      />
    </Glance>
  </Sheet>
{/if}

<style>
  .top {
    margin-top: var(--s8);
  }
  .hero {
    padding: var(--s8) var(--s6) var(--s5);
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
    margin-top: var(--s6);
  }
  .back {
    margin: var(--s4) 0 0;
    text-align: center;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .go:empty {
    display: none;
  }
  .hero .b.big {
    height: var(--h-l);
    padding: 0 22px;
    gap: 8px;
    font-size: var(--t-body);
  }
  .foot {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: var(--s5) var(--s8);
    margin-top: var(--s8);
    padding-top: var(--s5);
    border-top: 1px solid var(--hl);
  }
  .cap {
    display: block;
    margin-bottom: 10px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .never ul,
  .got ul,
  .join ul {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 18px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .never li,
  .got li,
  .join li {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .no {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--mute);
  }
  .strip {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s4) var(--s8);
  }
  .strip .never {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px var(--s5);
  }
  .strip .cap {
    margin: 0;
  }
  .strip .lk {
    background: none;
    padding: 0;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--link);
  }
  .oh {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    margin-bottom: var(--s4);
  }
  .oh b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .lks {
    display: flex;
    gap: var(--s4);
  }
  .until {
    margin: 0 0 var(--s4);
    max-width: 68ch;
    font-size: var(--t-body);
    line-height: 1.5;
    color: var(--t2);
  }
  .until b {
    color: var(--ink);
    font-weight: 600;
  }
  .got {
    margin-top: var(--s5);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .got li small {
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .oh .lk {
    background: none;
    font-size: var(--t-sm);
    color: var(--link);
  }
  .wait {
    display: grid;
    justify-items: center;
    gap: var(--s4);
    padding: var(--s6) 0;
  }
  .lens {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--s3);
    margin-bottom: var(--s5);
  }
  .q {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-direction: row-reverse;
    gap: 8px var(--s4);
    min-width: 0;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--hl);
    text-align: left;
    transition: background var(--d1) var(--ease), box-shadow var(--d1) var(--ease);
  }
  .q:hover {
    background: var(--tint-ink);
  }
  .q.on {
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .q b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .q small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .q small.warn {
    color: var(--warn-ink);
  }
  .q-b {
    flex: 0 1 120px;
  }
  .desk {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(46%, 146px), 1fr));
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
    transition: translate var(--d2) var(--ease), opacity var(--d2) var(--ease);
  }
  .cp:hover {
    translate: 0 -3px;
  }
  .cp.dim {
    opacity: 0.45;
  }
  .gone {
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .n {
    display: grid;
    place-items: center;
    aspect-ratio: 148 / 85;
    width: 100%;
    max-width: 148px;
    font-size: var(--t-num);
    font-weight: 600;
    color: var(--mute);
  }
  .pick {
    display: grid;
    gap: 2px;
    max-width: 100%;
    padding: 0;
    background: none;
    color: inherit;
    text-align: center;
    text-decoration: none;
  }
  :is(a, button).pick::after {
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
  .gone .pick b {
    color: var(--t2);
    font-weight: 500;
  }
  .pick small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .pick .lkc {
    color: var(--link);
  }
  :is(.attention, .closed) .pick small:not(.ok, .open),
  .pick small.warn {
    color: var(--warn-ink);
  }
  .slot button {
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 2px;
    width: 100%;
    height: 100%;
    min-height: 168px;
    padding: var(--s4) var(--s3);
    border-radius: var(--r-lg);
    background: var(--tint-ink);
    transition: background var(--d1) var(--ease);
  }
  .slot button:hover {
    background: var(--tint2);
  }
  .plus {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    margin-bottom: 10px;
    border-radius: 50%;
    background: var(--primary);
    color: var(--on-primary);
  }
  .slot b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .slot small,
  .small,
  .wait small {
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .small {
    margin: var(--s3) 0;
  }
  .sh {
    margin: var(--s6) 0 var(--s3);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .tells {
    display: grid;
    gap: var(--s3);
    margin: 0;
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
    margin-top: var(--s4);
  }
  @container sec (max-width: 560px) {
    .q {
      flex-direction: column-reverse;
      align-items: flex-start;
      padding: 10px 12px;
    }
    .beads {
      justify-content: flex-start;
    }
  }
  /* On a phone a list, each computer a line (E-1613). */
  @media (max-width: 720px) {
    .dsec:has(> :global(*) > .desk),
    .dsec:has(> .desk) {
      padding: 6px 0;
    }
    .desk {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
    }
    .cp,
    .gone {
      grid-template-columns: 60px minmax(0, 1fr);
      justify-items: stretch;
      align-items: center;
      align-content: center;
      min-height: 68px;
      padding: 8px 16px 8px 12px;
      border-radius: 0;
      background: none;
      box-shadow: none;
      text-align: left;
    }
    .cp:hover {
      translate: none;
    }
    .cp .pick {
      justify-items: start;
      text-align: left;
    }
    .pick b {
      font-weight: 500;
    }
    .pick small {
      font-size: var(--t-sm);
    }
    .cp .n {
      font-size: var(--t-body);
    }
    .slot {
      display: none;
    }
  }
</style>
