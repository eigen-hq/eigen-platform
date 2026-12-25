<script lang="ts">
  // What else uses the cell's accounts: services outside that people sign
  // in to with theirs (E-270, OIDC), drawn as a line from who may to where,
  // and the scripts that sign in to the API. Locking or removing a person
  // ends their way in there too. A new service's secret shows once.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { AGENTS, initials, nameOf, ordered, type User } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import { hue } from "../../ds/viz/Wires.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import { moment } from "../../shell/moment.svelte";
  import { plural } from "../../lib/text";
  import type { TeamData } from "./data";
  import Secret from "./Secret.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { groupNames } from "../../lib/groupname";

  type Client = components["schemas"]["SSOClient"];
  let { d, admin, people, onscript, onchanged }: { d: TeamData; admin: boolean; people: User[]; /** Makes a script's account; absent while nobody here works with scripts. */ onscript?: () => void; onchanged: () => Promise<void> } = $props();

  const list = $derived(d.sso ?? []);
  const groups = $derived(ordered(d.groups));
  const scripts = $derived(d.users.filter((u) => u.machine && !u.groups.includes(AGENTS)));
  const inOf = (c: { everyone: boolean; groups: string[] }) => people.filter((u) => c.everyone || u.groups.some((g) => c.groups.includes(g)));
  const whom = (c: Client) => (c.everyone ? "Everyone" : c.groups.length ? groupNames(c.groups).join(", ") : "Nobody: its groups are gone");

  // The sheet: one service to look at or change, a new one, or the one just made with its secret.
  let form = $state<{ editing: string; name?: string; title: string; uris: string; groups: string[]; everyone: boolean } | null>(null);
  let made = $state<Client | null>(null);
  let busy = $state(false);
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let removing = $state(false);
  let said = $state("");
  // The short name follows the name people know until someone types their own.
  const short = $derived(form?.name ?? (form?.title ?? "").toLowerCase().normalize("NFKD").replace(/[^a-z0-9]+/g, "-").replace(/^[^a-z]+|-+$/g, "").slice(0, 40));

  const edit = (c?: Client) => {
    failed = null;
    removing = false;
    made = null;
    form = c ? { editing: c.name, name: c.name, title: c.title, uris: c.redirectUris.join("\n"), groups: [...c.groups], everyone: c.everyone } : { editing: "", title: "", uris: "", groups: [], everyone: false };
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
        said = `${c.title} is saved.`;
        form = null;
      } else {
        made = must(await api.POST("/v0/sso-clients", { body: { ...body, name: short } }));
        form = null;
        moment.show("happy");
      }
    });
  };
  const remove = (c: Client) =>
    run(async () => {
      must(await api.DELETE("/v0/sso-clients/{name}", { params: { path: { name: c.name } } }));
      said = `${c.title} is gone from here.`;
      form = null;
    });
</script>

{#snippet faces(us: User[], n = 3)}
  <span class="fs">{#each us.slice(0, n) as u (u.username)}<i class="fa" title={nameOf(u)} data-i={initials(nameOf(u))}></i>{/each}{#if us.length > n}<em data-i="+{us.length - n}"></em>{/if}{#if !us.length}<i class="fa no"><Icon name="x" size={12} /></i>{/if}</span>
{/snippet}

<Section icon="globe" title="Other services" statement={list.length ? `${list.length} more open with your accounts` : scripts.length ? `${plural(scripts.length, "script signs in by itself", "scripts sign in by themselves")}` : "Nothing else uses your accounts"}>
  {#snippet link()}{#if admin}<button class="lk" onclick={() => edit()}>Add one ›</button>{/if}{/snippet}
  {#if said}<Notice>{said}</Notice>{/if}
  {#if list.length || scripts.length || onscript}
    <ul>
      {#each list as c (c.name)}
        <li>
          <button type="button" onclick={() => edit(c)} aria-label="{c.title}: {whom(c)}. {admin ? 'Change' : 'Look'}">
            {@render faces(inOf(c))}<Thread state="rest" color={inOf(c).length ? hue(0.5) : undefined} /><AppIcon title={c.title} mark={mark([c.name])} size={40} /><span class="nm"><b>{c.title}</b>{" "}<small>{whom(c)}</small></span>
          </button>
        </li>
      {/each}
      {#each scripts as u (u.username)}
        <li>
          <a href={itemPath("/team", u.username)} aria-label="{nameOf(u)} Script that signs in"><span class="fs"><i class="ic"><Icon name="tools" size={16} /></i></span><Thread state="rest" color={u.active ? hue(0.5) : undefined} /><i class="ic"><Icon name="key" size={18} /></i><span class="nm"><b>{nameOf(u)}</b>{" "}<small>Script</small></span></a>
        </li>
      {/each}
    </ul>
    {#if onscript}<p class="more"><button class="lk" onclick={onscript}>New account for a script ›</button></p>{/if}
  {:else}
    <button type="button" class="none" disabled={!admin} onclick={() => edit()}>{@render faces(people)}<Thread state="rest" dashed /><i class="ic no"><Icon name="plus" size={18} /></i></button>
  {/if}
</Section>

{#if form || made}
  <Sheet title={made ? made.title : form?.editing ? form.title || form.editing : "Add a service"} icon="globe" onclose={() => ((form = null), (made = null))}>
    {#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
    {#if made}
      <div class="pic">{@render faces(inOf(made), 5)}<Thread /><AppIcon title={made.title} mark={mark([made.name])} size={56} /></div>
      <p class="says">Enter these three in {made.title}, under single sign-on (OIDC).</p>
      <Secret label="Issuer" value={made.issuer ?? ""} />
      <Secret label="Client ID" value={made.clientId} />
      <Secret label="Client secret" value={made.secret ?? ""} note="Shown only now." />
    {:else if form && admin}
      <div class="pic">{@render faces(inOf(form), 5)}<Thread state={inOf(form).length ? "works" : "rest"} /><AppIcon title={form.title || "?"} mark={mark([short])} size={56} /></div>
      <form class="f" onsubmit={save}>
        <label>Name people know<input bind:value={form.title} required={!form.editing} autocomplete="off" placeholder="CRM" /></label>
        <label>Where it sends people back<textarea bind:value={form.uris} rows="2" required placeholder="https://crm.example.com/oidc/callback"></textarea><small>Its settings call this the callback address.</small></label>
        <span class="cap2">Who may sign in there</span>
        <div class="chips" role="group" aria-label="Who may sign in">
          <button type="button" class:on={form.everyone} aria-pressed={form.everyone} onclick={() => (form!.everyone = !form!.everyone)}>Everyone</button>
          {#each groups as g (g.name)}
            {@const on = !form.everyone && form.groups.includes(g.name)}
            <button type="button" class:on aria-pressed={on} onclick={() => ((form!.everyone = false), (form!.groups = on ? form!.groups.filter((x) => x !== g.name) : [...form!.groups, g.name]))}>{g.title}</button>
          {/each}
        </div>
        {#if !form.editing}
          <details><summary>Technical</summary><label>Short name<input bind:value={() => short, (v) => (form!.name = v)} required pattern={"[a-z]([a-z0-9\\-]{0,38}[a-z0-9])?"} autocomplete="off" spellcheck="false" /><small>Client ID: cell-sso-{short || "name"}</small></label></details>
        {/if}
        <span class="acts">
          <button class="b p" disabled={busy || (!form.everyone && !form.groups.length) || !short}>{form.editing ? "Save" : "Add"}</button>
          {#if form.editing}
            {#if removing}
              <button type="button" class="b bad" disabled={busy} onclick={() => remove(list.find((c) => c.name === form!.editing)!)}>Remove it for good</button><small>Nobody signs in there with the cell any more.</small>
            {:else}<button type="button" class="b q" onclick={() => (removing = true)}>Remove</button>{/if}
          {/if}
        </span>
      </form>
      {#if form.editing}{@const c = list.find((x) => x.name === form!.editing)}{#if c}<Tech cells={[["Client ID", c.clientId], ["Issuer", c.issuer ?? ""]]} />{/if}{/if}
    {:else if form}
      {@const c = list.find((x) => x.name === form!.editing)}
      {#if c}
        <div class="pic">{@render faces(inOf(c), 6)}<span class="wr"></span><AppIcon title={c.title} mark={mark([c.name])} size={56} /></div>
        <p class="says">{whom(c)}</p>
        <Tech cells={[["Client ID", c.clientId], ["Issuer", c.issuer ?? ""], ["Sends back to", c.redirectUris.join(", ")]]} />
      {/if}
    {/if}
  </Sheet>
{/if}

<style>
  .says {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    text-align: center;
  }
  ul {
    display: grid;
    gap: 6px;
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  li > *,
  .none {
    display: grid;
    grid-template-columns: 92px minmax(24px, 1fr) 40px minmax(0, 1.4fr);
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 10px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
  }
  .none {
    margin-top: var(--s4);
  }
  li > :hover,
  li > :focus-visible,
  .none:hover:not(:disabled) {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .fs {
    display: flex;
    align-items: center;
    justify-content: flex-end;
  }
  .fs em {
    margin-left: 4px;
    font-style: normal;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .fa,
  .ic {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    flex: none;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
    font-style: normal;
    font-size: var(--t-mark);
    font-weight: 600;
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .ic {
    width: 40px;
    height: 40px;
  }
  .fs .ic {
    width: 32px;
    height: 32px;
  }
  .no {
    color: var(--mute);
  }
  .fa + .fa {
    margin-left: -5px;
  }
  .nm {
    min-width: 0;
  }
  .nm b,
  .nm small {
    display: block;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nm b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .more {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
  }
  .pic {
    display: grid;
    grid-template-columns: auto 64px auto;
    align-items: center;
    justify-content: center;
    gap: 12px;
    margin: var(--s3) 0 var(--s5);
  }
  .pic .fa {
    width: 40px;
    height: 40px;
    font-size: var(--t-cap);
    box-shadow: 0 0 0 2px var(--surface);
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
  .f small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  summary {
    font-size: var(--t-sm);
    color: var(--mute);
    cursor: pointer;
  }
  details label {
    margin-top: 8px;
  }
  input,
  textarea {
    padding: 8px 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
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
    height: 32px;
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
    flex-wrap: wrap;
    gap: 6px;
    align-items: center;
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
  }
</style>
