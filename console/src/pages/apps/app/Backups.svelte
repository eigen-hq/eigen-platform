<script lang="ts">
  // An app's backups: pick a night, then bring all of it back or open it as
  // a copy next to the app. Every backup that is kept stands below.
  import { incomplete } from "../../../lib/backup";
  import { ago } from "../../../lib/time";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import BackupNights from "../../../ds/viz/BackupNights.svelte";
  import { held, nightsOf } from "../../backups/backups";
  import { doneAt, type AppPage, type Backup } from "./page.svelte";
  import Sure from "./Sure.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const list = $derived(s.backups ?? []);
  const nights = $derived(nightsOf(list));
  let all = $state(false);
  // The newest night that has one; the card may have picked another.
  let picked = $state(-1);
  const pick = $derived(picked >= 0 && picked < nights.length ? picked : s.night ? Math.max(0, nights.findIndex((n) => new Date(n.at).toDateString() === s.night)) : nights.findLastIndex((n) => n.state !== "miss"));
  const night = $derived(nights[pick]);
  const best = $derived(night?.backups.filter((b) => b.phase === "Completed").sort((x, y) => doneAt(y).localeCompare(doneAt(x)))[0]);
  const full = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });
  const clock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });
  const PART = { files: "its files", database: "its database", bucket: "its storage", keys: "its keys" } as const;
  const SIGN = { files: "files", database: "db", bucket: "server", keys: "key" } as const;
  const PHASE: Record<string, string> = { Pending: "Pending", Running: "Running", Completed: "Completed", Failed: "Failed" };
  const holds = (b: Backup) => (b.holds?.length ? `Holds ${b.holds.map((h) => PART[h]).join(", ")}` : "Complete");
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-z"><span class="zs {s.lastOk ? 'ok' : 'none'}"><i></i>{s.lastOk ? `Backed up ${ago(doneAt(s.lastOk))}` : app.copyOf ? "A copy keeps no backups" : app.owner && !app.assistant ? "No backups of a personal app" : "Nothing backed up yet"}</span>
      {#if app.restoreTest}<span class="zs {app.restoreTest.passed ? 'ok' : 'bad'}"><i></i>{app.restoreTest.passed ? "Tried for real" : "The last try to restore it failed"}, {ago(app.restoreTest.at)}</span>{/if}
    </span>
  </div>
  {#if s.admin && !app.copyOf && !s.paused && (!app.owner || app.assistant)}<span class="ap-a"><button class="b" onclick={s.backupNow}>Back up now</button></span>{/if}
</div>
{#if nights.length > 1 && night}
  <section>
    <BackupNights {nights} bind:pick={() => pick, (v) => (picked = v)} />
    <div class="ax-pic it">
      <span><b>{full(night.at)}</b>{#if best && best.holds?.length && !incomplete(best)}<span class="hd" role="img" aria-label={holds(best)}><small>{clock(doneAt(best))}</small>{#each best.holds as h (h)}<i title={PART[h]}><Icon name={SIGN[h]} size={14} /></i>{/each}</span>{:else}<small>{best ? `${clock(doneAt(best))} · ${incomplete(best) ? "Without its keys" : holds(best)}` : night.backups.length ? "It failed that night" : "No backup ran that night"}</small>{/if}</span>
      {#if s.admin && best}
        <span class="ax-acts">
          <Sure {s} key="restore:{best.name}" label="Restore" primary means="{s.title} as it was that night. What came after is backed up first." run={() => s.restore(best!)} />
          {#if !incomplete(best) && !app.assistant}<Sure {s} key="copy:{best.name}" label="Open as a copy" means="A copy opens next to it. {s.title} itself stays as it is." run={() => s.openCopy(best!)} />{/if}
        </span>
      {/if}
    </div>
  </section>
{/if}
{#if nights.length > 1 && night}<div class="ax-pills"><button class="ax-pill" aria-expanded={all} onclick={() => (all = !all)}><Icon name="backup" size={14} />Every backup<small>{list.length}</small></button></div>{/if}
{#if all || !(nights.length > 1 && night)}
<div class="ax-card gap flat">
  {#each list as b (b.name)}
    <Row icon="backup" title={ago(doneAt(b))} note={b.phase === "Failed" && b.message ? b.message.split(" Details: ")[0]! : held(b) ? held(b) : b.reason === "scheduled" ? "" : b.reason || b.message || b.name}>
      {#snippet trail()}
        {#if s.admin && b.phase === "Completed"}
          {#if !incomplete(b) && !app.assistant}<Sure {s} key="copy-row:{b.name}" label="Copy" run={() => s.openCopy(b)} />{/if}
          <Sure {s} key="restore-row:{b.name}" label="Restore" run={() => s.restore(b)} />
        {:else}<span class="okm">{incomplete(b) ? "Without its keys" : (PHASE[b.phase] ?? b.phase)}</span>{/if}
      {/snippet}
    </Row>
  {:else}<p class="ax-note none">{app.copyOf ? `It came from a backup of ${app.copyOf.app}.` : app.owner && !app.assistant ? "It belongs to one person." : "The first comes tonight."}</p>{/each}
</div>
{/if}

<style>
  /* Many nights: their two buttons stay beside the date on a phone too. */
  .flat {
    container-type: normal;
  }
  .it {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
  }
  .it > span:first-child {
    display: grid;
    gap: 2px;
  }
  /* The moment, and what the backup of it holds. */
  .hd {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--mute);
  }
  .hd i {
    display: grid;
  }
  .gap {
    margin-top: 8px;
  }
  .none {
    margin: 8px 0;
  }
  .ax-pill small {
    color: var(--mute);
  }
  .it b {
    font-size: var(--t-lead);
    line-height: 1.3;
  }
  .it small {
    font-size: var(--t-sm);
    color: var(--mute);
  }
</style>
