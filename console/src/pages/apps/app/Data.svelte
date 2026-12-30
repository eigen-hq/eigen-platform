<script lang="ts">
  // An app's backups (E-578, E-587): the last two weeks a day at a time,
  // each mark a way back to it, and what was tried for real said in words. Where the data lies is a row under it (About).
  import { plural } from "../../../lib/text";
  import { ago, localTimes } from "../../../lib/time";
  import Facts, { type Fact } from "../../../ds/page/Facts.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import DayMark from "../../../ds/viz/DayMark.svelte";
  import { nightsOf } from "../../backups/backups";
  import { doneAt, type AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const kept = $derived((!app.owner || app.assistant) && !app.copyOf);
  const nights = $derived(kept && s.backups ? nightsOf(s.backups) : []);
  const none = $derived(nights.filter((n) => n.state === "miss").length);
  const busy = $derived(s.backups?.some((b) => b.phase === "Running" || b.phase === "Pending"));
  const when = (iso: string) => {
    const d = new Date(iso), clock = d.toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });
    const back = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(iso).setHours(0, 0, 0, 0)) / 864e5);
    return back === 0 ? `today at ${clock}` : back === 1 ? `yesterday at ${clock}` : `on ${d.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" })}`;
  };
  const statement = $derived(busy ? "I am backing it up right now" : !kept ? (app.copyOf ? "A copy keeps no backups" : "No backups of a personal app") : s.lastOk ? `Backed up ${when(doneAt(s.lastOk))}` : "Nothing backed up yet");
  const wd = (at: number) => new Date(at).toLocaleDateString("en", { weekday: "short" }).slice(0, 2);
  const tried = $derived(kept && app.restoreTest ? app.restoreTest : undefined);
  const triedOn = $derived(tried ? new Date(tried.at).toDateString() : "");
  const PART = { files: "its files", database: "its database", bucket: "its storage", keys: "its keys" } as const;
  const facts = $derived<Fact[]>([
    ...(tried ? [{ key: "tried", icon: tried.passed ? "check" : "x", name: tried.passed ? "Tried for real" : "Its copy did not come up", is: tried.passed ? `came back, ${ago(tried.at)}` : ago(tried.at), tone: tried.passed ? undefined : "bad", href: "/backups" } satisfies Fact] : []),
    ...(s.lastOk?.holds?.length ? [{ key: "holds", icon: "files", name: "In the copy", is: s.lastOk.holds.map((h) => PART[h]).join(", "), go: () => open() } satisfies Fact] : []),
    ...(nights.length ? [{ key: "back", icon: "undo", name: "Goes back to", is: `any of ${plural(nights.filter((n) => n.state !== "miss").length, "day")}`, go: () => open() } satisfies Fact] : []),
  ]);
  function open(night = "") {
    s.night = night;
    s.show("backups");
  }
</script>

<Section icon="backup" title="Backup and data" {statement}>
  {#snippet link()}{#if kept}<button class="lk" onclick={() => open()}>Backups ›</button>{/if}{/snippet}
  {#if nights.length}
    <div class="n14" style:--n={Math.max(7, nights.length)}>
      {#each nights as n, i (n.at)}
        {@const stamp = new Date(n.at).toDateString() === triedOn}
        {@const now = new Date(n.at).toDateString() === new Date().toDateString()}
        <button type="button" class:now title="{n.label}{stamp ? `, ${tried!.passed ? 'restored and checked' : 'its copy did not come up'}` : ''}" aria-label="{n.label}. See what was kept." onclick={() => open(new Date(n.at).toDateString())}><DayMark state={n.state} p={i / Math.max(1, nights.length - 1)} size={24} /><small aria-hidden="true">{wd(n.at)}</small><b aria-hidden="true">{new Date(n.at).getDate()}</b></button>
      {/each}
    </div>
    {#if none}<p class="small held">{plural(none, "night")} without a backup</p>{/if}
  {/if}
  {#if kept && s.backups}<div class="fs"><Facts {facts} narrow /></div>{/if}
  {#if kept && app.restoreTestHeld}<p class="small held">The next try waits: {localTimes(app.restoreTestHeld.message)}</p>{/if}
  {#if s.growAsked}<p class="small held">More room is on its way.</p>{/if}
</Section>

<style>
  .n14 {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    margin: 4px -4px 0;
  }
  .n14 button {
    display: grid;
    justify-items: center;
    gap: 4px;
    padding: 10px 0;
    border-radius: var(--r-md);
    background: none;
    font-size: var(--t-micro);
    line-height: 1.2;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
    transition: background var(--d1) var(--ease);
  }
  .n14 small {
    margin-top: 4px;
    font-size: inherit;
  }
  .n14 b {
    font-size: var(--t-cap);
    font-weight: 500;
    color: var(--t2);
  }
  .n14 .now,
  .n14 .now b {
    color: var(--ink);
    font-weight: 600;
  }
  .n14 button:hover {
    background: var(--tint-ink);
  }
  .fs {
    margin-top: var(--s5);
  }
  .held {
    margin-top: 10px;
  }
  @container sec (max-width: 420px) {
    .n14 {
      margin-inline: -4px;
    }
    .n14 :global(i) {
      width: 20px;
    }
  }
</style>
