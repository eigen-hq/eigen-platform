<script lang="ts">
  // Somebody noticed that people's data may have got out (E-1263): one field,
  // their own words, and a thank you. No blame, no form.
  import { api, must } from "../../lib/api/client";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { moment } from "../../shell/moment.svelte";

  let { oncase }: { /** Goes to the case, for who may see it. */ oncase?: (id: string) => void } = $props();
  let what = $state("");
  let busy = $state(false);
  let told = $state(false);
  let failed = $state<unknown>(null);
  const id = $props.id();

  async function send(e?: SubmitEvent) {
    e?.preventDefault();
    if (!what.trim() || busy) return;
    busy = true;
    failed = null;
    try {
      const r = must(await api.POST("/v0/breaches", { body: { what } }));
      if (oncase) return oncase(r.id);
      told = true;
      what = "";
      moment.show("happy");
    } catch (x) {
      failed = x;
    } finally {
      busy = false;
    }
  }
</script>

{#if told}
  <Notice>Thank you for saying so right away, that helps most. Your admins know now and take it from here.</Notice>
{:else}
  <form onsubmit={send}>
    <label for="{id}w">What happened</label>
    <textarea id="{id}w" bind:value={what} rows="3" maxlength="2000" placeholder="I sent the wage list to the wrong address."></textarea>
    <div><button class="b p" disabled={busy || !what.trim()}>{busy ? "One moment …" : "Tell the admins"}</button></div>
  </form>
  {#if failed}<Failure error={failed} doing="passing it on" onretry={() => send()} />{/if}
{/if}

<style>
  form {
    display: grid;
    gap: 6px;
    max-width: 560px;
    margin-top: var(--s4);
  }
  label {
    font-size: var(--t-sm);
    color: var(--t2);
  }
  textarea {
    font: inherit;
    color: var(--ink);
    background: var(--bg-page);
    border: 1px solid var(--edge);
    border-radius: var(--r-md);
    padding: 9px 12px;
    margin-bottom: 6px;
    resize: vertical;
    min-width: 0;
  }
</style>
