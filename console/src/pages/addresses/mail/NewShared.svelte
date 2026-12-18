<script lang="ts">
  // A new address several people read and answer (E-573).
  import { api, must } from "../../../lib/api/client";
  import { Doing } from "../../../lib/doing.svelte";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import "../../../ds/page/sheet.css";

  let { domain, onchanged, onmade, onclose }: { domain: string; onchanged: () => unknown; onmade: (name: string) => void; onclose: () => void } = $props();
  const doing = new Doing(() => onchanged());
  let name = $state("");
  let description = $state("");
  async function make() {
    let made = "";
    const ok = await doing.act("new", async () => {
      made = must(await api.POST("/v0/shared-mailboxes", { body: { name: name.trim(), description: description.trim() } })).name;
      return "";
    });
    if (ok) onmade(made);
  }
</script>

<Sheet title="New shared mailbox" icon="mail" {onclose}>
  <p class="sh-p">An address several people read and answer, each with their own login. To share the mailbox of an account that exists, such as contact, open its mailbox instead: its mail moves along.</p>
  <form class="frm" onsubmit={(e) => (e.preventDefault(), make())}>
    <div class="two">
      <label>Address<input bind:value={name} required placeholder="contact" autocomplete="off" maxlength="64" /><small>@{domain}</small></label>
      <label>Called<input bind:value={description} required placeholder="Contact" autocomplete="off" maxlength="100" /></label>
    </div>
    <div class="acts"><button class="b p" disabled={!name.trim() || !description.trim() || doing.busy === "new"}>Make it</button></div>
  </form>
  {#if doing.tried.new}<Failure error={doing.tried.new.error} onretry={make} />{/if}
</Sheet>
