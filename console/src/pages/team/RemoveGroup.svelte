<script lang="ts">
  // A department, team or group is taken away (E-602): what hangs on it as
  // lines, the people who stay, the apps it opened and who loses each, and
  // what else it was given. Then one tap. The platform takes back what the
  // group was given first, so nothing is left naming it.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { andList } from "../../lib/deploy";
  import { logoKeys, mark } from "../../lib/logos";
  import { firstName, initials, nameOf } from "../../lib/team";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { moment } from "../../shell/moment.svelte";
  import type { Group } from "../../lib/team";
  import { groupName } from "../../lib/groupname";
  import type { TeamData } from "./data";

  type Removal = components["schemas"]["GroupRemoval"];
  let { g, d, onback, onopen, onremoved }: { g: Group; d: TeamData; onback: () => void; onopen: (name: string) => void; onremoved: (said: string) => void } = $props();

  let rm = $state<Removal | null>(null);
  let busy = $state(false);
  let failed = $state<{ error: unknown; again: () => void } | null>(null);

  async function look() {
    failed = null;
    try {
      rm = must(await api.GET("/v0/groups/{name}/removal", { params: { path: { name: g.name } } }));
    } catch (e) {
      failed = { error: e, again: look };
    }
  }
  $effect(() => {
    void look();
  });

  const who = (username: string) => {
    const u = d.users.find((x) => x.username === username);
    return u ? firstName(u) : username;
  };
  const appOf = (name: string) => d.apps.find((a) => a.name === name);
  const people = $derived(rm ? rm.members.map((m) => d.users.find((u) => u.username === m)).filter((u) => !!u) : []);
  const nothing = $derived(!!rm && !rm.apps.length && !rm.tools.length && !rm.rules.length);

  async function remove() {
    busy = true;
    failed = null;
    try {
      const done = must(await api.DELETE("/v0/groups/{name}", { params: { path: { name: g.name } } }));
      moment.show("happy");
      const closed = done.apps.filter((a) => a.effect === "admins").map((a) => a.title);
      onremoved(`${g.title} is gone. ${rm ? plural(rm.members.length, "person stays", "people stay") : "Its people stay"} in the company.${closed.length ? ` ${andList(closed)} now ${closed.length > 1 ? "open" : "opens"} to admins only.` : ""}`);
    } catch (e) {
      failed = { error: e, again: remove };
      moment.show("sorry");
    } finally {
      busy = false;
    }
  }
</script>

{#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
{#if !rm}
  {#if !failed}<p class="wait" role="status">Looking at what {g.title} opens …</p>{/if}
{:else}
  <div class="bye">
    <span class="face"><i data-i={initials(g.title)}></i><b>{g.title}</b></span>
    <ul>
      <li>
        <span class="wr"></span>
        <span class="it">
          <span class="ap">
            {#each people.slice(0, 8) as u (u.username)}<i class="fa" role="img" aria-label={nameOf(u)} title={nameOf(u)} data-i={initials(nameOf(u))}></i>{:else}<small>Nobody is in it</small>{/each}
            {#if people.length > 8}<em>+{people.length - 8}</em>{/if}
          </span>
          {#if people.length}<small>Stay in the company, with their accounts</small>{/if}
        </span>
      </li>
      {#each rm.apps as a (a.app)}
        {@const app = appOf(a.app)}
        <li>
          <span class="wr" class:cut={a.lose.length > 0 || a.effect === "admins"}></span>
          <span class="it own">
            <AppIcon title={a.title} mark={mark(app ? logoKeys(app) : [a.app])} size={32} />
            <span>
              <b>{a.title}</b>
              <small>
                {#if a.lose.length}{andList(a.lose.map(who))} can no longer open it.{:else}Nobody loses it: they have it through another group.{/if}
                {#if a.effect === "admins"} It opens to admins only until you give it to people again.{/if}
              </small>
            </span>
          </span>
        </li>
      {/each}
      {#each rm.tools as t (t.app + t.uses)}
        <li>
          <span class="wr" class:cut={t.ends}></span>
          <span class="it"><b><Icon name="tools" size={16} />{t.title}</b><small>{t.ends ? `Stops using the tools of ${t.usesTitle} for ${g.title}.` : `Keeps using the tools of ${t.usesTitle} for the others.`}</small></span>
        </li>
      {/each}
      {#each rm.rules as r (r.app + r.rule)}
        <li>
          <span class="wr" class:cut={r.ends}></span>
          <span class="it"><b><Icon name="lock" size={16} />{r.title}</b><small>{r.ends ? `The rule "${r.rule}" held only for ${g.title}, so it goes.` : `The rule "${r.rule}" stays for the others.`}</small></span>
        </li>
      {/each}
      {#if nothing}
        <li>
          <span class="wr"></span>
          <span class="it"><small>No app, tool or rule is given to {g.title}. Only the group goes.</small></span>
        </li>
      {/if}
      {#if rm.teams.length}
        <li>
          <span class="wr cut"></span>
          <span class="it">
            <b>It has teams. They go first.</b>
            <span class="pk" role="group" aria-label="Its teams">{#each rm.teams as t (t)}<button type="button" onclick={() => onopen(t)}>{groupName(t)}</button>{/each}</span>
          </span>
        </li>
      {/if}
    </ul>
  </div>
  <div class="acts">
    <button class="b p" disabled={busy || rm.teams.length > 0} onclick={remove}>{busy ? "Removing …" : `Remove ${g.title}`}</button>
    <button class="b" disabled={busy} onclick={onback}>Not yet</button>
    <small>It cannot be undone: a new group of this name starts empty and opens nothing.</small>
  </div>
{/if}

<style>
  .wait {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .bye {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 0 var(--s3);
    padding: var(--s5) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .face {
    display: grid;
    justify-items: center;
    gap: 10px;
    width: 96px;
    text-align: center;
    overflow-wrap: anywhere;
  }
  .face i {
    display: grid;
    place-items: center;
    width: 72px;
    height: 72px;
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
    font-style: normal;
    font-size: 24px;
    font-weight: 600;
  }
  .face b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  ul {
    display: grid;
    gap: var(--s4);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
  }
  .wr {
    height: 2px;
    background: var(--ink);
  }
  .wr.cut {
    background: linear-gradient(90deg, var(--mute) 0 34%, transparent 34% 66%, var(--mute) 66%);
  }
  .it {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  .it b {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .own {
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 10px;
  }
  .own > span {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ap {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
  }
  .ap em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fa {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
    font-style: normal;
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .pk {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .pk button {
    height: 32px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    cursor: pointer;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: var(--s4);
  }
  @container sheet (max-width: 520px) {
    .bye {
      grid-template-columns: minmax(0, 1fr);
      justify-items: center;
      gap: var(--s4);
    }
    ul {
      width: 100%;
    }
    li {
      grid-template-columns: 20px minmax(0, 1fr);
    }
  }
</style>
