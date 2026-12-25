<script lang="ts">
  // What company computers get and how they are kept safe (E-830), as three
  // answers one can change where they stand: the apps on every computer,
  // what sets itself up, and what happens to one that is not safe, drawn as
  // the time its person has until company apps close on it.
  import { api, must } from "../../lib/api/client";
  import { mark } from "../../lib/logos";
  import type { Group } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import { groupNames } from "../../lib/groupname";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Switch from "../deploy/Switch.svelte";
  import DeviceApps from "./DeviceApps.svelte";
  import { appKeys, onHow, type Devices } from "./devices";

  let { d = $bindable(), admin, groups }: { d: Devices; admin: boolean; groups: Group[] } = $props();
  const s = $derived(d.settings);

  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let busy = $state(false);
  async function run(work: () => Promise<Devices>): Promise<boolean> {
    busy = true;
    failed = null;
    try {
      d = await work();
      return true;
    } catch (error) {
      failed = { error, again: () => run(work) };
      return false;
    } finally {
      busy = false;
    }
  }
  const set = (body: { updates?: boolean; screen?: number; keepOut?: boolean }) => run(async () => must(await api.PUT("/v0/devices/settings", { body })));

  const SCREEN: [string, string][] = [["5", "5 min"], ["10", "10 min"], ["30", "30 min"], ["0", "Never"]];
  const times = $derived(SCREEN.some(([v]) => v === String(s.screen)) ? SCREEN : [[String(s.screen), `${s.screen} min`] as [string, string], ...SCREEN]);

  // One app of the list, or the search for one more.
  let open = $state<string | null>(null);
  function how(id: string): { say: string; bad: boolean } {
    const n = onHow(id, d.devices);
    if (n.failed) return { say: `Did not install on ${n.failed}`, bad: true };
    return { say: !n.of ? "On the next computer" : n.there === n.of ? (n.of === 1 ? "Is there" : `On all ${n.of}`) : `On ${n.there} of ${n.of}`, bad: false };
  }

  const stuck = $derived(s.apps.some((a) => onHow(a.id, d.devices).failed));

  let wifi = $state<{ name: string; password: string } | null>(null);
  let shown = $state(false);
  async function giveWiFi(e: SubmitEvent) {
    e.preventDefault();
    if (await run(async () => must(await api.PUT("/v0/devices/wifi", { body: wifi! })))) {
      wifi = null;
      moment.show("happy", "Every computer knows the Wi-Fi in a minute.");
    }
  }
  const dropWiFi = async () => ((await run(async () => must(await api.DELETE("/v0/devices/wifi")))) && (wifi = null));

  // How long a person has, in the order it comes up most.
  const LANES = [
    { key: "encryption", icon: "lock", what: "Its disk is not encrypted", days: 30 },
    { key: "updates", icon: "up", what: "It had no update for 45 days", days: 14 },
    { key: "lost", icon: "search", what: "It is lost or stolen", days: 0 },
  ] as const;
</script>

{#snippet miss()}{#if failed}<div class="miss"><Failure error={failed.error} doing="changing what computers get" onretry={failed.again} /></div>{/if}{/snippet}

<Section icon="apps" title="On every computer" statement={stuck ? "Almost everyone has the apps they need." : s.apps.length ? "Everyone has the apps they need." : "Which apps does everyone need?"} caption={s.apps.length ? "They install by themselves, on new computers too." : "Choose them once. They install by themselves, on new computers too."}>
  <ul class="apps">
    {#each s.apps as a (a.id)}
      {@const h = how(a.id)}
      <li><button type="button" onclick={() => (open = a.id)}><AppIcon title={a.name} mark={mark(appKeys(a))} size={48} /><b>{a.name}</b><small class:bad={h.bad}>{h.say}</small>{#if a.groups.length}<small>{groupNames(a.groups).join(", ")}</small>{/if}</button></li>
    {/each}
    {#if admin}<li><button type="button" onclick={() => (open = "")}><span class="plus"><Icon name="plus" size={20} /></span><b>Add an app</b></button></li>{/if}
  </ul>
</Section>

<Section icon="set" title="Set up by itself" statement="Nobody has to look after their computer.">
  <Row icon="up" title="Updates" note="Each day, while people go on working">{#snippet trail()}<Switch on={s.updates} label="Computers install their updates by themselves" disabled={!admin || busy} onflip={() => set({ updates: !s.updates })} />{/snippet}</Row>
  <Row icon="desktop" title="The screen locks" note="When nobody has touched it for a while">{#snippet trail()}{#if admin}<Seg label="The screen locks after" options={times} bind:value={() => String(s.screen), (v) => void set({ screen: +v })} />{:else}{s.screen ? `${s.screen} min` : "Never"}{/if}{/snippet}</Row>
  <Row icon="net" title="Office Wi-Fi" note={s.wifi ? `Every computer knows “${s.wifi}”` : "Computers know it, nobody types the password"}>{#snippet trail()}{#if admin}<button type="button" class="b" onclick={() => ((failed = null), (shown = false), (wifi = { name: s.wifi ?? "", password: "" }))}>{s.wifi ? "Change" : "Add it"}</button>{/if}{/snippet}</Row>
  {#if !wifi && open === null}{@render miss()}{/if}
</Section>

<Section wide icon="shield" title="When a computer is not safe" statement={s.keepOut ? "Company apps close on it, after fair warning." : "Company apps stay open on it."} caption={s.keepOut ? "Its person sees a notice on the screen and gets a mail with what to do. Everything else on the computer works on, and the apps open again by themselves." : "Its person does not hear of it. Only a lost computer is shut out."}>
  {#snippet link()}{#if admin}<Switch on={s.keepOut} label="Close company apps on a computer that is not safe" disabled={busy} onflip={() => set({ keepOut: !s.keepOut })} />{/if}{/snippet}
  <ul class="lanes">
    {#each LANES as l (l.key)}
      {@const off = !s.keepOut && l.days > 0}
      <li class:off>
        <span class="what"><Icon name={l.icon} size={18} />{l.what}</span>
        <span class="way" style:--d={l.days / 30}>
          {#if l.days}<span class="time"><i></i><small>{off ? "Nothing happens" : `${l.days} days to put it right`}</small></span>{/if}
          {#if !off}<span class="shut"><span><Icon name="lock" size={14} /></span><small>{l.days ? "Apps close" : "Locked at once, signed out everywhere"}</small></span>{/if}
        </span>
      </li>
    {/each}
  </ul>
</Section>

{#if open !== null}<DeviceApps bind:d id={open} {groups} {admin} onclose={() => (open = null)} />{/if}
{#if wifi}
  <Sheet title="Office Wi-Fi" icon="net" onclose={() => (wifi = null)}>
    <form class="frm" onsubmit={giveWiFi}>
      <label>Name, as computers list it<input bind:value={wifi.name} maxlength="32" required autocomplete="off" /></label>
      <label>Password<input type={shown ? "text" : "password"} bind:value={wifi.password} minlength="8" maxlength="63" required autocomplete="new-password" /></label>
      <label class="tick"><input type="checkbox" bind:checked={shown} />Show the password</label>
      <small>It stays in the cell and on the company's computers.</small>
      {@render miss()}
      <div class="acts"><button class="b p" disabled={busy}>{busy ? "One moment …" : "Give it to every computer"}</button>{#if s.wifi}<button type="button" class="b" disabled={busy} onclick={dropWiFi}>Take it off again</button>{/if}</div>
    </form>
  </Sheet>
{/if}

<style>
  .apps {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(88px, 1fr));
    gap: var(--s3) 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .apps button {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 2px;
    width: 100%;
    height: 100%;
    padding: 12px 6px;
    border-radius: var(--r-md);
    background: none;
    text-align: center;
    transition: background var(--d1) var(--ease);
  }
  .apps button:hover {
    background: var(--tint-ink);
  }
  .apps b {
    margin-top: 8px;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }
  .apps small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .apps .bad {
    color: var(--warn-ink);
  }
  .plus {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 11px;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
    color: var(--t2);
  }
  .miss {
    margin-top: var(--s3);
  }
  .lanes {
    display: grid;
    gap: var(--s4);
    margin: var(--s5) 0 0;
    padding: 0;
    list-style: none;
  }
  .lanes li {
    display: grid;
    grid-template-columns: 240px minmax(0, 1fr);
    gap: 6px var(--s5);
    align-items: center;
  }
  .what {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .way {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .way small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  /* The time left is light that warms up until the apps close. */
  .time {
    position: relative;
    flex: 0 1 calc(var(--d) * 62%);
    display: grid;
    align-items: center;
    min-width: 9.5rem;
    min-height: 32px;
    padding: 0 14px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    overflow: hidden;
  }
  .time i {
    position: absolute;
    inset: 0;
    background: linear-gradient(90deg, transparent 20%, color-mix(in oklch, var(--warn) 55%, transparent));
  }
  .time small {
    position: relative;
    color: var(--ink);
    white-space: normal;
  }
  .off .time {
    flex-basis: 62%;
  }
  .off .time i {
    display: none;
  }
  .off .what,
  .off .time small {
    color: var(--mute);
  }
  .shut {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .shut > span {
    flex: none;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  @container sec (max-width: 640px) {
    .lanes li {
      grid-template-columns: minmax(0, 1fr);
    }
    .shut small {
      white-space: normal;
    }
  }
  @media (max-width: 720px) {
    .lanes li {
      grid-template-columns: minmax(0, 1fr);
    }
    .way small {
      white-space: normal;
    }
  }
</style>
