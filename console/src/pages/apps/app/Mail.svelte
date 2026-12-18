<script lang="ts">
  // The mail of an app: the one address it sends from, and people's own mailboxes in it.
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
</script>

{#if app.mail}
  {@const mail = app.mail}
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{mail.relay ? `Through ${mail.relay}, the mail server the cell sends through` : mail.sends ? "Through the cell's mail server; replies to it are refused, since nobody reads them" : app.owner ? "A personal app sends nothing as the company" : "A copy sends nothing"}</span>
      <span class="ap-z"><span class="zs {mail.sends ? 'ok' : 'none'}"><i></i>{mail.sends ? "Sends mail" : "Sends no mail"}</span></span>
    </div>
  </div>
  {#if mail.sends}
    <div class="ax-card"><Row icon="mail" title={mail.address} note="The one address it sends from">{#snippet trail()}<button class="lk" onclick={() => s.copy(mail.address)}>{s.copied === mail.address ? "Copied" : "Copy"}</button>{/snippet}</Row></div>
  {/if}
  <Tech cells={[["Server", "mail.cell-system.svc.cluster.local:2525, inside the cell"], ["User", mail.address], ["Password", `Secret cell-smtp in app-${app.name}`]]} />
{:else if s.needs.mail === true}
  <p class="ax-says">{app.without.find((w) => w.need === "mail")?.message ?? (s.waitFor("mail") || `${s.title} starts once the cell's mail server gives it one`)}</p>
{/if}
{#if app.mailboxes}
  <h3 class="ax-h">People's mail</h3>
  <div class="ax-card"><Row icon="user" title="Each person's own mailbox" note="{s.title} opens only the mailbox of the person signed in; no mail password to make or paste." /></div>
  <Tech cells={[["IMAP", `${app.mailboxes.host}:993, TLS`], ["SMTP", `${app.mailboxes.host}:465, TLS`], ["Sign-in", `OAUTHBEARER or XOAUTH2 with the person's token from ${s.title}'s own login`], ["Scope", "urn:ietf:params:oauth:scope:mail"]]} />
{:else if s.needs.mailboxes === true}
  <h3 class="ax-h">People's mail</h3>
  <p class="ax-says">{s.waitFor("mailboxes") || "Connecting to the cell's mail server"}</p>
{/if}
