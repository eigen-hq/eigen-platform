<script lang="ts">
  // An admin lets packages known as malicious run (E-463): their reason, and
  // what they take on, before the button. Only the finds shown go along, so
  // one found since then is not part of the decision.
  import { findName, type Find } from "../lib/malware";
  import { andList } from "../lib/deploy";
  import Button from "../lib/ui/Button.svelte";

  let { finds, verb, busy, onaccept }: { finds: Find[]; verb: string; busy: boolean; onaccept: (body: { reason: string; accepts: string[] }) => void } = $props();
  let open = $state(false);
  let reason = $state("");
  const id = $props.id();
  function send(e: SubmitEvent) {
    e.preventDefault();
    if (reason.trim()) onaccept({ reason: reason.trim(), accepts: finds.map((f) => f.key) });
  }
</script>

{#if !open}
  <Button kind="outline" size="sm" disabled={busy} onclick={() => (open = true)}>It is a false alarm</Button>
{:else}
  <form onsubmit={send}>
    <label for="{id}-why">Why is {finds.length === 1 ? findName(finds[0]!) : `each of ${andList(finds.map(findName))}`} safe?</label>
    <!-- svelte-ignore a11y_autofocus -->
    <textarea id="{id}-why" bind:value={reason} rows="2" maxlength="900" required autofocus placeholder="For example: our own package of the same name, from our own registry."></textarea>
    <p>If you are wrong, it runs in the cell with all the app can read. Your name and this reason stay in the record. Agents and assistants cannot decide this.</p>
    <div class="act">
      <Button kind="warn" size="sm" type="submit" disabled={busy || !reason.trim()}>{verb}</Button>
      <Button kind="plain" size="sm" disabled={busy} onclick={() => (open = false)}>Cancel</Button>
    </div>
  </form>
{/if}

<style>
  form {
    display: grid;
    gap: 8px;
    width: 100%;
  }
  label {
    font-size: 13.5px;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  textarea {
    width: 100%;
    padding: 9px 12px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    font-size: 13.5px;
    resize: vertical;
  }
  textarea:focus {
    outline: 2px solid var(--color-agent);
    outline-offset: -1px;
  }
  p {
    margin: 0;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
