<script lang="ts">
  // What waits for the person while the setup has the screen (E-680): a
  // colleague's request, an agent's question, a warning. One calm line over
  // every scene; the setup stays where it is and is there again on Start.
  import { api } from "../../lib/api/client";
  import Notice from "../../lib/ui/Notice.svelte";
  import { waitLine } from "../../lib/waits";
  import { inbox, whole } from "../../shell/inbox.svelte";

  let { first, onall }: { /** What a person is called. */ first: (username: string) => string; /** Shows the cell itself, with everything that waits. */ onall: () => void } = $props();
  const line = $derived(waitLine(inbox.items, first));
  const only = $derived(inbox.items.length === 1 ? inbox.items[0] : undefined);
  // What is wrong with the cell, once it outlasted its grace: an app that is still being set up is not.
  let wrong = $state("");
  $effect(() => {
    const read = () => api.GET("/v0/health").then((r) => (wrong = r.data?.state === "degraded" ? r.data.says : ""), () => {});
    void read();
    const t = setInterval(() => document.hidden || read(), 30_000);
    return () => clearInterval(t);
  });
</script>

{#if line || wrong}
  <div class="waits">
    {#if line}<Notice kind="care">{line.says} {#if only}<a class="lk" href={whole(only)}>{line.yes}</a>{:else}<button type="button" class="lk" onclick={onall}>{line.yes}</button>{/if}</Notice>{/if}
    {#if wrong}<Notice kind="care">{wrong} <button type="button" class="lk" onclick={onall}>Look at it</button></Notice>{/if}
  </div>
{/if}

<style>
  .waits {
    margin-bottom: var(--s5);
  }
</style>
