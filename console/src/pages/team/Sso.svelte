<script lang="ts">
  // Services outside the cell that people sign in to with their cell
  // account (E-270, OIDC): who may sign in where. Locking or removing a
  // person ends their way in there too. A new service's secret shows once.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { ordered } from "../../lib/team";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import type { TeamData } from "./data";
  import Secret from "./Secret.svelte";

  type Client = components["schemas"]["SSOClient"];
  let { d, admin, onchanged }: { d: TeamData; admin: boolean; onchanged: () => Promise<void> } = $props();

  const list = $derived(d.sso ?? []);
  const groups = $derived(ordered(d.groups));
  const whom = (c: Client) => (c.everyone ? "everyone with an account" : c.groups.length ? c.groups.join(", ") : "nobody: its groups are gone");

  // The sheet: one service to look at or change, a new one, or the one just made with its secret.
  let form = $state<{ editing: string; name: string; title: string; uris: string; groups: string[]; everyone: boolean } | null>(null);
  let made = $state<Client | null>(null);
  let busy = $state(false);
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let removing = $state(false);
  let said = $state("");

  const edit = (c?: Client) => {
    failed = null;
    removing = false;
    made = null;
    form = c ? { editing: c.name, name: c.name, title: c.title, uris: c.redirectUris.join("\n"), groups: [...c.groups], everyone: c.everyone } : { editing: "", name: "", title: "", uris: "", groups: [], everyone: false };
  };
  async function run(work: () => Promise<void>) {
    busy = true;
    failed = null;
    try {
      await work();
      await onchanged();
    } catch (e) {
      failed = { error: e, again: () => run(work) };
    } finally {
      busy = false;
    }
  }
  const save = (e: SubmitEvent) => {
    e.preventDefault();
    const f = form!;
    const body = { title: f.title.trim() || undefined, redirectUris: f.uris.split(/\s+/).filter(Boolean), groups: f.everyone ? [] : f.groups, everyone: f.everyone };
    return run(async () => {
      if (f.editing) {
        const c = must(await api.PUT("/v0/sso-clients/{name}", { params: { path: { name: f.editing } }, body }));
        said = `${c.title} is saved; its client ID and secret stay.`;
        form = null;
      } else {
        made = must(await api.POST("/v0/sso-clients", { body: { ...body, name: f.name.trim() } }));
        form = null;
      }
    });
  };
  const remove = (c: Client) =>
    run(async () => {
      must(await api.DELETE("/v0/sso-clients/{name}", { params: { path: { name: c.name } } }));
      said = `${c.title} is removed: nobody signs in there with the cell any more.`;
      form = null;
    });
</script>

<Section icon="globe" title="Other services" statement={list.length ? `${plural(list.length, "service")} sign in with your accounts` : "No other service yet"} caption="A CRM or a chat outside the cell can let people in with their cell account. Whoever is locked or removed is out there too.">
  {#snippet link()}{#if admin}<button class="lk" onclick={() => edit()}>Add one ›</button>{/if}{/snippet}
  {#if said}<p class="said" role="status"><Icon name="check" size={14} />{said}</p>{/if}
  {#each list as c (c.name)}
    <Row icon="globe" title={c.title} note="for {whom(c)}">
      {#snippet trail()}<button class="lk" onclick={() => edit(c)}>{admin ? "Change ›" : "Look ›"}</button>{/snippet}
    </Row>
  {/each}
</Section>

{#if form || made}
  <Sheet title={made ? made.title : form?.editing ? form.title || form.editing : "Add a service"} icon="globe" onclose={() => ((form = null), (made = null))}>
    {#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
    {#if made}
      <p class="says">{made.title} can sign people in with the cell now. Enter these in its single sign-on settings (OIDC). The secret shows only now; for a new one, remove the service and add it again.</p>
      <Secret label="Issuer" value={made.issuer ?? ""} />
      <Secret label="Client ID" value={made.clientId} />
      <Secret label="Client secret" value={made.secret ?? ""} />
    {:else if form && admin}
      <form class="f" onsubmit={save}>
        {#if !form.editing}<label>Short name<input bind:value={form.name} required pattern={"[a-z]([a-z0-9\\-]{0,38}[a-z0-9])?"} autocomplete="off" spellcheck="false" placeholder="crm" /><small>small letters, digits and -; the client ID becomes cell-sso-{form.name || "name"}</small></label>{/if}
        <label>Name people know<input bind:value={form.title} autocomplete="off" placeholder="CRM" /></label>
        <label>Where it sends people back<textarea bind:value={form.uris} rows="2" required placeholder="https://crm.example.com/oidc/callback"></textarea><small>the callback address its single sign-on settings name, https, one per line</small></label>
        <span class="cap2">Who may sign in there</span>
        <div class="chips" role="group" aria-label="Who may sign in">
          <button type="button" class:on={form.everyone} aria-pressed={form.everyone} onclick={() => (form!.everyone = !form!.everyone)}>Everyone</button>
          {#if !form.everyone}
            {#each groups as g (g.name)}
              {@const on = form.groups.includes(g.name)}
              <button type="button" class:on aria-pressed={on} onclick={() => (form!.groups = on ? form!.groups.filter((x) => x !== g.name) : [...form!.groups, g.name])}>{g.name}</button>
            {/each}
          {/if}
        </div>
        <span class="acts">
          <button class="b p" disabled={busy || (!form.everyone && !form.groups.length)}>{form.editing ? "Save" : "Add"}</button>
          {#if form.editing}
            {#if removing}
              <button type="button" class="b" disabled={busy} onclick={() => remove(list.find((c) => c.name === form!.editing)!)}>Remove it for good</button>
            {:else}<button type="button" class="b q" onclick={() => (removing = true)}>Remove</button>{/if}
          {/if}
        </span>
      </form>
    {:else if form}
      {@const c = list.find((x) => x.name === form!.editing)}
      {#if c}
        <p class="says">People sign in to {c.title} with their cell account: {whom(c)}.</p>
        <Tech cells={[["Client ID", c.clientId], ["Issuer", c.issuer ?? ""], ["Sends back to", c.redirectUris.join(", ")]]} />
      {/if}
    {/if}
  </Sheet>
{/if}

<style>
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 8px;
    font-size: var(--t-sm);
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .f {
    display: grid;
    gap: 12px;
  }
  label {
    display: grid;
    gap: 4px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  label small {
    font-size: var(--t-cap);
  }
  input,
  textarea {
    padding: 8px 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips button {
    height: 30px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    cursor: pointer;
  }
  .chips .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .acts {
    display: flex;
    gap: 6px;
    align-items: center;
  }
</style>
