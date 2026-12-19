<script lang="ts">
  // An app's backups and data (E-578): the last nights to go back to, the
  // coming one, the one that was tried for real, and the machines its data
  // lies on, as full as they are.
  import { ago, localTimes } from "../../../lib/time";
  import Icon from "../../../ds/Icon.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import { nightsOf } from "../../backups/backups";
  import { doneAt, gib, type AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const kept = $derived(!app.owner && !app.copyOf);
  const nights = $derived(kept && s.backups ? nightsOf(s.backups) : []);
  const has = (state: string) => nights.some((n) => n.state === state);
  const busy = $derived(s.backups?.some((b) => b.phase === "Running" || b.phase === "Pending"));
  const when = (iso: string) => {
    const d = new Date(iso), clock = d.toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });
    const back = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(iso).setHours(0, 0, 0, 0)) / 864e5);
    return back === 0 ? `today at ${clock}` : back === 1 ? `yesterday at ${clock}` : `on ${d.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" })}`;
  };
  const statement = $derived(busy ? "I am backing it up right now" : !kept ? (app.copyOf ? "A copy keeps no backups" : "No backups of a personal app") : s.lastOk ? `Backed up ${when(doneAt(s.lastOk))}` : "Nothing backed up yet");
  const date = (at: number) => new Date(at).toLocaleDateString("en-GB", { day: "numeric", month: "short" });
  const tried = $derived(kept && app.restoreTest ? app.restoreTest : undefined);
  const triedOn = $derived(tried ? new Date(tried.at).toDateString() : "");
  // What its files and its database take on the disks now, every copy
  // counted, of the room they may fill: each machine holds its share.
  const homes = $derived(app.data?.machines?.length ? app.data.machines : s.machines);
  const two = $derived(s.copyOn || homes.length > 1);
  const took = $derived(s.disk ? (s.disk.files + s.disk.database) / (app.data?.secondCopy === "On" ? 2 : 1) : 0);
  const room = $derived(app.data ? gib(app.data.size) * 1024 ** 3 : 0);
  const size = (n: number) => (n >= 1024 ** 3 ? `${(n / 1024 ** 3).toFixed(n >= 10 * 1024 ** 3 ? 0 : 1)} GB` : `${Math.max(1, Math.round(n / 1024 ** 2))} MB`);
  const full = $derived(took && room ? Math.min(100, (took / Math.max(room, took)) * 100) : 0);
  const holds = $derived(room ? (took ? `${size(took)} of ${size(room)}` : size(room)) : "");
  function open(night = "") {
    s.night = night;
    s.show("backups");
  }
</script>

<Section icon="backup" title="Backup and data" {statement}>
  {#snippet link()}{#if kept}<button class="lk" onclick={() => open()}>Backups ›</button>{/if}{/snippet}
  {#if nights.length}
    <div class="n14" style:--n={Math.max(7, nights.length) + 1}>
      {#each nights as n, i (n.at)}
        {@const stamp = new Date(n.at).toDateString() === triedOn}
        <button type="button" class={n.state} class:now={i === nights.length - 1} title="{n.label}{stamp ? `, ${tried!.passed ? 'brought back and checked' : 'its copy did not come up'}` : ''}" aria-label="{n.label}. See what was kept." style:--j={i} onclick={() => open(new Date(n.at).toDateString())}>{#if stamp}<Icon name={tried!.passed ? "check" : "warn"} size={14} />{/if}</button>
      {/each}
      <span class="soon" title="The next one, tonight"><Icon name="moon" size={13} /></span>
    </div>
    <div class="ends"><span>{date(nights[0]!.at)}</span><span>{date(nights.at(-1)!.at)}</span><span>tonight</span></div>
    {#if has("late") || has("miss")}<p class="leg">{#if has("late")}<span><i></i>caught up later</span>{/if}{#if has("miss")}<span><i class="miss"></i>no backup</span>{/if}</p>{/if}
  {/if}
  {#if kept && (s.backups?.length || tried)}
    <div class="ax-acts go">
      {#if s.backups?.length}<button class="b" onclick={() => open()}><Icon name="reset" size={14} />Bring something back</button>{/if}
      {#if tried}{#if tried.passed}<span class="okm"><Icon name="check" size={14} />Tried for real, {ago(tried.at)}</span>{:else}<a class="lk" href="/backups">Its copy did not come up ›</a>{/if}{/if}
    </div>
  {/if}
  {#if kept && app.restoreTestHeld}<p class="small held">The next try waits: {localTimes(app.restoreTestHeld.message)}</p>{/if}
  {#if app.data || s.nodes.length > 1 || s.mine}
    <button type="button" class="hm" class:two onclick={() => s.show("store")} aria-label="Where it lies: {homes.join(' and ') || 'no machine named'}{holds ? `, ${holds}` : ''}{two ? ', with a second copy' : ''}">
      <span class="m"><i style:width="{full}%"></i><Icon name="server" size={16} /><b>{homes[0] ?? (s.up ? "Your machines" : "No machine yet")}</b><small>{holds}</small></span>
      {#if two}<span class="m"><i style:width="{full}%"></i><Icon name="copy" size={16} /><b>{homes[1] ?? "A second machine"}</b><small>{app.data?.secondCopy === "Copying" ? "being copied" : "the same again"}</small></span>{/if}
    </button>
  {/if}
  {#if s.growAsked}<p class="small held">More room is on its way.</p>{/if}
</Section>

<style>
  .n14 {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: 4px;
    height: 64px;
    margin-top: 4px;
  }
  .n14 button {
    display: grid;
    place-items: center;
    padding: 0;
    border-radius: var(--r-xs);
    background: var(--hl3);
    color: var(--ink);
    transform-origin: 50% 100%;
    animation: growy 0.5s calc(0.15s + var(--j) * 28ms) var(--ease) both;
    transition: background var(--d1) var(--ease);
  }
  .n14 button:hover {
    background: var(--mute);
  }
  .n14 .now {
    background: var(--ink);
    color: var(--bg-page);
  }
  .n14 .late {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .n14 .miss {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .soon {
    display: grid;
    place-items: center;
    border-radius: var(--r-xs);
    border: 1px dashed var(--hl3);
    color: var(--mute);
  }
  .ends {
    display: flex;
    justify-content: space-between;
    margin-top: 6px;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .ends span:nth-child(2) {
    margin-left: auto;
    margin-right: 10px;
    color: var(--ink);
    font-weight: 600;
  }
  .leg {
    display: flex;
    gap: 16px;
    margin: 6px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .leg span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .leg i {
    width: 10px;
    height: 10px;
    border-radius: 3px;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .leg .miss {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .go {
    gap: 8px 14px;
    margin-top: 14px;
  }
  .go .okm :global(svg) {
    color: var(--ok);
  }
  .held {
    margin-top: 10px;
  }
  /* The machines its data lies on, each as full as it is. */
  .hm {
    display: grid;
    gap: 14px;
    width: 100%;
    margin-top: 20px;
    padding: 0;
    background: none;
    text-align: left;
  }
  .hm.two {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .m {
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 0 10px;
    min-height: 68px;
    padding: 10px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    transition: box-shadow var(--d1) var(--ease);
  }
  .hm:hover .m {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .m + .m::before {
    content: "";
    position: absolute;
    right: 100%;
    width: 14px;
    height: 6px;
    border: solid var(--hl3);
    border-width: 1.5px 0;
  }
  .m > i {
    position: absolute;
    inset: 0 auto 0 0;
    border-radius: var(--r-md) 0 0 var(--r-md);
    background: var(--tint2);
    transform-origin: 0 50%;
    animation: growx 0.8s 0.3s var(--ease) both;
  }
  .m > :not(i) {
    position: relative;
  }
  .m > :global(svg) {
    grid-row: 1 / span 2;
    color: var(--mute);
  }
  .m b {
    overflow-wrap: anywhere;
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .m small {
    grid-column: 2;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  @container sec (max-width: 320px) {
    .hm.two {
      grid-template-columns: minmax(0, 1fr);
      gap: 8px;
    }
    .m + .m::before {
      content: none;
    }
  }
</style>
