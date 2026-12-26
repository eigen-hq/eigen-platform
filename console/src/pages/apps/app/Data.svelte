<script lang="ts">
  // An app's backups (E-578, E-587): the last nights to go back to as moons,
  // tonight as the ring it still is, a check under the one that was tried
  // for real. Where the data lies is a row under it (About).
  import { plural } from "../../../lib/text";
  import { ago, localTimes } from "../../../lib/time";
  import Icon from "@cell/ui/Icon.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Moon from "../../../ds/viz/Moon.svelte";
  import { nightsOf } from "../../backups/backups";
  import { doneAt, type AppPage } from "./page.svelte";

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
  {#if kept && tried}
    <div class="ax-acts go">
      {#if tried.passed}<span class="okm"><Icon name="check" size={14} />Tried for real, {ago(tried.at)}</span>{:else}<a class="lk" href="/backups">Its copy did not come up ›</a>{/if}
    </div>
  {/if}
  {#if kept && app.restoreTestHeld}<p class="small held">The next try waits: {localTimes(app.restoreTestHeld.message)}</p>{/if}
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
</style>
