<script lang="ts">
  // The cell is theirs (E-680): the apps to open first, what it does by
  // itself from now on, and what is still open, each one a tap away.
  import { untrack } from "svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import { api } from "../../lib/api/client";
  import { KEEP, sheetGap } from "../../lib/backup";
  import { takeSheet } from "../../lib/emergency";
  import { waits as waitsForRoom, type Extra } from "../../lib/extras";
  import { waiting } from "../../lib/fits";
  import { open as stillOpen } from "../../lib/onboard";
  import { logoKeys, mark } from "../../lib/logos";
  import { againOn, type StepId } from "../../lib/setup";
  import { moveOffer } from "../../lib/switchover";
  import { city } from "../../lib/zone";
  import Failure from "../../lib/ui/Failure.svelte";
  import type { Grow } from "../storage/grow.svelte";
  import NoRoom from "../storage/NoRoom.svelte";
  import type { Onboard } from "./onboard.svelte";

  let { on, title = $bindable(), busy, grow, said, ondone, onstep }: { on: Onboard; title?: HTMLElement; busy: boolean; /** The way to one more machine. */ grow: Grow; /** What came of the last answer, when a login was given from here: what the AI may spend, for one. */ said: string; ondone: (to?: string) => void; onstep: (id: StepId) => void } = $props();
  const company = $derived(on.called);
  const has = (id: StepId) => on.steps.find((s) => s.id === id)?.state === "done";
  const waits = $derived(stillOpen(on.steps));
  // In the order they were asked for, then what was here before.
  const apps = $derived([...on.coming.map((n) => ({ name: n, app: on.here.find((a) => a.name === n) })), ...on.here.filter((a) => !on.asked.includes(a.name)).map((a) => ({ name: a.name, app: a }))]);
  const building = $derived(apps.filter((a) => a.app?.phase !== "Ready").length);
  const refused = $derived(Object.keys(on.refused));
  // What was asked for and waits for room (E-700, E-792): said once here, with the way to more.
  let extras = $state<Extra[]>([]);
  void api.GET("/v0/extras").then((r) => (extras = r.data ?? []), () => {});
  const held = $derived(Object.keys(on.held));
  $effect(() => {
    const [apps, services] = [held, extras.filter(waitsForRoom).map((x) => x.name)];
    untrack(() => void on.weigh(apps, services));
  });
  // The emergency sheet (E-905), once the backups have a place: the one thing only a person can keep.
  let gap = $state<ReturnType<typeof sheetGap>>(null);
  // Where the company is today: all of it can come over (E-960).
  let from = $state<ReturnType<typeof moveOffer>>();
  void api.GET("/v0/switchover").then((r) => (from = moveOffer(r.data)), () => {});
  let saved = $state(false);
  let unsaved = $state<unknown>(null);
  $effect(() => {
    if (has("backups")) void api.GET("/v0/backup-target").then((r) => (gap = sheetGap(r.data?.sheet)), () => {});
  });
  const save = () => takeSheet().then(() => ((saved = true), (unsaved = null)), (e: unknown) => (unsaved = e));
  const short = $derived(waiting(on.weighed).length > 0);
  let dropping = $state(false);
  let undropped = $state<unknown>(null);
  async function drop() {
    dropping = true;
    undropped = null;
    try {
      await on.drop(held);
    } catch (e) {
      undropped = e;
    } finally {
      dropping = false;
    }
  }
  const does = $derived<[IconName, string][]>([
    ...(has("backups") ? [["backup", "Every day I copy your apps to a safe place, and test that they come back."] as [IconName, string]] : []),
    ["up", `At night${on.zone ? `, ${city(on.zone)} time,` : ""} I bring updates. If one goes wrong, I undo it.`],
    has("models") ? ["wrench", "If something breaks, I find out why and repair it. You read what I did in the morning."] : ["wrench", "If an app stops, I start it again."],
  ]);
</script>

<p class="over">{#if said}<Icon name="check" size={14} />{said}{:else}{building ? `${building === 1 ? "One app is" : `${building} apps are`} still on the way. You need not wait.` : held.length ? "Everything that has room runs." : "Everything runs."}{/if}</p>
<h1 bind:this={title} tabindex="-1">{company || "Your company"} is ready to work.</h1>

{#if apps.length}
  <ul class="apps" class:few={apps.length < 3}>
    {#each apps as { name, app }, i (name)}
      {@const up = app?.phase === "Ready"}
      {@const url = up ? app?.url : undefined}
      <li style:--i={i}>
        <svelte:element this={url ? "a" : "div"} class="app" href={url} target={url ? "_blank" : undefined} rel={url ? "noopener noreferrer" : undefined}>
          <AppIcon title={app?.title ?? on.titleOf(name)} mark={mark(logoKeys(app ?? { name, spec: on.entry(name)?.manifest }))} state={up ? "" : "new"} size={48} />
          <b>{app?.usedFor || on.titleOf(name)}</b>
          <small>{#if url}Open<Icon name="go" size={11} />{:else if up}runs{:else}a few minutes{/if}</small>
        </svelte:element>
      </li>
    {/each}
  </ul>
{/if}
{#each refused as n (n)}<Failure error={on.refused[n]} doing="installing {on.titleOf(n)}" onretry={() => on.install([n])} />{/each}
{#if on.weighed && (short || grow.arriving && held.length)}<div class="nr"><NoRoom room={on.weighed} {grow} without="Until then the rest works without {waiting(on.weighed).length === 1 ? 'it' : 'them'}." onfreed={on.grown} ondrop={held.length ? drop : undefined} busy={dropping} /></div>{/if}
{#if undropped}<Failure error={undropped} doing="taking it back" onretry={drop} />{/if}

<h2>From now on</h2>
<ul class="does">{#each does as [icon, t] (t)}<li><Icon name={icon} size={16} />{t}</li>{/each}</ul>

{#if waits.length || gap || from}
  <h2>When you have a moment</h2>
  <ul class="waits">
    {#if from}<li><Icon name="home" size={16} /><span><b>{from.say}</b><small>{from.why}</small></span><button class="lk" disabled={busy} onclick={() => ondone(from!.href)}>{from.yes}</button></li>{/if}
    {#if gap}<li><Icon name="backup" size={16} /><span><b>{saved ? "Your emergency sheet is saved" : "Your emergency sheet"}</b><small>{saved ? KEEP : gap.why}</small></span>{#if !saved}<button class="lk" onclick={save}>{gap.yes}</button>{/if}</li>{/if}
    {#each waits as s (s.id)}
      {@const mail = s.id !== "mail" ? "" : on.mailStarts ? "starts" : on.mailRefused ? "refused" : ""}
      <li><Icon name={s.words.icon} size={16} /><span><b>{s.words.title}</b><small>{mail === "starts" ? "Your mail server is starting. Invites and warnings go out through it once it is up." : mail ? `Your own mail server cannot send yet. ${s.words.without}` : s.state === "later" && s.until ? `${s.words.without} I ask again ${againOn(s.until)}.` : s.words.without}</small></span>{#if mail !== "starts"}<button class="lk" onclick={() => onstep(s.id)}>{mail ? "See why" : "Do it now"}<span class="vh">: {s.words.title}</span></button>{/if}</li>
    {/each}
  </ul>
{/if}

{#if unsaved}<Failure error={unsaved} doing="creating the emergency sheet" onretry={save} />{/if}

<div class="act">
  <button class="b p big" disabled={busy} onclick={() => ondone()}>Open my cell</button>
  <a class="b big" href="/assistant">Connect my own assistant</a>
</div>

<style>
  .apps {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(6.5rem, 1fr));
    gap: 8px;
    margin: var(--s5) 0 0;
    padding: 0;
    list-style: none;
  }
  .few {
    grid-template-columns: repeat(auto-fit, minmax(104px, 196px));
  }
  .apps li {
    animation: rise 0.5s var(--ease) both;
    animation-delay: calc(var(--i) * 80ms + 100ms);
  }
  .app {
    display: grid;
    justify-items: center;
    gap: 4px;
    padding: var(--s4) 8px;
    border-radius: var(--r-lg);
    background: var(--surface);
    text-align: center;
    transition: transform var(--d2) var(--ease), box-shadow var(--d2) var(--ease);
  }
  :global(:root[data-lv]) .app {
    background: var(--shade);
  }
  a.app:hover {
    transform: translateY(-3px);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .app b {
    margin-top: 8px;
    font-size: var(--t-sm);
  }
  .app small {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .nr {
    margin-top: var(--s5);
  }
  h2 {
    margin: var(--s6) 0 0;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--mute);
  }
  .does,
  .waits {
    margin: 4px 0 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-body);
    line-height: 1.45;
  }
  .does li,
  .waits li {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr) auto;
    align-items: start;
    gap: 12px;
    padding: 8px 0;
  }
  .does li :global(svg),
  .waits li :global(svg) {
    margin-top: 2px;
    color: var(--mute);
  }
  .waits li {
    border-top: 1px solid var(--hl);
  }
  .waits li:first-child {
    border-top: 0;
  }
  .waits span {
    display: grid;
  }
  .waits small {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .waits .lk {
    font-size: var(--t-sm);
  }
</style>
