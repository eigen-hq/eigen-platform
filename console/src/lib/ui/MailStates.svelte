<script lang="ts">
  // The own mail server in plain words (E-342); with preview, a mail domain
  // before the switch: proven or not, what is missing, whose mail it would
  // misplace or bounce (E-340).
  import type { components } from "../api/schema";
  import { mailStates } from "../mailhealth";
  import Tile from "./Tile.svelte";
  let { server, preview = false }: { server: components["schemas"]["MailServer"]; preview?: boolean } = $props();
  const missing = $derived(server.records.filter((r) => !r.set && !r.unknown).length);
</script>

{#if preview}
  <p class="line"><Tile icon={server.proven ? "check" : "key"} tone={server.proven ? "ok" : "warn"} size={28} /><span>{server.proven ? `${server.domain} is proven yours: DNS answers with its DKIM key, so receivers trust mail from it.` : `Add the DKIM record below first. It proves ${server.domain} is yours and lets receivers trust mail from it.`}</span></p>
  <p class="line"><Tile icon="mail" tone={missing ? "warn" : "ok"} size={28} /><span>{missing ? `${missing} of ${server.records.length} records still missing. If ${server.domain} has an SPF record already, add the address to it instead of a second one. Set MX last: until then mail to ${server.domain} still goes to its current provider.` : "Every record answers: mail from and to the domain runs through the cell."}</span></p>
  {#if server.taken?.length}<p class="line"><Tile icon="alert" tone="warn" size={28} /><span>The cell would put the mail to {server.taken.join(", ")} into a mailbox that is not theirs. Give them another address or their own mailbox first.</span></p>{/if}
  {#if server.missing?.length}<p class="line"><Tile icon="users" tone="warn" size={28} /><span>No mailbox here yet for {server.missing.join(", ")}: once the cell takes {server.domain}, the mail it sends them bounces. Add their mailboxes first.</span></p>{/if}
{:else}
  {#each mailStates(server) as m (m.key)}
    <p class="line"><Tile icon={m.icon} tone={m.tone} size={28} /><span>{m.text}{#each m.links ?? [] as l, i (l.href)}{i ? ", " : " "}<a href={l.href} target="_blank" rel="noreferrer">{l.label}</a>{/each}</span></p>
  {/each}
{/if}

<style>
  .line {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    margin: 0;
    color: var(--color-text);
  }
  .line > span {
    padding-top: 3px;
  }
</style>
