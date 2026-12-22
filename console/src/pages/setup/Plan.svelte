<script lang="ts">
  // What the cell makes of it (E-680): the few apps that do what the person
  // said, each with the words that asked for it. One yes sets all of it up;
  // everything can be left out, put back or added first.
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import { because, callOf, listed, understood } from "../../lib/onboard";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf } from "../../lib/room";
  import type { Onboard } from "./onboard.svelte";

  let { on, title = $bindable(), busy, onyes, onback }: { on: Onboard; title?: HTMLElement; busy: boolean; onyes: () => void; onback: () => void } = $props();
  const plan = $derived(on.plan!);
  const words = $derived([...plan.apps.flatMap((a) => a.for), ...plan.gaps].flatMap((n) => n.words));
  const logo = (name: string) => mark(logoKeys({ name, spec: on.entry(name)?.manifest }));
  const says = (name: string) => on.entry(name)?.description ?? "";
  const sum = $derived(on.chosen.reduce((n, a) => n + a.memory, 0));
  let shelf = $state(false);
  const rest = $derived(on.catalog.filter((e) => !e.perPerson && !on.list.some((a) => a.name === e.name) && !on.here.some((a) => a.name === e.name)).sort((a, b) => callOf(a).localeCompare(callOf(b))));
  const ALWAYS: [IconName, string][] = [["key", "One sign-in for all of it"], ["shield", "Protected from day one"], ["up", "Updates by itself"], ["wrench", "Repairs by itself"]];
</script>

<p class="over">{plan.guess ? "Something to begin with." : "Here is what I would set up."}</p>
<h1 bind:this={title} tabindex="-1">{plan.guess ? "This is where most companies start." : `This fits ${on.called || "you"}.`}</h1>
{#if plan.guess && on.about.trim()}<p class="why">I could not tell from this what you need, so I begin with what nearly every company uses. Say a little more, or add what you miss.</p>
{:else if on.about.trim() && words.length}<p class="why said">“{#each understood(on.about.trim(), words) as p, i (i)}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}”</p>{/if}

<ul class="apps">
  {#each on.list as a, i (a.name)}
    {@const inside = on.chosen.some((x) => x.name === a.name)}
    {@const tight = !inside && !on.out.has(a.name)}
    <li class:off={!inside} style:--i={i}>
      <AppIcon title={a.title} mark={logo(a.name)} size={44} />
      <div>
        <b>{callOf(a)}{#if callOf(a) !== a.title}<small>{a.title}</small>{/if}</b>
        <span>{tight ? `Your machine has no room for it yet: it needs ${sizeOf(a.memory)}.` : inside ? because(a) : "Left out."}</span>
        {#if inside && says(a.name)}<em>{says(a.name)}</em>{/if}
      </div>
      {#if tight}<button type="button" class="b sm" onclick={() => on.anyway.add(a.name)}>Add it anyway</button>
      {:else if inside}<button type="button" class="x" aria-label="Leave out {callOf(a)}" title="Leave it out" onclick={() => (on.out.add(a.name), on.anyway.delete(a.name))}><Icon name="x" size={14} /></button>
      {:else}<button type="button" class="b sm" onclick={() => on.out.delete(a.name)}><Icon name="undo" size={12} />Put back</button>{/if}
    </li>
  {/each}
  {#if plan.gaps.length}
    <li>
      <span class="none"><Icon name="search" size={18} /></span>
      <div><b>{listed(plan.gaps.map((g) => g.title))}</b><span>{plan.gaps.length === 1 ? "Nothing on my shelf does this yet. Bring the app you like later, and I run it like the others." : "Nothing on my shelf does these yet. Bring the apps you like later, and I run them like the others."}</span></div>
    </li>
  {/if}
</ul>

{#if rest.length}
  <div class="shelf">
    <button type="button" class="lk" aria-expanded={shelf} onclick={() => (shelf = !shelf)}><Icon name="plus" size={14} />Something else</button>
    {#if shelf}
      <div class="grid">
        {#each rest as e (e.name)}
          <button type="button" onclick={() => on.add(e)} title={e.description}><AppIcon title={e.title} mark={logo(e.name)} size={32} /><span><b>{callOf(e)}</b><small>{e.title}</small></span></button>
        {/each}
      </div>
    {/if}
  </div>
{/if}

<ul class="always" aria-label="What comes with every cell">
  {#each ALWAYS as [icon, t] (t)}<li><Icon name={icon} size={14} />{t}</li>{/each}
</ul>

<div class="act">
  <button class="b p big" disabled={busy || !on.chosen.length} onclick={onyes}>{busy ? "Starting …" : on.chosen.length > 1 ? "Set it all up" : "Set it up"}</button>
  <button class="b big" disabled={busy} onclick={onback}>{on.about.trim() ? "Change what I said" : "Say what we do"}</button>
</div>
<p class="note">{on.chosen.length ? `Takes a few minutes and ${sizeOf(sum)} of ${sizeOf(plan.free)} free memory. Add or remove apps at any time.` : "Put one back, or add something else."}</p>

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
  .apps li > :global(:first-child),
  .apps li > div {
    transition: opacity var(--d2) var(--ease), filter var(--d2) var(--ease);
  }
  .off > :global(:first-child),
  .off > div {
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
