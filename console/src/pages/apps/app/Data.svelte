<script lang="ts">
  // An app's backups and data (E-578, E-587): the last nights to go back to
  // as moons, tonight as the ring it still is, a check under the one that
  // was tried for real, and the machines its data lies on as vessels, as
  // full as they are, one line between them that keeps them the same.
  import { plural, decimal } from "../../../lib/text";
  import { ago, localTimes } from "../../../lib/time";
  import Icon from "@cell/ui/Icon.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Moon from "../../../ds/viz/Moon.svelte";
  import Tank from "../../../ds/viz/Tank.svelte";
  import Wires from "../../../ds/viz/Wires.svelte";
  import { nightsOf } from "../../backups/backups";
  import { doneAt, gib, type AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const kept = $derived(!app.owner && !app.copyOf);
  const nights = $derived(kept && s.backups ? nightsOf(s.backups) : []);
  const none = $derived(nights.filter((n) => n.state === "miss").length);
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
  const size = (n: number) => (n >= 1024 ** 3 ? `${decimal(n / 1024 ** 3, n >= 10 * 1024 ** 3 ? 0 : 1, true)} GB` : `${Math.max(1, Math.round(n / 1024 ** 2))} MB`);
  const full = $derived(took && room ? Math.min(100, (took / Math.max(room, took)) * 100) : 0);
  const holds = $derived(room ? (took ? `${size(took)} of ${size(room)}` : size(room)) : "");
  const first = $derived(homes[0] ?? (s.up ? "Your machines" : "No machine yet")), second = $derived(homes[1] ?? "A second machine"), copy = $derived(app.data?.secondCopy === "Copying" ? "being copied" : "the same again");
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
        <button type="button" class:now={i === nights.length - 1} title="{n.label}{stamp ? `, ${tried!.passed ? 'brought back and checked' : 'its copy did not come up'}` : ''}" aria-label="{n.label}. See what was kept." onclick={() => open(new Date(n.at).toDateString())}><Moon state={n.state} p={i / Math.max(1, nights.length - 1)} size={22} /><em class:bad={stamp && !tried!.passed}>{#if stamp}<Icon name={tried!.passed ? "check" : "warn"} size={13} />{/if}</em></button>
      {/each}
      <span class="soon" title="The next one, tonight"><Moon state="none" size={22} /></span>
    </div>
    <div class="ends"><span>{date(nights[0]!.at)}</span><span>{date(nights.at(-1)!.at)}</span><span>tonight</span></div>
    {#if none}<p class="small held">{plural(none, "night")} without a backup</p>{/if}
  {/if}
  {#if kept && (s.backups?.length || tried)}
    <div class="ax-acts go">
      {#if s.backups?.length}<button class="b" onclick={() => open()}><Icon name="reset" size={14} />Bring something back</button>{/if}
      {#if tried}{#if tried.passed}<span class="okm"><Icon name="check" size={14} />Tried for real, {ago(tried.at)}</span>{:else}<a class="lk" href="/backups">Its copy did not come up ›</a>{/if}{/if}
    </div>
  {/if}
  {#if kept && app.restoreTestHeld}<p class="small held">The next try waits: {localTimes(app.restoreTestHeld.message)}</p>{/if}
  {#if app.data || s.nodes.length > 1 || s.mine}
    <button type="button" class="hm" class:two onclick={() => s.show("store")} aria-label="Where it lies: {first} {holds}{two ? `, ${second} ${copy}` : ''}">
      {#if two}<Wires wires={[{ from: "m1", to: "m2", both: true, state: app.data?.secondCopy === "Waiting" ? "rest" : "works" }]} />{/if}
      <span class="m" data-at="m1"><span class="v"><Tank pct={full} height={100} label={holds} /></span><Icon name="server" size={16} /><b>{first}</b>{" "}<small>{holds}</small></span>
      {#if two}<span class="m" data-at="m2"><span class="v"><Tank pct={app.data?.secondCopy === "Copying" || app.data?.secondCopy === "Waiting" ? 0 : full} height={100} label={holds} /></span><Icon name="copy" size={16} /><b>{second}</b>{" "}<small>{copy}</small></span>{/if}
    </button>
  {/if}
  {#if s.growAsked}<p class="small held">More room is on its way.</p>{/if}
</Section>

<style>
  .n14 {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    margin: 4px -4px 0;
  }
  .n14 button,
  .soon {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 2px;
    padding: 10px 0 2px;
    border-radius: var(--r-md);
    background: none;
    color: var(--ok);
    transition: background var(--d1) var(--ease);
  }
  .n14 button:hover {
    background: var(--tint-ink);
  }
  em {
    height: 14px;
  }
  em.bad {
    color: var(--bad);
  }
  .soon {
    opacity: 0.6;
  }
  .ends {
    display: flex;
    justify-content: space-between;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .ends span:nth-child(2) {
    margin-left: auto;
    margin-right: 10px;
    color: var(--ink);
    font-weight: 600;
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
    position: relative;
    display: grid;
    gap: 44px;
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
    align-content: start;
    gap: 0 10px;
    height: 100px;
    padding: 10px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    overflow: hidden;
    transition: box-shadow var(--d1) var(--ease);
  }
  .hm:hover .m {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .v {
    position: absolute;
    inset: 0;
  }
  .m > :not(.v) {
    position: relative;
    text-shadow: 0 0 3px var(--bg-page), 0 0 6px var(--bg-page), 0 0 9px var(--bg-page);
  }
  .m > :global(svg) {
    grid-row: 1 / span 2;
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
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  /* A night stays wide enough for a finger; the one to come needs no tap. */
  @container sec (max-width: 420px) {
    .n14 {
      grid-template-columns: repeat(calc(var(--n) - 1), minmax(0, 1fr)) 14px;
      margin-inline: -18px;
    }
    .n14 :global(i) {
      width: 15px;
    }
  }
  @container sec (max-width: 320px) {
    .hm.two {
      grid-template-columns: minmax(0, 1fr);
      gap: 28px;
    }
  }
</style>
