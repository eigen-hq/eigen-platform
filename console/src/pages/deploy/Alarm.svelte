<script lang="ts">
  // An admin lets packages known as malicious run (E-463): their reason, and
  // what they take on, before the button. Only the finds shown go along, so
  // one found since then is not part of the decision.
  import { findName, type Find } from "../../lib/malware";
  import { andList } from "../../lib/deploy";

  let { finds, verb, busy, onaccept, oncancel }: { finds: Find[]; verb: string; busy: boolean; onaccept: (body: { reason: string; accepts: string[] }) => void; oncancel: () => void } = $props();
  let reason = $state("");
  const id = $props.id();
  function send(e: SubmitEvent) {
    e.preventDefault();
    if (reason.trim()) onaccept({ reason: reason.trim(), accepts: finds.map((f) => f.key) });
  }
</script>

<form class="alarm" onsubmit={send}>
  <label for="{id}-why">Why is {finds.length === 1 ? findName(finds[0]!) : `each of ${andList(finds.map(findName))}`} safe?</label>
  <!-- svelte-ignore a11y_autofocus -->
  <textarea id="{id}-why" bind:value={reason} rows="2" maxlength="900" required autofocus placeholder="For example: our own package of the same name, from our own registry."></textarea>
  <p>If you are wrong, it runs in the cell with all the app can read. Your name and this reason stay in the record. Agents and assistants cannot decide this.</p>
  <div class="act">
    <button class="b p warn" type="submit" disabled={busy || !reason.trim()}>{verb}</button>
    <button class="b" type="button" disabled={busy} onclick={oncancel}>Cancel</button>
  </div>
</form>

<style>
  .alarm {
    display: grid;
    gap: 8px;
    margin-top: var(--s3);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  label {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  textarea {
    width: 100%;
    padding: 10px 12px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--surface);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--edge);
    font: inherit;
    font-size: var(--t-sm);
    resize: vertical;
    outline: 0;
  }
  textarea:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  p {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.4;
  }
  .act {
    display: flex;
    gap: 6px;
  }
  .b.warn {
    background: var(--bad);
    color: #fff;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
