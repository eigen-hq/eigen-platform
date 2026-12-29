<script lang="ts">
  // What agents do alone (E-95, E-205, E-237), as two threads: light
  // runs through the upper one and what stands on it, the lower one rests
  // until an admin says yes. Each line says what it is, and under each name
  // stands why, or the way to move it (E-1690).
  import { api, must } from "../../lib/api/client";
  import { rightDoes } from "../../lib/rights";
  import { sentence } from "../../lib/soul";
  import { asking, withKind, type Kind } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import type { TeamData } from "./data";

  let { d, admin, deciders, title, onchanged }: { d: TeamData; admin: boolean; /** The admins' initials: where the lower line ends. */ deciders: string[]; title: (app: string) => string; onchanged: () => Promise<void> } = $props();
  const agents = $derived(d.agents ?? []);

  type Stop = { key: string; icon: IconName; name: string; says: string; alone: boolean; kind?: Kind; some?: string; /** Why it stands where it does, in two or three words. */ since?: string };
  const stops = $derived.by((): Stop[] => {
    const movable = (key: Kind, icon: IconName, name: string, says: string): Stop => {
      const s = asking(agents, key);
      return { key, icon, name, says, alone: s.alone, kind: key, some: !s.alone && s.ask.length < agents.length ? `only ${s.ask.map(sentence).join(", ")}` : undefined };
    };
    return [
      movable("update", "up", "Update", "A new version, or a setting the app names safe. Backed up first."),
      movable("restart", "reset", "Restart", "When an app hangs, or after a repair."),
      movable("call", "tools", "In apps", "Calls inside an app you let run by themselves. Backed up first."),
      { key: "install", icon: "apps", name: "New app", says: "Goes in as the catalog has it and widens nothing. Undo removes it.", alone: true, since: "undo removes it" },
      { key: "delete", icon: "x", name: "Delete", says: "Data or an app, or an older backup over today's. No undo restores that.", alone: false, since: "no undo" },
      { key: "money", icon: "card", name: "Money", says: "A model provider or the budget.", alone: false, since: "costs money" },
      { key: "outside", icon: "globe", name: "Outside", says: "Mail and domains: what leaves the cell.", alone: false, since: "leaves your cell" },
      { key: "rights", icon: "key", name: "Rights", says: "Who opens an app, and what an agent may use.", alone: false, since: "gives access" },
      { key: "settings", icon: "set", name: "Settings", says: "The ones an app does not name safe.", alone: false, since: "not marked safe" },
    ];
  });
  const through = $derived(stops.filter((s) => s.alone));
  const held = $derived(stops.filter((s) => !s.alone));

  let moving = $state("");
  let why = $state("");
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  const told = $derived(stops.find((s) => s.key === why));
  async function act(key: string, run: () => Promise<void>) {
    moving = key;
    failed = null;
    try {
      await run();
    } catch (e) {
      failed = { error: e, again: () => act(key, run) };
    } finally {
      await onchanged();
      moving = "";
    }
  }
  const flip = (s: Stop) =>
    act(s.key, async () => {
      for (const a of agents) {
        const next = withKind(a.askFirst, s.kind!, s.alone);
        if (next.length !== (a.askFirst ?? []).length) must(await api.PATCH("/v0/agents/{name}", { params: { path: { name: a.name } }, body: { askFirst: next } }));
      }
    });

  const given = $derived(agents.flatMap((a) => (a.rights ?? []).map((r) => ({ agent: a.name, r }))));
  const takeBack = (agent: string, tool: string, app: string) =>
    act(`${agent}/${tool}/${app}`, async () => {
      must(await api.DELETE("/v0/agents/{name}/rights/{tool}", { params: { path: { name: agent, tool }, query: app ? { app } : {} } }));
    });
</script>

{#snippet stop(s: Stop)}
  {@const can = admin && !!s.kind}
  <li>
    <button type="button" class:can class:pick={why === s.key} disabled={!!moving} aria-label={can ? `${s.name}${s.some || s.since ? ` ${s.some ?? s.since}` : ""}: ${s.alone ? "ask me first from now on" : "let them alone"}` : `${s.name}${s.some || s.since ? ` ${s.some ?? s.since}` : ""}: why`} title={s.says} onclick={() => (can ? flip(s) : (why = why === s.key ? "" : s.key))}>
      <i><Icon name={s.icon} size={18} /></i>
      <span>{s.name}</span>{" "}
      <small>{s.some ?? s.since ?? ""}{#if can}<em>{s.alone ? "Ask me first" : "Let them alone"}</em>{/if}</small>
    </button>
  </li>
{/snippet}

<Section icon="robot" title="What agents do alone" statement="{through.length} alone, {held.length} only with you" wide>
  {#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
  <div class="two">
    <h3>They do it, and tell you after</h3>
    <div class="ln go">
      <Mascot mood="happy" size={44} ring />
      <div class="run"><span class="wire"><Thread /></span><ul aria-label="On their own">{#each through as s (s.key)}{@render stop(s)}{/each}</ul></div>
      <span class="end"><Icon name="check" size={18} /></span>
    </div>
    <h3>They ask you first</h3>
    <div class="ln">
      <Mascot mood="ask" size={44} ring />
      <div class="run"><span class="wire"><Thread state="rest" dashed /></span><ul aria-label="Ask you first">{#each held as s (s.key)}{@render stop(s)}{/each}</ul></div>
      <span class="end fs">{#each deciders.slice(0, 2) as x, i (i)}<i class="fa" data-i={x}></i>{/each}{#if deciders.length > 2}<i class="fa">+{deciders.length - 2}</i>{/if}</span>
    </div>
  </div>
  {#if told}<p class="why" role="status"><b>{told.name}.</b> {told.says}</p>{/if}
  {#each given as { agent, r } (`${agent}/${r.tool}/${r.app}`)}
    <Row icon="key" title={rightDoes({ tool: r.tool, app: r.app }, title)} note="Agent {agent}, for good">
      {#snippet trail()}{#if admin}<button class="b sm" disabled={!!moving} onclick={() => takeBack(agent, r.tool, r.app)}>Revoke</button>{/if}{/snippet}
    </Row>
  {/each}
</Section>

<style>
  .two {
    display: grid;
    gap: var(--s3);
    margin: var(--s4) 0 var(--s3);
  }
  .ln {
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr) auto;
    align-items: start;
    gap: var(--s4);
    padding: var(--s4) var(--s5);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .run {
    position: relative;
  }
  ul {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3) 0;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .wire {
    position: absolute;
    inset: 22px calc(-1 * var(--s4)) auto;
    display: flex;
  }
  li {
    position: relative;
    flex: 1 0 84px;
    display: grid;
    align-content: start;
    justify-items: center;
  }
  li button {
    display: grid;
    justify-items: center;
    gap: 8px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 600;
    cursor: pointer;
  }
  li i {
    position: relative;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    background: var(--surface);
    color: var(--ink);
    box-shadow: 0 0 0 6px var(--bg-page);
    transition: transform var(--d2) var(--ease), background var(--d2) var(--ease);
  }
  .go li i {
    background: var(--ink);
    color: var(--bg-page);
  }
  li button:hover i,
  li button:focus-visible i,
  li .pick i {
    box-shadow: inset 0 0 0 1.5px var(--ink), 0 0 0 6px var(--bg-page);
  }
  li button:focus-visible {
    outline: 0;
  }
  li .can:hover i {
    transform: translateY(6px);
  }
  .ln:not(.go) li .can:hover i {
    transform: translateY(-6px);
  }
  h3 {
    margin: 0 0 -4px;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .ln + h3 {
    margin-top: var(--s2);
  }
  li em {
    display: block;
    font-style: normal;
    color: var(--link);
  }
  li small {
    margin-top: -6px;
    font-size: var(--t-cap);
    font-weight: 400;
    line-height: 1.35;
    color: var(--mute);
  }
  .end {
    position: relative;
    display: grid;
    place-items: center;
    min-width: 44px;
    height: 44px;
  }
  .go .end {
    border-radius: 50%;
    background: var(--ok);
    color: var(--white);
  }
  .fs {
    display: flex;
  }
  .fa {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 600;
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .fa + .fa {
    margin-left: -10px;
  }
  .why {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .why b {
    color: var(--ink);
  }
  @container sec (max-width: 560px) {
    .ln {
      grid-template-columns: 36px minmax(0, 1fr) auto;
      gap: 10px;
      padding: var(--s4) var(--s3);
    }
    .wire {
      inset-inline: -10px;
    }
    li {
      flex: 0 0 33.3%;
    }
    li span {
      width: 0;
      display: flex;
      justify-content: center;
      overflow: visible;
      white-space: nowrap;
    }
    .fa + .fa {
      display: none;
    }
  }
</style>
