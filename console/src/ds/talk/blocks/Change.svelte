<script lang="ts">
  // One change by its name (E-560, the design's Aenderung): how it ended,
  // with Undo where an admin can take it back.
  import { api, must } from "../../../lib/api/client";
  import ChangeRow from "./ChangeRow.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, missing, Reading, refused, type Props } from "./read.svelte";

  let { b, onhide }: Props = $props();
  const admin = isAdmin();

  const r = new Reading(async () => {
    const c = must(await api.GET("/v0/changes/{name}", { params: { path: { name: b.subject ?? "" } } }));
    // A removed app's change keeps the app's name.
    let title = c.app;
    try {
      title = must(await api.GET("/v0/apps/{name}", { params: { path: { name: c.app } } })).title || c.app;
    } catch (e) {
      if (!missing(e) && !refused(e)) throw e;
    }
    return { c, title };
  }, () => onhide());
  const act = new Act(r.run);
</script>

<Frame {r} {act} reading="reading the change {b.subject}" doing="the change {b.subject}" gone="This change is gone from the change log.">
  {#snippet children(g)}
    <ChangeRow c={g.c} title={g.title} {act} {admin} />
  {/snippet}
</Frame>
