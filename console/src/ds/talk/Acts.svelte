<script lang="ts">
  // What one does with an answer (E-740): copy it, hear it. Small and in one
  // line, so the words above stay the answer.
  import { api, must } from "../../lib/api/client";
  import { plain } from "../../lib/prose";
  import { reader, type Reading } from "../../lib/readaloud";
  import Notice from "../../lib/ui/Notice.svelte";
  import Icon from "../Icon.svelte";

  let { text, aloud = false }: { /** The answer's words. */ text: string; /** The person may have it read out (E-210). */ aloud?: boolean } = $props();

  let copied = $state(false);
  let failed = $state("");
  async function copy() {
    failed = "";
    try {
      await navigator.clipboard.writeText(plain(text));
      copied = true;
      setTimeout(() => (copied = false), 1600);
    } catch {
      failed = "Your browser does not let me copy. Select the text instead.";
    }
  }

  // Read aloud (E-210): the voice in the cell reads the answer.
  let reading = $state<Reading>({ playing: false, fetching: false, held: false, failed: "" });
  const read = reader(
    async (t, signal) => must(await api.POST("/v0/speech", { body: { text: t.slice(0, 5000) }, parseAs: "blob", signal })),
    (r) => (reading = r),
  );
  $effect(() => read.hush);
  const hear = $derived(reading.fetching ? "Getting the voice" : reading.playing ? "Stop reading" : "Read aloud");
</script>

<span class="acts" role="group" aria-label="This answer">
  <button type="button" aria-label={copied ? "Copied" : "Copy"} title={copied ? "Copied" : "Copy"} onclick={copy}><Icon name={copied ? "check" : "copy"} size={15} /></button>
  {#if aloud}<button type="button" class:on={reading.playing} class:wait={reading.fetching} aria-label={hear} title={hear} disabled={reading.fetching} onclick={() => read.toggle(plain(text))}><Icon name={reading.playing ? "x" : "aloud"} size={15} /></button>{/if}
</span>
{#if failed || reading.failed}<div class="why"><Notice kind="note">{failed || reading.failed}</Notice></div>{/if}

<style>
  .acts {
    display: inline-flex;
    gap: 2px;
    margin-left: -7px;
  }
  button {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: transparent;
    color: var(--mute);
    cursor: pointer;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  button:hover,
  button.on {
    background: var(--tint2);
    color: var(--ink);
  }
  button.wait {
    animation: tkd 1s ease-in-out infinite;
  }
  .why {
    flex-basis: 100%;
  }
</style>
