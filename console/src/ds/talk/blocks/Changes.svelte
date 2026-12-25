<script lang="ts">
  // The changes since a time (E-560, the design's Aenderungen and Seit):
  // what changed, newest first, with Undo where an admin can take one back.
  // A long list shows its newest and says how many more there are.
  import { api, must } from "../../../lib/api/client";
  import { plural } from "../../../lib/text";
  import { day, clock24 } from "../../../lib/time";
  import ChangeRow from "./ChangeRow.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, Reading, type Props } from "./read.svelte";

  let { b, onhide }: Props = $props();
  const admin = isAdmin();
  const MOST = 5;
  const since = $derived(Date.parse(b.subject ?? ""));

  const r = new Reading(async () => {
    const [changes, apps] = await Promise.all([api.GET("/v0/changes").then(must), api.GET("/v0/apps").then(must)]);
    const t = Date.parse(b.subject ?? "");
    return { changes: changes.filter((c) => Date.parse(c.startedAt ?? c.createdAt) >= t), titles: new Map(apps.map((a) => [a.name, a.title || a.name])) };
  }, () => onhide());
  const act = new Act(r.run);
  const from = $derived(Number.isNaN(since) ? "" : `${day(new Date(since).toISOString())}, ${clock24(new Date(since).toISOString())}`);
</script>

<Frame {r} {act} reading="reading the changes since {from}" doing="the changes since {from}" gone="The change log is gone.">
  {#snippet children(g)}
    {#if !g.changes.length}
      <p class="none">Nothing changed since {from}.</p>
    {:else}
      {#each g.changes.slice(0, MOST) as c (c.name)}
        <ChangeRow {c} title={g.titles.get(c.app) ?? c.app} {act} {admin} />
      {/each}
      {#if g.changes.length > MOST}<p class="none"><a class="lk" href="/changes">{plural(g.changes.length - MOST, "more change")} since {from}</a></p>{/if}
    {/if}
  {/snippet}
</Frame>

<style>
  .none {
    margin: 0;
    padding: 6px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
