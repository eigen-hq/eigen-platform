<script lang="ts">
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import GuideHelp from "./GuideHelp.svelte";

  type Group = components["schemas"]["Group"];

  // teams are the groups a service may let in.
  let { admin, teams }: { admin: boolean; teams: Group[] } = $props();
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  // Single sign-on for outside services (E-270), read by admins and
  // auditors: who may sign in where. A new service's secret shows once;
  // an edit keeps it.
  type SSOClient = components["schemas"]["SSOClient"];
  let sso = $state<SSOClient[] | null>(null);
  let ssoFailed = $state("");
  let ssoNote = $state<{ text: string; bad?: boolean } | null>(null);
  let ssoMade = $state<SSOClient | null>(null);
  // The drawer's form; editing names the service it changes, "" a new one.
  let ssoForm = $state<{ editing: string; name: string; title: string; uris: string; groups: string[]; everyone: boolean } | null>(null);
  let ssoBusy = $state(false);
  let confirmSSO = $state("");
  async function loadSSO() {
    try {
      sso = must(await api.GET("/v0/sso-clients"));
      ssoFailed = "";
    } catch (e) {
      ssoFailed = msg(e);
    }
  }
  function editSSO(c?: SSOClient) {
    ssoNote = null;
    ssoForm = c
      ? { editing: c.name, name: c.name, title: c.title, uris: c.redirectUris.join("\n"), groups: [...c.groups], everyone: c.everyone }
      : { editing: "", name: "", title: "", uris: "", groups: [], everyone: false };
  }
  async function saveSSO(e: SubmitEvent) {
    e.preventDefault();
    if (!ssoForm || ssoBusy) return;
    const f = ssoForm;
    ssoBusy = true;
    ssoNote = null;
    const body = { title: f.title.trim() || undefined, redirectUris: f.uris.split(/\s+/).filter(Boolean), groups: f.everyone ? [] : f.groups, everyone: f.everyone };
    try {
      if (f.editing) {
        const c = must(await api.PUT("/v0/sso-clients/{name}", { params: { path: { name: f.editing } }, body }));
        ssoNote = { text: `${c.title} is saved; its client ID and secret stay.` };
      } else {
        ssoMade = must(await api.POST("/v0/sso-clients", { body: { ...body, name: f.name.trim() } }));
      }
      ssoForm = null;
      await loadSSO();
    } catch (err) {
      ssoNote = { text: msg(err), bad: true };
    } finally {
      ssoBusy = false;
    }
  }
  async function removeSSO(c: SSOClient) {
    if (ssoBusy) return;
    ssoBusy = true;
    ssoNote = null;
    try {
      must(await api.DELETE("/v0/sso-clients/{name}", { params: { path: { name: c.name } } }));
      ssoNote = { text: `${c.title} is removed: nobody signs in there with the cell any more.` };
      if (ssoMade?.name === c.name) ssoMade = null;
      await loadSSO();
    } catch (err) {
      ssoNote = { text: msg(err), bad: true };
    } finally {
      ssoBusy = false;
      confirmSSO = "";
    }
  }

  $effect(() => {
    loadSSO();
  });

  // The new service's credentials on screen, each copied on request.
  let copied = $state("");
  let copiedValue = $state("");
  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value);
      copiedValue = value;
      copied = "Copied";
    } catch {
      copied = "Copy failed";
    }
    setTimeout(() => (copied = ""), 1600);
  }
</script>

<section class="sec" aria-labelledby="h-sso">
  <div class="sec-head">
    <h2 id="h-sso">Single sign-on</h2>
    <span>outside services people sign in to with their cell account</span>
    <span class="end"><GuideHelp slug="sso" here="/organization" {admin} />{#if admin}<Button kind="outline" size="sm" onclick={() => editSSO()}>Add a service</Button>{/if}</span>
  </div>
  {#if ssoNote && !ssoForm}<p class="note" class:fail={ssoNote.bad} role="status">{ssoNote.text}</p>{/if}
  {#if ssoMade}
    {@const m = ssoMade}
    <div class="token" role="status">
      <p><strong>{m.title} can sign people in with the cell.</strong> Enter these in its single sign-on settings (OIDC). The secret is shown only now; to get a new one, remove the service and add it again.</p>
      {#each [{ label: "Issuer", value: m.issuer ?? "" }, { label: "Client ID", value: m.clientId }, { label: "Client secret", value: m.secret ?? "" }] as cr (cr.label)}
        <div class="copy">
          <span class="cred">{cr.label}</span>
          <code class="mono">{cr.value}</code>
          <Button kind="outline" size="sm" onclick={() => copy(cr.value)}>{copied && copiedValue === cr.value ? copied : "Copy"}</Button>
        </div>
      {/each}
      <div class="copy"><Button kind="plain" size="sm" onclick={() => (ssoMade = null)}>Done</Button></div>
    </div>
  {/if}
  {#if ssoFailed}<p class="fail" role="alert">{ssoFailed}</p>{/if}
  {#if sso}
    <ul class="list">
      {#each sso as c (c.name)}
        <li>
          <div class="person row">
            <Tile icon="external" size={30} />
            <span class="who"><strong>{c.title}</strong><small class="mono">{c.clientId}</small></span>
            <span class="in">
              {#if c.everyone}<Tag>Everyone</Tag>{:else}{#each c.groups as g (g)}<Tag>{g}</Tag>{:else}<Tag tone="warn">Nobody: its groups are gone</Tag>{/each}{/if}
            </span>
            <span class="acts">
              {#if admin && confirmSSO === c.name}
                <small>Remove {c.title}? Nobody signs in there with the cell after.</small>
                <Button kind="warn" size="sm" disabled={ssoBusy} onclick={() => removeSSO(c)}>Remove</Button>
                <Button kind="plain" size="sm" disabled={ssoBusy} onclick={() => (confirmSSO = "")}>Keep</Button>
              {:else if admin}
                <Button kind="plain" size="sm" onclick={() => editSSO(c)}>Edit</Button>
                <Button kind="plain" size="sm" onclick={() => (confirmSSO = c.name)}>Remove</Button>
              {/if}
            </span>
          </div>
        </li>
      {:else}
        <li class="empty">No outside service yet. Add one, such as a CRM or a chat, so people sign in there with their cell account and lose access when they are locked or removed.</li>
      {/each}
    </ul>
  {/if}
</section>

{#if ssoForm}
  {@const editing = ssoForm.editing}
  <Drawer title={editing ? `Edit ${ssoForm.title || editing}` : "Add a service"} subtitle={editing ? "Its client ID and secret stay." : "People sign in there with their cell account; the secret shows once, after you add it."} onclose={() => (ssoForm = null)}>
    <form class="form" onsubmit={saveSSO}>
      {#if ssoNote?.bad}<p class="fail" role="alert">{ssoNote.text}</p>{/if}
      {#if !editing}
        <label class="field">Name<input bind:value={ssoForm.name} placeholder="e.g. crm" pattern="[a-z]([a-z0-9\-]{'{0,38}'}[a-z0-9])?" required autocomplete="off" /><small>lowercase, digits, -; the client ID becomes cell-sso-{ssoForm.name || "name"}</small></label>
      {/if}
      <label class="field">Title<input bind:value={ssoForm.title} placeholder="e.g. CRM" autocomplete="off" /></label>
      <label class="field">Redirect addresses<textarea bind:value={ssoForm.uris} rows="3" required placeholder="https://crm.example.com/oidc/callback"></textarea><small>the callback the service names in its single sign-on settings, https, one per line</small></label>
      <fieldset>
        <legend>Who may sign in</legend>
        <label class="pick"><input type="checkbox" bind:checked={ssoForm.everyone} />Everyone with a cell account</label>
        {#if !ssoForm.everyone}
          {#each teams as g (g.name)}<label class="pick"><input type="checkbox" bind:group={ssoForm.groups} value={g.name} />{g.name}</label>{/each}
        {/if}
      </fieldset>
      <div class="buttons"><Button type="submit" disabled={ssoBusy || (!ssoForm.everyone && !ssoForm.groups.length)}>{editing ? "Save" : "Add"}</Button><Button kind="plain" onclick={() => (ssoForm = null)}>Cancel</Button></div>
    </form>
  </Drawer>
{/if}

<style>
  .note {
    margin: 0 0 12px;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-ok-tile);
    color: var(--color-ink);
  }
  .note.fail {
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
  .who {
    flex: 1;
    min-width: 0;
  }
  .who strong,
  .who small {
    display: block;
  }
  .who strong {
    font-weight: 500;
  }
  .who small {
    font-size: 12.5px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .person {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 12px 20px;
  }
  .in {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .in {
    flex: 0 1 auto;
    justify-content: flex-end;
  }
  .acts {
    flex: none;
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .acts small {
    margin-right: 8px;
    color: var(--color-warn-text);
  }
  .token {
    margin: 0 0 12px;
    padding: 14px 16px;
    border-radius: var(--radius-box);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
  }
  .token p {
    margin: 0;
    color: var(--color-text);
  }
  .token strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .copy {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: 10px;
  }
  .copy .cred {
    flex: 0 0 96px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .copy code {
    flex: 1 1 260px;
    min-width: 0;
    padding: 8px 12px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    border: 1px solid var(--color-hairline);
    font-size: 12.5px;
    overflow-wrap: anywhere;
    user-select: all;
  }
  .form {
    display: grid;
    gap: 16px;
  }
  .field small {
    color: var(--color-muted);
  }
  fieldset {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 16px;
    margin: 0;
    padding: 12px 14px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
  }
  legend {
    padding: 0 4px;
    font-size: 13px;
    color: var(--color-text);
  }
  .pick {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: 13.5px;
  }
  .buttons {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }
  @media (max-width: 860px) {
    .person {
      flex-wrap: wrap;
    }
    .in {
      justify-content: flex-start;
    }
    .acts {
      flex-basis: 100%;
      flex-wrap: wrap;
      margin-left: 30px;
    }
  }
  /* Phones: the name takes its own line, chips and actions go below it. */
  @media (max-width: 720px) {
    .person {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      align-items: start;
      gap: 8px 12px;
    }
    .person > :global(:first-child) {
      grid-column: 1;
      grid-row: 1;
    }
    .who {
      grid-column: 2;
      grid-row: 1;
      align-self: center;
    }
    .in,
    .acts {
      grid-column: 2;
      justify-content: flex-start;
      margin-left: 0;
    }
    .acts {
      grid-column: 1 / -1;
      flex-wrap: wrap;
      gap: 4px 2px;
      margin-left: -10px;
    }
    .acts small {
      flex-basis: 100%;
      margin: 0 0 4px 10px;
    }
    .acts :global(button),
    .acts :global(a) {
      min-height: 32px;
    }
    .buttons {
      flex-wrap: wrap;
    }
  }
</style>
