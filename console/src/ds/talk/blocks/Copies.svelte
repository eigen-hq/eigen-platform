<script lang="ts">
  // Where the backups are kept (E-560, the design's Kopien; E-565): the
  // target every backup goes to, and each place that holds a copy, with
  // whether it holds them all. Places are added on Backups.
  import { api, must } from "../../../lib/api/client";
  import { copiesLine, placeTag, placeTitle } from "../../../pages/backups/backups";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../page/Row.svelte";
  import Frame from "./Frame.svelte";
  import { Reading, type Props } from "./read.svelte";

  let { onhide }: Props = $props();

  const r = new Reading(async () => must(await api.GET("/v0/backup-target")), () => onhide());
</script>

<Frame {r} reading="reading where the backups are kept" gone="The backup target is gone.">
  {#snippet children(t)}
    {@const line = copiesLine(t)}
    <p class="cap2" class:badc={line.need}>{line.statement}</p>
    {#if t.configured}
      <Row icon="backup" title={t.where ?? "The backup target"} note="every backup goes here first">
        {#snippet trail()}<span class="okm"><Icon name="check" size={14} />target</span>{/snippet}
      </Row>
      {#each t.places ?? [] as p, i (i)}
        {@const tag = placeTag(p)}
        <Row icon={p.local ? "server" : "net"} title={placeTitle(p)} note={p.where}>
          {#snippet trail()}<span class="okm" class:bad={tag.bad}><Icon name={tag.bad || tag.behind ? "warn" : "check"} size={14} />{tag.tag}</span>{/snippet}
        </Row>
      {/each}
    {/if}
  {/snippet}
</Frame>

<style>
  .cap2 {
    margin: 0 0 4px;
    font-size: var(--t-cap);
  }
  .okm.bad {
    color: var(--bad);
  }
</style>
