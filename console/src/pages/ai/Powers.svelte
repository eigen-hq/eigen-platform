<script lang="ts">
  // What the agents may do by themselves (E-577): the things down the side,
  // what an undo brings back above what waits for a person, the agents
  // across; a tick where one does it alone, a question mark where it asks, a
  // bar where it may not. A mark opens its switch right under the row; one
  // agent alone shows the switches at once.
  import { api, must } from "../../lib/api/client";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import { MODE, mode, modes, POWERS, setMode, type Agent, type Mode, type Power } from "./team";
  import { cap } from "./words";

  let { agents, onsaved }: { agents: Agent[]; onsaved: (a: Agent) => void } = $props();
  const one = $derived(agents.length === 1 ? agents[0] : undefined);
  const rows = $derived(POWERS.filter((p) => agents.some((a) => mode(a, p))));

  let open = $state<{ power: string; agent: string } | null>(null);
  let busy = $state("");
  let failed = $state<{ key: string; error: unknown; again: () => void } | null>(null);
  let said = $state<{ key: string; was: Mode } | null>(null);
  const id = (a: Agent, p: Power) => `${a.name}/${p.key}`;

  async function give(a: Agent, p: Power, to: Mode, back = false) {
    const was = mode(a, p);
    if (!was || was === to || busy) return;
    busy = id(a, p);
    failed = said = null;
    try {
      // Over the agent as it stands now, so another admin's switch since stays.
      const now = must(await api.GET("/v0/agents")).find((x) => x.name === a.name) ?? a;
      onsaved(must(await api.PATCH("/v0/agents/{name}", { params: { path: { name: a.name } }, body: setMode(now, p, to) })));
      if (!back) said = { key: id(a, p), was };
    } catch (error) {
      failed = { key: id(a, p), error, again: () => give(a, p, to, back) };
    } finally {
      busy = "";
    }
  }
  const SAYS: Record<Mode, (n: string) => string> = {
    alone: (n) => `${n} does it by itself`,
    asks: (n) => `${n} asks you first`,
    no: (n) => `${n} may not`,
  };
</script>

{#snippet sw(a: Agent, p: Power)}
  {@const m = mode(a, p)!}
  <Seg label="{cap(a.name)}: {p.title}" options={modes(p).map((x) => [x, MODE[x]])} bind:value={() => m, (v) => give(a, p, v)} />
{/snippet}

{#snippet after(a: Agent, p: Power)}
  {#if failed?.key === id(a, p)}<div class="more"><Failure error={failed.error} doing="changing what {cap(a.name)} may do" onretry={failed.again} /></div>
  {:else if said?.key === id(a, p)}<p class="said" role="status">From its next step on, {SAYS[mode(a, p)!](cap(a.name))}. <button type="button" class="lk" onclick={() => said && give(a, p, said.was, true).then(() => (said = null))}>Undo</button></p>{/if}
{/snippet}

{#snippet sign(m: Mode)}<i class="sg {m}" aria-hidden="true">{#if m === "alone"}<Icon name="check" size={12} />{:else if m === "asks"}?{/if}</i>{/snippet}

<div class="pw" style:--n={one ? 1 : agents.length} class:one={!!one} class:two={agents.length > 1 && agents.length < 4}>
  {#if !one}<p class="key" aria-hidden="true">{#each ["alone", "asks", "no"] as const as m (m)}<span>{@render sign(m)}{MODE[m]}</span>{/each}</p>{/if}
  {#each [[rows.filter((p) => !p.always), "undo", "An undo brings it back"], [rows.filter((p) => p.always), "lock", "When you ask for it, or say yes"]] as const as [list, icon, what] (icon)}
    {#if list.length}
      <section class="g" class:lock={icon === "lock"}>
        <div class="r h"><span class="t"><Icon name={icon} size={15} />{what}</span>{#if !one}{#each agents as a (a.name)}<span class="who" class:off={a.paused} aria-hidden="true"><Mascot mood="neutral" size={28} /><small>{cap(a.name)}</small></span>{/each}{/if}</div>
        {#each list as p (p.key)}
          <div class="r">
            <span class="what"><span class="ic"><Icon name={p.icon} size={17} /></span><span><b>{p.title}</b>{#if one}<small>{p.note}</small>{/if}</span></span>
            {#if one}<span class="sw">{@render sw(one, p)}</span>
            {:else}
              {#each agents as a (a.name)}
                {@const m = mode(a, p)}
                {@const on = open?.power === p.key && open.agent === a.name}
                {#if m}<button type="button" class="c" class:on disabled={busy === id(a, p)} aria-expanded={on} title={SAYS[m](cap(a.name))} aria-label="{p.title}: {SAYS[m](cap(a.name))}. Change it" onclick={() => ((open = on ? null : { power: p.key, agent: a.name }), (said = null))}>{@render sign(m)}</button>
                {:else}<span class="c" title="Not its job"></span>{/if}
              {/each}
            {/if}
          </div>
          {#if one}{@render after(one, p)}
          {:else if open?.power === p.key}
            {@const a = agents.find((x) => x.name === open!.agent)!}
            <div class="ed"><span><b>{cap(a.name)}</b><small>{p.note}</small></span>{@render sw(a, p)}{@render after(a, p)}</div>
          {/if}
        {/each}
      </section>
    {/if}
  {/each}
</div>

<style>
  .pw {
    display: grid;
    gap: 8px;
  }
  .pw.two {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  @container sec (max-width: 720px) {
    .pw.two {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  /* What can be undone on solid ground, what cannot on none. */
  .g {
    padding: 14px 10px 10px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .g.lock {
    background: none;
  }
  .r {
    display: grid;
    grid-template-columns: minmax(0, 1fr) repeat(var(--n), 62px);
    align-items: center;
    min-height: 48px;
  }
  .one .r {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 12px;
  }
  .one .h {
    min-height: 32px;
  }
  .t {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .who {
    display: grid;
    justify-items: center;
    gap: 4px;
  }
  .who.off {
    opacity: 0.45;
  }
  .who small {
    font-size: var(--t-cap);
    color: var(--mute);
    max-width: 72px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .what {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    padding: 8px 12px 8px 0;
  }
  .what b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .what small {
    display: block;
    max-width: 60ch;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    text-wrap: pretty;
  }
  .c {
    display: grid;
    place-items: center;
    background: none;
    padding: 0;
  }
  button.c {
    width: 44px;
    height: 44px;
    justify-self: center;
    border-radius: 50%;
    transition: background var(--d1) var(--ease);
  }
  button.c:hover,
  button.c.on {
    background: var(--tint2);
  }
  /* A tick: it does it. A question mark: it asks. A bar: it may not. */
  .sg {
    width: 22px;
    height: 22px;
    flex: none;
    display: grid;
    place-items: center;
    border-radius: 50%;
    font-size: var(--t-cap);
    font-style: normal;
    font-weight: 700;
    line-height: 1;
  }
  .sg.alone {
    background: var(--ink);
    color: var(--bg-page);
  }
  .sg.asks {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .sg.no::before {
    content: "";
    width: 12px;
    border-top: 2px solid var(--hl3);
  }
  .ic {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--surface);
  }
  .g.lock .ic {
    background: var(--bg-page);
  }
  .ed {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    margin: 4px 0 12px;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--raised);
    font-size: var(--t-sm);
    animation: rise 0.25s var(--ease) both;
  }
  .ed > span:first-child {
    flex: 1 1 180px;
  }
  .ed b,
  .ed small {
    display: block;
  }
  .ed small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ed :global(.seg2),
  .one .g:not(.lock) :global(.seg2) {
    background: var(--surface);
  }
  .one .g.lock :global(.seg2) {
    background: var(--bg-page);
  }
  .more {
    flex: 1 1 100%;
  }
  .said {
    flex: 1 1 100%;
    margin: 0;
    font-size: var(--t-cap);
    color: var(--t2);
    text-align: right;
  }
  .one .said {
    margin: -4px 0 10px;
  }
  .said .lk {
    font-size: inherit;
  }
  .key {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin: 4px 0 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .key > span {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .r .c .sg {
      animation: pop 0.4s var(--ease) 0.2s backwards;
    }
  }
  @container sec (max-width: 560px) {
    .r {
      grid-template-columns: minmax(0, 1fr) repeat(var(--n), 48px);
    }
    .one .r {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
      padding-bottom: 12px;
    }
    .sw {
      padding-left: 44px;
    }
    .who small {
      max-width: 46px;
    }
    .ed {
      justify-content: flex-start;
    }
    .said {
      text-align: left;
    }
  }
</style>
