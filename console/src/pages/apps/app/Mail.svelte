<script lang="ts">
  // The mail of an app: the one address it sends from, and people's own mailboxes in it.
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
</script>

{#if app.mail}
  {@const mail = app.mail}
  <div class="env" class:off={!mail.sends}>
    <AppIcon title={s.title} mark={s.mark} size={40} />
    <i class="ln" aria-hidden="true"></i>
    <span class="let"><Icon name="mail" size={20} /><span>{#if mail.sends}<b>{mail.address}</b><small>{mail.relay ? `through ${mail.relay}` : "replies are refused: nobody reads them"}</small>{:else}<b>Sends no mail</b><small>{app.owner ? "a personal app never writes as the company" : "a copy never writes to anybody"}</small>{/if}</span></span>
    {#if mail.sends}<button class="lk" onclick={() => s.copy(mail.address)}>{s.copied === mail.address ? "Copied" : "Copy"}</button>{/if}
  </div>
  <Tech cells={[["Server", "mail.cell-system.svc.cluster.local:2525, inside the cell"], ["User", mail.address], ["Password", `Secret cell-smtp in app-${app.name}`]]} />
{:else if s.needs.mail === true}
  <p class="ax-says">{app.without.find((w) => w.need === "mail")?.message ?? (s.waitFor("mail") || `${s.title} starts once the cell's mail server gives it one`)}</p>
{/if}
{#if app.mailboxes}
  <h3 class="ax-h">People's mail</h3>
  <div class="ax-card"><Row icon="user" title="Each person's own mailbox" note="Opens by itself with their sign-in, for nobody else" /></div>
  <Tech cells={[["IMAP", `${app.mailboxes.host}:993, TLS`], ["SMTP", `${app.mailboxes.host}:465, TLS`], ["Sign-in", `OAUTHBEARER or XOAUTH2 with the person's token from ${s.title}'s own login`], ["Scope", "urn:ietf:params:oauth:scope:mail"]]} />
{:else if s.needs.mailboxes === true}
  <h3 class="ax-h">People's mail</h3>
  <p class="ax-says">{s.waitFor("mailboxes") || "Connecting to the cell's mail server"}</p>
{/if}

<style>
  /* The app, and the one address its mail leaves from. */
  .env {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .ln {
    flex: 1 1 24px;
    min-width: 16px;
    border-top: 2px solid var(--ink);
    transform-origin: 0 50%;
    animation: growx 0.4s var(--ease) both;
  }
  .off .ln {
    border-top: 2px dashed var(--hl3);
  }
  .let {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .let > span {
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .let > :global(svg) {
    flex: none;
  }
  .let small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .off .let {
    color: var(--mute);
  }
</style>
