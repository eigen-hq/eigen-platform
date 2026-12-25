<script lang="ts">
  // The first thing a cell asks (E-680): what the company does. One field in
  // their own words, or a tap; what it can find out by itself stands below,
  // for them to correct.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { arrived } from "@cell/ui-next/keyboard";
  import { callOf, listed } from "../../lib/onboard";
  import { movable } from "../../lib/switchover";
  import { city } from "../../lib/zone";
  import type { Onboard } from "./onboard.svelte";
  import Say from "./Say.svelte";

  let { on, title = $bindable(), first, busy, trouble, onshow, onmove, onlook }: { on: Onboard; title?: HTMLElement; first: string; busy: boolean; /** What went wrong, right under the button that asked. */ trouble: Snippet; onshow: () => void; onmove: () => void; onlook: () => void } = $props();

  let timer: ReturnType<typeof setTimeout> | undefined;
  function soon(ms: number) {
    clearTimeout(timer);
    // What is typed meanwhile is read again; a failure shows on the button's way.
    timer = setTimeout(() => void on.look().catch(() => {}), ms);
  }
  function tap(id: (typeof on.jobs)[number]["id"]) {
    on.picked = on.picked.includes(id) ? on.picked.filter((x) => x !== id) : [...on.picked, id];
    soon(0);
  }
  $effect(() => () => clearTimeout(timer));

  let all = $state(false);
  const said = $derived(new Set(on.plan?.guess ? [] : on.plan?.apps.flatMap((a) => a.for.map((n) => n.capability))));
  const words = $derived(on.plan ? [...on.plan.apps.flatMap((a) => a.for), ...on.plan.gaps].flatMap((n) => n.words) : []);
  const heard = $derived(on.plan && !on.plan.guess ? on.plan.apps.map(callOf) : []);
  const mail = $derived(on.steps.find((s) => s.id === "mail")?.found);
  // A host name is no name people know.
  const at = $derived(mail && !/^[a-z0-9.-]+$/.test(mail.at) ? `at ${mail.at}` : "where it is");
  let naming = $state(false);
  const name = $derived(on.company.trim());
</script>

<p class="over">{first ? `Hello, ${first}. This is your cell.` : "Hello. This is your cell."}</p>
<h1 bind:this={title} tabindex="-1">What does {name && !naming ? on.called : "your company"} do?</h1>

<form
  onsubmit={(e) => {
    e.preventDefault();
    onshow();
  }}
>
  <div class="box tell">
    <Say bind:value={on.about} {words} label="What does {on.called || 'your company'} do?" oninput={() => soon(320)} onenter={onshow} />
    <p class="heard" role="status">{heard.length ? `I would set up ${listed(heard)}.` : on.about.trim().length > 24 ? "Go on, or show me what you need below." : "A sentence is enough. Say it as you would to a colleague."}</p>
    <button class="b p big" disabled={busy}>{#if busy}Reading …{:else}Show me my cell<Icon name="arrow" size={14} />{/if}</button>
  </div>

  {@render trouble()}

  <div class="taps" role="group" aria-label="Or tap what you need">
    <span class="mut">Or tap:</span>
    {#each all ? on.jobs : on.jobs.slice(0, 7) as j (j.id)}
      {@const lit = said.has(j.id)}
      <button type="button" class="tap" use:arrived class:lit aria-pressed={on.picked.includes(j.id)} onclick={() => tap(j.id)}>{#if on.picked.includes(j.id)}<Icon name="check" size={12} />{/if}{j.title}</button>
    {/each}
    {#if !all && on.jobs.length > 7}<button type="button" class="tap more" onclick={() => (all = true)}>More<Icon name="caret" size={12} /></button>{/if}
  </div>
</form>

<h2>What I found out</h2>
<dl class="facts">
  <div>
    <dt><Icon name="home" size={16} /><span class="vh">Name</span></dt>
    <dd>
      {#if naming || !name}
        <label class="vh" for="company">The company's name</label>
        <!-- svelte-ignore a11y_autofocus -->
        <input id="company" bind:value={on.company} maxlength="100" placeholder="Your company's name" autocomplete="organization" autofocus={naming} onblur={() => (naming = false)} oninput={() => ((naming = true), (on.guessed = false))} onkeydown={(e) => e.key === "Enter" && (e.preventDefault(), (naming = false))} />
      {:else}
        <b>{name}</b>{#if on.guessed}<small>from your mail address</small>{/if}
        <button type="button" class="lk" use:arrived onclick={() => (naming = true)}>{on.guessed ? "Not quite?" : "Change"}</button>
      {/if}
    </dd>
  </div>
  {#if mail}<div><dt><Icon name="mail" size={16} /><span class="vh">Mail</span></dt><dd><b>Your mail stays {at}</b><small>{movable(mail?.at) ? "until you want all of it here" : "nothing to move"}</small></dd></div>{/if}
  {#if on.zone}<div><dt><Icon name="clock" size={16} /><span class="vh">Time zone</span></dt><dd><b>{city(on.zone)}</b><small>I work at night there</small></dd></div>{/if}
</dl>

<p class="ways">
  <button type="button" class="lk" onclick={onmove}>We have a cell already</button>
  <button type="button" class="lk" onclick={onlook}>Look around first</button>
</p>

<style>
  .box {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s4);
    margin-top: var(--s5);
    padding: var(--s5);
  }
  .box > :global(.say) {
    grid-column: 1 / -1;
  }
  .heard {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--mute);
    text-wrap: pretty;
  }
  .taps {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .mut {
    margin-right: 4px;
    color: var(--mute);
  }
  .tap {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: var(--h-m);
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--line);
    color: var(--t2);
    transition: background var(--d2) var(--ease), color var(--d2) var(--ease), box-shadow var(--d2) var(--ease);
  }
  .tap:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    color: var(--ink);
  }
  .tap.lit {
    box-shadow: inset 0 0 0 1.5px var(--g2);
    color: var(--ink);
  }
  .tap[aria-pressed="true"] {
    background: var(--ink);
    box-shadow: none;
    color: var(--bg-page);
  }
  .tap.more {
    box-shadow: none;
    color: var(--mute);
  }
  .tap.more:hover {
    color: var(--ink);
  }
  h2 {
    margin: var(--s6) 0 4px;
    font-size: var(--t-cap);
    font-weight: 500;
    color: var(--mute);
  }
  .facts {
    display: grid;
    margin: 0;
    font-size: var(--t-sm);
  }
  .facts div {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    min-height: 36px;
  }
  dt {
    display: grid;
    color: var(--mute);
  }
  dd {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0 8px;
    margin: 0;
  }
  dd small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  dd b {
    font-weight: 500;
  }
  .facts input {
    width: min(100%, 280px);
    height: var(--h-m);
    /* The words stay where they stood before the field came. */
    margin-left: -13px;
    padding: 0 12px;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface);
  }
  .ways {
    display: flex;
    flex-wrap: wrap;
    gap: 8px var(--s5);
    margin: var(--s5) 0 0;
    font-size: var(--t-sm);
  }
  @media (max-width: 720px) {
    .box {
      grid-template-columns: minmax(0, 1fr);
      padding: var(--s4);
    }
    .box .b {
      justify-content: center;
    }
  }
</style>
