<script lang="ts">
  // Whom the agents bring in when they are stuck (E-556), as a chain: the
  // agent, the cell's other admins, who get a mail, then the host's support.
  import type { components } from "../../lib/api/schema";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Section from "../../ds/page/Section.svelte";

  type S = components["schemas"];
  let { users, host, username, admin, oversees, onsupport }: { /** Everyone, for those who may read them. */ users?: S["User"][]; /** Who hosts the cell. */ host?: S["Hosting"]["plan"]; username: string; admin: boolean; oversees: boolean; onsupport: () => void } = $props();

  const admins = $derived((users ?? []).filter((u) => u.active && !u.machine && u.groups.includes("cell-admins") && u.username !== username));
  const reachable = $derived(admins.some((u) => u.email));
  const name = (u: S["User"]) => u.name || u.username;
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";
  const MAX = 3;
</script>

<Section icon="team" title="When I get stuck" statement="Then I bring in a person">
  {#snippet link()}{#if oversees}<button class="lk" onclick={() => onsupport()}>{admin ? "Let someone in ›" : "Support ›"}</button>{/if}{/snippet}
  <ol>
    <li><Mascot mood="worry" size={56} ring /><b>Me</b></li>
    <li class="w" aria-hidden="true"><i class:off={!!users && !reachable}></i><span><Icon name="mail" size={15} /></span><i class:off={!!users && !reachable}></i></li>
    {#if users && !admins.length}
      <li class="none"><a href="/team"><span class="fa"><Icon name="plus" size={20} /></span><b>A second admin ›</b></a></li>
    {:else}
      <li>
        <span class="fs">{#each admins.slice(0, MAX) as u (u.username)}<span class="fa">{initials(name(u))}</span>{:else}<span class="fa"><Icon name="team" size={22} /></span>{/each}</span>
        <b>{admins.length === 1 ? name(admins[0]!) : admins.length > 1 ? `${admins.length} admins` : "Your admins"}</b>
        {#if users && !reachable}<small>no mail address</small>{/if}
      </li>
    {/if}
    {#if host}
      <li class="w" aria-hidden="true"><i></i><span><Icon name="key" size={15} /></span><i></i></li>
      <li><span class="fa"><Icon name="user" size={22} /></span><b>{host.name}</b></li>
    {/if}
  </ol>
</Section>

<style>
  ol {
    display: flex;
    align-items: start;
    margin: var(--s5) 0 var(--s3);
    padding: 0;
    list-style: none;
  }
  li:not(.w),
  .none a {
    display: grid;
    justify-items: center;
    gap: 10px;
    color: inherit;
    text-align: center;
    text-decoration: none;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    white-space: nowrap;
  }
  small {
    margin-top: -8px;
    font-size: var(--t-cap);
    color: var(--warn);
  }
  .fs {
    display: flex;
  }
  .fa {
    width: 56px;
    height: 56px;
    flex: none;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-body);
    font-weight: 600;
    box-shadow: 0 0 0 3px var(--surface);
  }
  .fs .fa + .fa {
    margin-left: -16px;
  }
  .none .fa {
    background: none;
    color: var(--ink);
    border: 1.5px dashed var(--hl3);
    box-sizing: border-box;
  }
  /* What goes along the line: our conversation, as a mail. */
  .w {
    flex: 1;
    display: flex;
    align-items: center;
    height: 56px;
    min-width: 56px;
    padding: 0 8px;
  }
  .w i {
    flex: 1;
    border-top: 1.5px solid var(--ink);
    transform-origin: left;
  }
  .w i.off {
    border-top: 1.5px dashed var(--hl3);
  }
  .w span {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--bg-page);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .w i {
      animation: growx 0.4s var(--ease) 0.2s backwards;
    }
    :global(:root[data-lv]) .w span {
      animation: pop 0.35s var(--ease) 0.45s backwards;
    }
  }
</style>
