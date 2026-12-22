<script lang="ts">
  // Sending through another server: its login, checked before anything changes.
  import type { components } from "../../../lib/api/schema";
  import Sheet from "../../../ds/Sheet.svelte";
  import RelayForm from "./RelayForm.svelte";

  let { mail, onchanged, ondone, onclose }: { mail: components["schemas"]["Mail"]; onchanged: () => unknown; ondone: (said: string) => void; onclose: () => void } = $props();
</script>

<Sheet title="Send through another server" icon="out" {onclose}>
  <p class="sh-p">I try the login first. Only then does anything change.</p>
  <RelayForm {mail} ondone={() => (onchanged(), ondone("Mail goes out through it now."))} />
  {#if mail.ownServer}<p class="sh-p">The mailboxes stay as they are.</p>{/if}
</Sheet>
