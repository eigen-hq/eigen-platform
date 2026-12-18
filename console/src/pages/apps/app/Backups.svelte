<script lang="ts">
  // An app's backups: pick a night, then bring all of it back or open it as
  // a copy next to the app. Every backup that is kept stands below.
  import { incomplete } from "../../../lib/backup";
  import { ago } from "../../../lib/time";
  import { plural } from "../../../lib/text";
  import Row from "../../../ds/page/Row.svelte";
  import BackupNights from "../../../ds/viz/BackupNights.svelte";
  import { nightsOf } from "../../backups/backups";
  import { doneAt, type AppPage, type Backup } from "./page.svelte";
  import Sure from "./Sure.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const list = $derived(s.backups ?? []);
  const nights = $derived(nightsOf(list));
  // The newest night that has one; the card may have picked another.
  let picked = $state(-1);
  const pick = $derived(picked >= 0 && picked < nights.length ? picked : s.night ? Math.max(0, nights.findIndex((n) => new Date(n.at).toDateString() === s.night)) : nights.findLastIndex((n) => n.state !== "miss"));
  const night = $derived(nights[pick]);
  const best = $derived(night?.backups.filter((b) => b.phase === "Completed").sort((x, y) => doneAt(y).localeCompare(doneAt(x)))[0]);
  const full = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });
  const clock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });
  const PART = { files: "its files", database: "its database", bucket: "its storage", keys: "its keys" } as const;
  const holds = (b: Backup) => (b.holds?.length ? `Holds ${b.holds.map((h) => PART[h]).join(", ")}` : "Complete");
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-n">{s.paused ? "Paused: the backup its pause took holds all of its data" : app.restoreTest ? `The last restore test ${app.restoreTest.passed ? "came up healthy" : "failed"}, ${ago(app.restoreTest.at)}` : list.length ? `${plural(list.length, "backup")} kept` : app.owner ? "The platform keeps no backups of a personal app" : "Each night, by itself"}</span>
    <span class="ap-z"><span class="zs {s.lastOk ? 'ok' : 'none'}"><i></i>{s.lastOk ? `Backed up ${ago(doneAt(s.lastOk))}` : app.copyOf ? "A copy keeps no backups" : "Nothing backed up yet"}</span></span>
  </div>
  {#if s.admin && !app.copyOf && !s.paused && !app.owner}<span class="ap-a"><button class="b" onclick={s.backupNow}>Back up now</button></span>{/if}
</div>
{#if nights.length > 1 && night}
  <section>
    <BackupNights {nights} bind:pick={() => pick, (v) => (picked = v)} />
    <div class="ax-pic it">
      <span><b>{full(night.at)}</b><small>{best ? `${clock(doneAt(best))} · ${incomplete(best) ? "Without its keys" : holds(best)}` : night.backups.length ? "It failed that night" : "No backup ran that night"}</small></span>
      {#if s.admin && best}
        <span class="ax-acts">
          <Sure {s} key="restore:{best.name}" label="Bring back" primary run={() => s.restore(best!)} />
          {#if !incomplete(best)}<Sure {s} key="copy:{best.name}" label="Open as a copy" run={() => s.openCopy(best!)} />{/if}
        </span>
      {/if}
    </div>
    <p class="ax-note">Bringing back sets {s.title} to how it was that night; what came after is backed up first. A copy opens next to it, so you look before you decide.</p>
  </section>
{/if}
<h3 class="ax-h">Every backup</h3>
<div class="ax-card">
  {#each list as b (b.name)}
    <Row icon="backup" title={ago(doneAt(b))} note={b.phase === "Failed" && b.message ? b.message.split(" Details: ")[0]! : b.reason || b.message || b.name}>
      {#snippet trail()}
        {#if s.admin && b.phase === "Completed"}
          {#if !incomplete(b)}<Sure {s} key="copy-row:{b.name}" label="Copy" run={() => s.openCopy(b)} />{/if}
          <Sure {s} key="restore-row:{b.name}" label="Bring back" run={() => s.restore(b)} />
        {:else}<span class="okm">{incomplete(b) ? "Without its keys" : b.phase}</span>{/if}
      {/snippet}
    </Row>
  {:else}<p class="ax-note">{app.copyOf ? `A copy keeps no backups: it came from a backup of ${app.copyOf.app}.` : app.owner ? `${s.title} belongs to one person, and the platform keeps no backups of it.` : `${s.title} has no backup yet.`}</p>{/each}
</div>

<style>
  .it {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
  }
  .it > span:first-child {
    display: grid;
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
