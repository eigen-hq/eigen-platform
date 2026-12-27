<script lang="ts">
  // What the cell makes of it (E-680): the few apps that do what the person
  // said, each with the words that asked for it, and what of the cell itself
  // goes with them. One yes sets all of it up; everything can be left out,
  // put back or added first. What the machine has no room for is said here,
  // with the way to more, and starts by itself once there is some.
  import { untrack } from "svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { arrived, say } from "@cell/ui/keyboard";
  import type { IconName } from "@cell/ui/icons";
  import { EXTRAS } from "../../lib/extras";
  import { nowhere, roomless, takes, waiting } from "../../lib/fits";
  import { because, callOf, listed, quoted, understood } from "../../lib/onboard";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf } from "../../lib/room";
  import Switch from "../deploy/Switch.svelte";
  import type { Grow } from "../storage/grow.svelte";
  import NoRoom from "../storage/NoRoom.svelte";
  import type { Onboard } from "./onboard.svelte";

  let { on, title = $bindable(), busy, grow, onyes, onback }: { on: Onboard; title?: HTMLElement; busy: boolean; /** The way to one more machine. */ grow: Grow; onyes: () => void; onback: () => void } = $props();
  // Going back empties the plan; the page that leaves still shows it.
  const plan = $derived(on.plan ?? untrack(() => on.plan)!);
  const words = $derived([...plan.apps.flatMap((a) => a.for), ...plan.own, ...plan.gaps].flatMap((n) => n.words));
  const logo = (name: string) => mark(logoKeys({ name, title: on.entry(name)?.title, spec: on.entry(name)?.manifest }));
  const says = (name: string) => on.entry(name)?.description ?? "";
  const taken = $derived(on.services.filter(on.takes));
  // All of it is weighed by the one rule, again with every change to it.
  $effect(() => {
    const apps = on.wanted.map((a) => a.name).filter((n) => !on.here.some((a) => a.name === n)), services = taken.map((s) => s.name);
    untrack(() => void on.weigh(apps, services));
  });
  const room = $derived(on.weighed);
  const now = $derived(takes(room));
  const waits = $derived(waiting(room).length > 0);
  const one = $derived(waiting(room).length === 1);
  const how = $derived(new Map((room?.wishes ?? []).map((w) => [`${w.kind}/${w.name}`, w])));
  // What happens without more room.
  const without = $derived.by(() => {
    const it = one ? "it" : "them";
    if (waiting(room).every(nowhere)) return `Add ${it} from the catalog once you have one.`;
    return on.chosen.length ? `I set up the rest now; ${one ? "this starts by itself" : "these start by themselves"} once there is room.` : `${one ? "It starts by itself" : "They start by themselves"} once there is room.`;
  });
  // It shows further down: whoever listens hears it when it comes and when it is solved.
  const short = $derived(waits ? roomless(waiting(room)) : "");
  let missed = false;
  $effect(() => {
    if (short || missed) say(short || "There is room for all of it now.");
    missed = !!short;
  });
  const mail = $derived(on.steps.find((s) => s.id === "mail")?.found);
  let shelf = $state(false);
  const rest = $derived(on.catalog.filter((e) => !e.perPerson && !on.list.some((a) => a.name === e.name) && !on.here.some((a) => a.name === e.name)).sort((a, b) => callOf(a).localeCompare(callOf(b))));
  const ALWAYS: [IconName, string][] = [["key", "One sign-in for all of it"], ["shield", "Protected from day one"], ["up", "Updates by itself"], ["wrench", "Repairs by itself"]];
</script>

<p class="over">{plan.guess ? "Something to begin with." : "Here is what I would set up."}</p>
<h1 bind:this={title} tabindex="-1">{plan.guess ? "This is where most companies start." : `This fits ${on.called || "you"}.`}</h1>
{#if plan.guess && on.about.trim()}<p class="why">I could not tell from this what you need, so I begin with what nearly every company uses. Say a little more, or add what you miss.</p>
{:else if on.about.trim() && words.length}<p class="why said"><q>{#each understood(on.about.trim(), words) as p, i (i)}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}</q></p>{/if}

<ul class="apps">
  {#each on.list as a, i (a.name)}
    {@const inside = !on.out.has(a.name)}
    {@const tight = on.waiting.some((x) => x.name === a.name)}
    <li class:off={!inside} style:--i={i}>
      <AppIcon title={a.title} mark={logo(a.name)} size={44} />
      <div>
        <b>{callOf(a)}{#if callOf(a) !== a.title}<small>{a.title}</small>{/if}</b>
        <span>{inside ? because(a) : "Left out."}{#if tight && inside}{" "}<i>{nowhere(how.get(`app/${a.name}`)) ? "None of your machines can run it yet." : "It waits for room."}</i>{:else if inside && how.get(`app/${a.name}`)?.fits === "unknown"}{" "}<i>How much room it takes shows once it runs.</i>{:else if inside && how.get(`app/${a.name}`)?.why}{" "}<i>{how.get(`app/${a.name}`)?.why}</i>{/if}</span>
        {#if inside && says(a.name)}<em>{says(a.name)}</em>{/if}
      </div>
      {#if inside}<button type="button" class="x" use:arrived aria-label="Leave out {callOf(a)}" onclick={() => on.out.add(a.name)}><Icon name="x" size={14} /></button>
      {:else}<button type="button" class="b sm" use:arrived onclick={() => on.out.delete(a.name)}><Icon name="undo" size={12} />Put back<span class="vh"> {callOf(a)}</span></button>{/if}
    </li>
  {/each}
  {#each plan.own as o (o.capability)}
    <li>
      <span class="none"><Icon name="cloud" size={18} /></span>
      <div><b>{o.title}</b><span>{quoted(o.words) ? `You said ${quoted(o.words)}. ` : ""}{o.says}{o.capability === "mail" && mail ? " Yours can stay where it is as long as you like." : ""}</span></div>
    </li>
  {/each}
  {#if plan.gaps.length}
    <li>
      <span class="none"><Icon name="search" size={18} /></span>
      <div><b>{listed(plan.gaps.map((g) => g.title))}</b><span>{plan.gaps.length === 1 ? "Nothing in my catalog does this yet. Bring the app you like later, and I run it like the others." : "Nothing in my catalog does these yet. Bring the apps you like later, and I run them like the others."}</span></div>
    </li>
  {/if}
</ul>

{#if rest.length}
  <div class="shelf">
    <button type="button" class="lk" aria-expanded={shelf} onclick={() => (shelf = !shelf)}><Icon name="plus" size={14} />Something else</button>
    {#if shelf}
      <div class="grid" role="group" aria-label="More apps">
        {#each rest as e (e.name)}
          <button type="button" onclick={() => (on.add(e), say(`${callOf(e)} is in.`))} title={e.description}><AppIcon title={e.title} mark={logo(e.name)} size={32} /><span><b>{callOf(e)}</b><small>{e.title}</small></span></button>
        {/each}
      </div>
    {/if}
  </div>
{/if}

{#if on.services.length}
  <h2>What your cell can do beside them</h2>
  <ul class="apps with">
    {#each on.services as s (s.name)}
      {@const yes = on.takes(s)}
      <li class:off={!yes}>
        <span class="none"><Icon name={EXTRAS[s.name].icon} size={18} /></span>
        <div><b>{s.title}</b><span>{s.says}{#if on.tight(s)}{" "}<i>It waits for room.</i>{/if}</span><em>{s.why}</em></div>
        <Switch on={yes} label={s.title} onflip={() => on.flipped.set(s.name, !yes)} />
      </li>
    {/each}
  </ul>
{/if}

{#if waits && room}<div class="nr"><NoRoom {room} {grow} {without} onfreed={on.grown} /></div>{/if}

<ul class="always" aria-label="What comes with every cell">
  {#each ALWAYS as [icon, t] (t)}<li><Icon name={icon} size={14} />{t}</li>{/each}
</ul>

<div class="act">
  <button class="b p big" disabled={busy || !on.wanted.length} onclick={onyes}>{busy ? "Starting …" : waits && on.chosen.length ? "Set up what fits" : on.chosen.length > 1 ? "Set it all up" : "Set it up"}</button>
  <button class="b big" disabled={busy} onclick={onback}>{on.about.trim() ? "Change what I said" : "Say what we do"}</button>
</div>
<p class="note">{on.chosen.length ? `Takes a few minutes${now && room ? ` and ${sizeOf(now)} of ${sizeOf(room.free.memory)} free memory` : ""}. You can change all of it at any time.` : on.wanted.length ? "Nothing starts before there is room." : "Put one back, or add something else."}</p>

<style>
  /* A long story does not push the plan away; the way back shows all of it. */
  .said {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    overflow: hidden;
  }
  mark {
    color: var(--ink);
    font-weight: 500;
  }
  .apps {
    margin: var(--s5) 0 0;
    padding: 0;
    list-style: none;
  }
  .apps li {
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s4);
    padding: 12px 0;
    border-top: 1px solid var(--hl);
    animation: rise 0.45s var(--ease) both;
    animation-delay: calc(var(--i, 0) * 70ms + 80ms);
  }
  .apps li:first-child {
    border-top: 0;
  }
  .apps li > :global(:first-child) {
    transition: opacity var(--d2) var(--ease), filter var(--d2) var(--ease);
  }
  .off > :global(:first-child) {
    opacity: 0.5;
    filter: grayscale(1);
  }
  .apps div {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .apps b {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0 8px;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .apps b small {
    font-size: var(--t-sm);
    font-weight: 400;
    color: var(--mute);
  }
  .apps i {
    font-style: normal;
    font-weight: 500;
    color: var(--ink);
  }
  h2 {
    margin: var(--s5) 0 0;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--mute);
  }
  .nr {
    margin-top: var(--s5);
  }
  .with {
    margin-top: 4px;
  }
  .apps span {
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
  }
  .apps em {
    font-size: var(--t-cap);
    font-style: normal;
    line-height: 1.45;
    color: var(--mute);
    text-wrap: pretty;
  }
  /* Paler, and still easy to read: it can be switched on again. */
  .apps .off b,
  .apps .off span,
  .apps .off em {
    color: var(--mute);
  }
  .x {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    background: transparent;
    color: var(--mute);
  }
  .x:hover {
    background: var(--tint2);
    color: var(--ink);
  }
  .none {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: calc(44px * 0.225);
    box-shadow: inset 0 0 0 1px var(--line);
    color: var(--mute);
  }
  .shelf {
    padding: 12px 0;
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
  }
  .shelf > .lk {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(168px, 1fr));
    gap: 4px;
    margin: 12px -8px 0;
  }
  .grid button {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    padding: 8px;
    border: 0;
    border-radius: var(--r-md);
    background: transparent;
    text-align: left;
  }
  .grid button:hover {
    background: var(--tint-ink);
  }
  .grid span {
    display: grid;
    min-width: 0;
  }
  .grid b {
    font-weight: 500;
  }
  .grid small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .always {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 20px;
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .always li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
</style>
