<script lang="ts">
  // What the agents may do by themselves (E-577): the things down the side,
  // the agents across, a full dot where one does it alone, a ring where it
  // asks first, a line where it may not. A dot opens its switch right under
  // the row; one agent alone shows the switches at once.
  import { api, must } from "../../lib/api/client";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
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

<div class="pw" style:--n={one ? 1 : agents.length} class:one={!!one}>
  {#if !one}
    <div class="r h" aria-hidden="true"><span></span>{#each agents as a (a.name)}<span class="who" class:off={a.paused}><Mascot mood="neutral" size={26} /><small>{cap(a.name)}</small></span>{/each}</div>
  {/if}
  {#each rows as p (p.key)}
    <div class="r">
      <span class="what"><span class="mt neu"><Icon name={p.icon} /></span><span><b>{p.title}</b><small>{p.note}</small></span></span>
      {#if one}<span class="sw">{@render sw(one, p)}</span>
      {:else}
        {#each agents as a (a.name)}
          {@const m = mode(a, p)}
          {@const on = open?.power === p.key && open.agent === a.name}
          {#if m}<button type="button" class="c {m}" class:on disabled={busy === id(a, p)} aria-expanded={on} title={SAYS[m](cap(a.name))} aria-label="{p.title}: {SAYS[m](cap(a.name))}. Change it" onclick={() => ((open = on ? null : { power: p.key, agent: a.name }), (said = null))}><i></i></button>
          {:else}<span class="c none" title="Not its job"></span>{/if}
        {/each}
      {/if}
    </div>
    {#if one}{@render after(one, p)}
    {:else if open?.power === p.key}
      {@const a = agents.find((x) => x.name === open!.agent)!}
      <div class="ed"><span>{cap(a.name)}, {p.title.toLowerCase()}:</span>{@render sw(a, p)}{@render after(a, p)}</div>
    {/if}
  {/each}
  {#if !one}<p class="key" aria-hidden="true"><span class="c alone"><i></i></span>By itself<span class="c asks"><i></i></span>Asks you first<span class="c no"><i></i></span>Not at all</p>{/if}
</div>

<style>
  .r {
    display: grid;
    grid-template-columns: minmax(0, 1fr) repeat(var(--n), 76px);
    align-items: center;
    min-height: 60px;
    border-top: 1px solid var(--hl);
  }
  .r:first-child {
    border-top: 0;
  }
  .one .r {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 12px;
  }
  .h {
    min-height: 56px;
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
    padding: 9px 12px 9px 0;
  }
  .mt {
    width: 32px;
    height: 32px;
  }
  .mt :global(svg) {
    width: 17px;
    height: 17px;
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
    background: var(--bg-page);
  }
  .c i {
    width: 16px;
    height: 16px;
    border-radius: 50%;
    transition: background var(--d2) var(--ease), box-shadow var(--d2) var(--ease), height var(--d2) var(--ease);
  }
  .c.alone i {
    background: var(--ink);
  }
  .c.asks i {
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  .c.no i {
    height: 2px;
    border-radius: 1px;
    background: var(--hl3);
  }
  .ed {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 8px 12px;
    margin-bottom: 12px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
    animation: rise 0.25s var(--ease) both;
  }
  .ed :global(.seg2) {
    background: var(--surface);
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
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: var(--s3) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .key .c {
    margin-left: 14px;
  }
  .key .c:first-child {
    margin-left: 0;
  }
  .key i {
    width: 10px;
    height: 10px;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .r .c i {
      animation: pop 0.4s var(--ease) 0.2s backwards;
    }
  }
  @container sec (max-width: 560px) {
    .r {
      grid-template-columns: minmax(0, 1fr) repeat(var(--n), 48px);
    }
    .r:not(.h) .what small {
      display: none;
    }
    .one .r {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
      padding-bottom: 12px;
    }
    .one .r .what small {
      display: block;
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
