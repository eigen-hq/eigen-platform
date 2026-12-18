<script lang="ts">
  // Whom the agents bring in when they are stuck (E-556): the cell's admins,
  // then the host's support, as a chain.
  import type { components } from "../../lib/api/schema";
  import Mascot from "../../ds/Mascot.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";

  type S = components["schemas"];
  let { users, host, username, admin, oversees, onsupport }: { /** Everyone, for those who may read them. */ users?: S["User"][]; /** Who hosts the cell. */ host?: S["Hosting"]["plan"]; username: string; admin: boolean; oversees: boolean; onsupport: () => void } = $props();

  // Whom I bring in: the cell's admins, then the host's support.
  const admins = $derived((users ?? []).filter((u) => u.active && !u.machine && u.groups.includes("cell-admins") && u.username !== username));
  const reachable = $derived(admins.filter((u) => u.email));
  const names = (list: S["User"][]) => {
    const n = list.map((u) => u.name || u.username);
    return n.length > 2 ? `${n.slice(0, -1).join(", ")} and ${n.at(-1)}` : n.join(" and ");
  };
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";
</script>

{#snippet face(n: string)}<span class="fa">{initials(n)}</span>{/snippet}

<Section icon="team" title="When I get stuck" statement="Then I bring in a person" caption={`First ${host ? "your admins, then the support of " + host.name : "your admins"}. Each gets what we already found out, so nobody tells it twice.`}>
  {#snippet link()}{#if oversees}<button class="lk" onclick={() => onsupport()}>{admin ? "Let someone in ›" : "Support from outside ›"}</button>{/if}{/snippet}
  <div class="rail pth">
    <Row title="Me" note="I try myself first, and say openly when I am stuck.">{#snippet lead()}<span class="ms"><Mascot mood="neutral" size={28} ring /></span>{/snippet}</Row>
    {#if users}
      <Row title={admins.length ? names(admins) : "Your admins"} note={!admins.length ? "No other admin yet: give a second person admin rights under Team." : reachable.length ? "Your admins. They get a mail with our conversation." : "No other admin has a mail address yet."}>
        {#snippet lead()}{@render face(admins[0] ? admins[0].name || admins[0].username : "?")}{/snippet}
      </Row>
    {:else}
      <Row icon="team" title="Your admins" note="They get a mail with our conversation." />
    {/if}
    {#if host}<Row icon="user" title="Support of {host.name}" note="People at your host. They read our conversation once an admin lets them in." />{/if}
  </div>
</Section>

<style>
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
    flex: none;
  }
  .ms {
    width: 32px;
    display: grid;
    place-items: center;
  }

  /* Whom I bring in: a chain. */
  .rail.pth::before {
    top: 28px;
    bottom: 28px;
  }
  .rail.pth :global(.prow) {
    padding: 10px 0;
    border-top: 0;
  }
  .rail.pth .fa,
  .rail.pth .ms {
    box-shadow: 0 0 0 4px var(--surface);
    background-color: var(--bg-page);
    border-radius: 50%;
  }

</style>
