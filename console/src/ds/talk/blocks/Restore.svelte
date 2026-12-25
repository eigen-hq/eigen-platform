<script lang="ts">
  // An app back to a night (E-560, the design's Zurueckholen): its backups
  // one step at a time, and Bring back as on the Backups page. What the app
  // holds now stays in a safety backup, so it needs no second question.
  // A single file back follows once the platform restores files.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { logoKeys, mark } from "../../../lib/logos";
  import { plural } from "../../../lib/text";
  import { clock24, day } from "../../../lib/time";
  import AppIcon from "../../AppIcon.svelte";
  import Row from "../../page/Row.svelte";
  import Stepper from "../../page/Stepper.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, Reading, waits, type Props } from "./read.svelte";

  type Backup = components["schemas"]["Backup"];
  let { b, onhide }: Props = $props();
  const admin = isAdmin();

  const r = new Reading(async () => {
    const path = { params: { path: { name: b.subject ?? "" } } };
    const [app, backups] = await Promise.all([api.GET("/v0/apps/{name}", path).then(must), api.GET("/v0/apps/{name}/backups", path).then(must)]);
    // Newest first, as the API lists them; only those that hold the app.
    return { app, backups: backups.filter((x) => x.phase === "Completed") };
  }, () => onhide());
  const act = new Act(r.run);
  let at = $state(0);

  const when = (x: Backup) => {
    const iso = x.completedAt ?? x.createdAt;
    return `${day(iso)}, ${clock24(iso)}`;
  };
  const bringBack = (app: components["schemas"]["App"], x: Backup) =>
    act.run("restore", async () => {
      const c = must(await api.POST("/v0/apps/{name}/restore", { params: { path: { name: app.name } }, body: { backup: x.name, reason: `brought back to the backup of ${when(x)}, from an agent's answer in the console` } }));
      return waits(c) ? "Asked for. It waits for a yes under Changes." : `On its way: ${app.title || app.name} comes back to ${when(x)}. What it holds now stays in a safety backup, so this can be undone.`;
    });
</script>

<Frame {r} {act} reading="reading the backups of {b.subject}" doing="the backups of {b.subject}" gone="{b.subject} is no longer in the cell.">
  {#snippet children(g)}
    {@const a = g.app}
    {@const i = Math.min(at, Math.max(0, g.backups.length - 1))}
    {@const x = g.backups[i]}
    <Row title={a.title || a.name} note={g.backups.length ? `${plural(g.backups.length, "backup")} kept · newest: ${when(g.backups[0]!)}` : "no backup to bring back yet"}>
      {#snippet lead()}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={32} />{/snippet}
    </Row>
    {#if x}
      <div class="pline0">
        <span class="cap2">Back to</span>
        <!-- Older is a step back in time: down goes older. -->
        <Stepper value={when(x)} label="Which backup" down={() => (at = i + 1)} up={() => (at = i - 1)} min={i >= g.backups.length - 1} max={i <= 0} />
        {#if admin}<button type="button" class="b sm p" disabled={!!act.busy} onclick={() => bringBack(a, x)}>Bring back</button>{/if}
      </div>
    {/if}
  {/snippet}
</Frame>
