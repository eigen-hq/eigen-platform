<script lang="ts">
  // Someone new (E-552): their name, their mail address and their groups;
  // the platform makes the account and sends the link to set a password.
  // What the groups open shows before anything is sent.
  import { api, must } from "../../lib/api/client";
  import { logoKeys, mark } from "../../lib/logos";
  import { prefs } from "../../lib/prefs.svelte";
  import { appsOf, ordered, type User } from "../../lib/team";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { TeamData } from "./data";
  import Secret from "./Secret.svelte";

  let { d, onchanged }: { d: TeamData; onchanged: () => Promise<void> } = $props();

  let name = $state("");
  let email = $state("");
  let login = $state<string>();
  let picked = $state<string[]>([]);
  let machine = $state(false);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let done = $state<{ said: string; secret?: { label: string; value: string; note: string } } | null>(null);

  // The sign-in name follows the first name until someone types their own.
  const suggested = $derived(
    (name.trim().split(/\s+/)[0] ?? "")
      .toLowerCase()
      .normalize("NFKD")
      .replace(/[^a-z0-9._-]/g, ""),
  );
  const username = $derived(login ?? suggested);
  const taken = $derived(d.users.some((u) => u.username === username));
  const groups = $derived(ordered(d.groups));
  const gets = $derived(appsOf({ username, name, groups: picked, active: true } as User, d.apps, d.groups));
  const first = $derived(name.trim().split(/\s+/)[0] || "They");
  const day = (iso?: string) => (iso ? new Date(iso).toLocaleDateString("en", { month: "long", day: "numeric" }) : "");

  async function send(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    busy = true;
    failed = null;
    try {
      const u = must(await api.POST("/v0/users", { body: { username, name: name.trim(), email: machine ? undefined : email.trim() || undefined, groups: picked, machine: machine || undefined } }));
      if (machine) {
        const t = must(await api.POST("/v0/users/{name}/tokens", { params: { path: { name: u.username } } }));
        done = { said: `${u.name} is there.`, secret: { label: `App password for ${u.name}`, value: t.token, note: "Shown only now. The script signs in to the API with it." } };
      } else {
        const inv = must(await api.POST("/v0/users/{name}/invite", { params: { path: { name: u.username } } }));
        done = inv.mailed
          ? { said: `${first} is invited. The mail is on its way to ${u.email}; the link works until ${day(inv.expires)}. ${first} sets a password${d.policy?.secondFactorRequired ? " and a second factor" : ""} with it.` }
          : {
              said: `${first} is there. No mail went out${u.email ? "" : ", as there is no address"}: hand over the one-time password below.`,
              secret: { label: `One-time password for ${first}`, value: inv.password ?? "", note: `With the address ${inv.link ?? ""}. ${first} sets their own password with it, once.` },
            };
      }
      await onchanged();
    } catch (err) {
      failed = err;
    } finally {
      busy = false;
    }
  }
  function again() {
    done = null;
    name = email = "";
    login = undefined;
    picked = [];
    machine = false;
  }
</script>

{#if done}
  <p class="said" role="status"><Icon name="check" size={14} />{done.said}</p>
  {#if done.secret}<Secret {...done.secret} />{/if}
  <p class="more"><button class="lk" onclick={again}>Invite someone else</button></p>
{:else}
  <form onsubmit={send}>
    {#if failed}<Failure error={failed} />{/if}
    <label>Name<input bind:value={name} required autocomplete="off" placeholder="First and last name" /></label>
    {#if !machine}<label>Mail address<input type="email" bind:value={email} autocomplete="off" placeholder="where the link goes; empty: you hand it over" /></label>{/if}
    <label>Sign-in name<input bind:value={() => username, (v) => (login = v)} required pattern={"[a-z0-9][a-z0-9._\\-]{1,62}"} autocomplete="off" spellcheck="false" />{#if taken}<small class="bad">Someone has this one already: pick another.</small>{/if}</label>
    {#if groups.length}
      <fieldset>
        <legend>Groups</legend>
        <div class="chips">
          {#each groups as g (g.name)}
            {@const on = picked.includes(g.name)}
            <button type="button" class:on aria-pressed={on} onclick={() => (picked = on ? picked.filter((x) => x !== g.name) : [...picked, g.name])}>{#if on}<Icon name="check" size={12} />{/if}{g.name}</button>
          {/each}
        </div>
      </fieldset>
    {/if}
    {#if prefs.tech}<label class="pick"><input type="checkbox" bind:checked={machine} />A script's account: it signs in to the API with an app password</label>{/if}
    <span class="cap2">{machine ? "Gets" : `${first} gets`} {plural(gets.length, "app")}</span>
    <div class="pchips">{#each gets as a (a.name)}<span><AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={24} />{a.title || a.name}</span>{:else}<span class="none">none yet: pick a group</span>{/each}</div>
    <div class="acts"><button class="b p" disabled={busy || !name.trim() || !username || taken}>{busy ? "Inviting …" : machine ? "Make the account" : "Invite"}</button></div>
  </form>
{/if}

<style>
  form {
    display: grid;
    gap: 12px;
    font-size: var(--t-sm);
  }
  label,
  fieldset {
    display: grid;
    gap: 4px;
    color: var(--mute);
  }
  fieldset {
    border: 0;
    padding: 0;
    margin: 0;
  }
  legend {
    padding: 0 0 4px;
  }
  input:not([type="checkbox"]) {
    height: 36px;
    padding: 0 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  .bad {
    color: var(--bad);
  }
  .pick {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--ink);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips button {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
    cursor: pointer;
  }
  .chips .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .pchips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .pchips span {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 12px 0 4px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-weight: 500;
    color: var(--ink);
  }
  .pchips .none {
    padding: 0;
    background: none;
    color: var(--mute);
    font-weight: 400;
  }
  .acts {
    margin-top: 4px;
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
  }
  .more {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
  }
</style>
