<script lang="ts">
  // What a step of the task read (E-126), inside a card of the answer: the
  // evidence components of views/AnswerBlocks, without a frame of their own.
  import { api, must } from "../../../lib/api/client";
  import AnswerBlocks from "../../../views/AnswerBlocks.svelte";
  import Frame from "./Frame.svelte";
  import { Reading, type Props } from "./read.svelte";

  let { task, b, onhide, onstep, onabout }: Props = $props();

  // The apps' titles and logos, as the components name them.
  const r = new Reading(async () => new Map(must(await api.GET("/v0/apps")).map((a) => [a.name, a])), () => onhide());
</script>

<Frame {r} doing="what the agent read" gone="What the agent read is gone.">
  {#snippet children(byName)}
    <AnswerBlocks {task} blocks={[b]} title={(app) => byName.get(app)?.title || app} {byName} {onstep} onask={onabout} flat />
  {/snippet}
</Frame>
