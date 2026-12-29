<script lang="ts">
  // The voice that is set, heard on the spot (E-1732).
  import { api, must } from "../../lib/api/client";
  import { reader, type Reading } from "../../lib/readaloud";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let text = $state("");
  let reading = $state<Reading>({ playing: false, fetching: false, held: false, failed: "" });
  let why = $state<unknown>(null);
  const read = reader(
    async (t, signal) => {
      why = null;
      try {
        return must(await api.POST("/v0/speech", { body: { text: t }, parseAs: "blob", signal }));
      } catch (e) {
        why = e;
        throw e;
      }
    },
    (r) => (reading = r),
  );
  $effect(() => read.hush);
</script>

<div class="try">
  <label for="try-voice">Try it</label>
  <div class="ask">
    <input id="try-voice" bind:value={text} placeholder="Good morning. All backups are done." maxlength="300" autocomplete="off" onkeydown={(e) => e.key === "Enter" && (e.preventDefault(), text.trim() && void read.toggle(text))} />
    <button type="button" class="b" disabled={reading.fetching || !text.trim()} onclick={() => read.toggle(text)}><Icon name={reading.playing ? "x" : "aloud"} size={16} />{reading.fetching ? "One moment …" : reading.playing ? "Stop" : "Listen"}</button>
  </div>
  {#if reading.failed}<Failure error={why ?? reading.failed} doing="reading it aloud" onretry={() => void read.toggle(text)} />{/if}
</div>

<style>
  .try {
    display: grid;
    gap: 8px;
    margin-top: var(--s4);
    padding-top: var(--s4);
    border-top: 1px solid var(--edge);
  }
  .ask {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 8px;
  }
</style>
