<script lang="ts">
  // An app's database back to a time (E-560, the design's Datenbank): its
  // size and growth, an hour to step back to within what the copies reach,
  // and Bring back as on the Databases page. What it holds now stays in a
  // safety backup, so it needs no second question.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { bytes } from "../../../lib/change";
  import { clock24, day } from "../../../lib/time";
  import Row from "../../page/Row.svelte";
  import Stepper from "../../page/Stepper.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, Reading, waits, type Props } from "./read.svelte";

  type Db = components["schemas"]["Database"];
  let { b, onhide }: Props = $props();
  const admin = isAdmin();
  const HOUR = 36e5;

  const r = new Reading(async () => ({ db: must(await api.GET("/v0/databases")).find((x) => x.app === b.subject) }), () => onhide());
  const act = new Act(r.run);
  // Hours back from now.
  let back = $state(1);

  const time = (t: number) => {
    const iso = new Date(t).toISOString();
    return `${day(iso)}, ${clock24(iso)}`;
  };
  // A time the copies reach: inside one of the spans.
  const reached = (x: Db, t: number) => x.restore.some((s) => t >= Date.parse(s.from) && t <= (s.now ? Date.now() : Date.parse(s.to)));
  const oldest = (x: Db) => Math.min(...x.restore.map((s) => Date.parse(s.from)));
  const bringBack = (x: Db, t: number) =>
    act.run("restore", async () => {
      const c = must(await api.POST("/v0/apps/{name}/database/restore", { params: { path: { name: x.app } }, body: { at: new Date(t).toISOString(), reason: `the database back to ${time(t)}, from an agent's answer in the console` } }));
      return waits(c) ? "Asked for. It waits for a yes under Changes." : `On its way: the database of ${x.title} goes back to ${time(t)}. What it holds now stays in a safety backup, so this can be undone.`;
    });
</script>

<Frame {r} {act} reading="reading the database of {b.subject}" doing="the database of {b.subject}" gone="{b.subject} is no longer in the cell.">
  {#snippet children(g)}
    {#if !g.db}
      <p class="none">{b.subject} has no database of its own.</p>
    {:else}
      {@const x = g.db}
      {@const now = Date.now()}
      {@const most = x.restore.length ? Math.floor((now - oldest(x)) / HOUR) : 0}
      {@const h = Math.max(1, Math.min(back, most))}
      {@const t = now - h * HOUR}
      <Row icon="db" title={x.title} note={[x.engine === "postgres" ? "PostgreSQL" : x.engine === "mariadb" ? "MariaDB" : "MySQL", x.size == null ? "" : bytes(x.size), x.growth ? `${x.growth > 0 ? "+" : "−"}${bytes(Math.abs(x.growth))} in 30 days` : ""].filter(Boolean).join(" · ")} />
      {#if most >= 1}
        <div class="pline0">
          <span class="cap2">Back to</span>
          <Stepper value={time(t)} label="Back to which hour" down={() => (back = h + 1)} up={() => (back = h - 1)} min={h >= most} max={h <= 1} />
          {#if admin}<button type="button" class="b sm p" disabled={!!act.busy || !reached(x, t)} onclick={() => bringBack(x, t)}>Bring back</button>{/if}
        </div>
        {#if !reached(x, t)}<p class="none">No copy reaches that hour: step to another.</p>{/if}
      {:else}
        <p class="none">{x.engine === "postgres" ? "Its copies do not reach back an hour yet." : "Only a PostgreSQL database goes back to a minute; this one comes back with its app's backup."}</p>
      {/if}
    {/if}
  {/snippet}
</Frame>

<style>
  .none {
    margin: 0;
    padding: 4px 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
