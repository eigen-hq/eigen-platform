<script lang="ts">
  // Who may open one app (E-552): everyone, or the groups ticked. Saving
  // asks for the change and, as the admin who saves it is the one who
  // decides, approves it right away; the platform carries it out with its
  // checks and can take it back (guardrail 4).
  import { api, must } from "../../lib/api/client";
  import { itemPath } from "../../lib/route";
  import { ordered, type App } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { TeamData } from "./data";

  let { a, d, admin, start, onchanged }: { a: App; d: TeamData; admin: boolean; start?: string; onchanged: () => Promise<void> } = $props();

  const title = $derived(a.title || a.name);
  const groups = $derived(ordered(d.groups));
  // The pick starts from the app's groups, with the group the person tapped on toggled.
  // svelte-ignore state_referenced_locally
  let picked = $state<string[]>(start ? (a.groups.includes(start) ? a.groups.filter((g) => g !== start) : [...a.groups, start]) : [...a.groups]);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let said = $state<{ text: string; change?: string } | null>(null);
  const same = $derived(picked.length === a.groups.length && picked.every((g) => a.groups.includes(g)));
  const flip = (g: string) => (picked = picked.includes(g) ? picked.filter((x) => x !== g) : [...picked, g]);

  async function save() {
    busy = true;
    failed = null;
    try {
      let c = must(await api.PUT("/v0/apps/{name}/access", { params: { path: { name: a.name } }, body: { groups: picked, reason: `Who may open ${title}, set on Access in the console` } }));
      if (c.phase === "WaitingForApproval" && c.mayDecide) c = must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      said =
        c.phase === "WaitingForApproval"
          ? { text: "Asked for. It applies once someone who may decide says yes.", change: c.name }
          : { text: picked.length ? `${title} opens to ${picked.join(", ")} now, from their next sign-in.` : `${title} opens to everyone with an account now.`, change: c.name };
      await onchanged();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

{#if a.open}
  <p class="says">{title} has no sign-in of the cell in front of it, so it opens to everyone who reaches it; groups cannot narrow it.</p>
{:else if a.firstSignIn.pending}
  <p class="says">Only admins reach {title} until its setup is done. Then the groups below apply.</p>
{/if}

{#if said}
  <p class="said" role="status"><Icon name="check" size={14} /><span>{said.text}{#if said.change} <a class="lk" href={itemPath("/changes", said.change)}>The change ›</a>{/if}</span></p>
{/if}
{#if failed}<Failure error={failed} onretry={save} />{/if}

{#if !a.open}
  <span class="cap2">{picked.length ? `Only these groups open ${title}` : `Everyone with an account opens ${title}`}{admin ? ": tap to change" : ""}</span>
  <div class="chips" role="group" aria-label="Who may open {title}">
    {#if admin}
      <button type="button" class:on={!picked.length} aria-pressed={!picked.length} onclick={() => (picked = [])}>Everyone</button>
      {#each groups as g (g.name)}
        {@const on = picked.includes(g.name)}
        <button type="button" class:on aria-pressed={on} onclick={() => flip(g.name)}>{#if on}<Icon name="check" size={12} />{/if}{g.name}{g.kind === "department" ? " and its teams" : ""}</button>
      {/each}
    {:else}
      {#each picked.length ? picked : ["Everyone"] as g (g)}<span class="on">{g}</span>{/each}
    {/if}
  </div>
  {#if admin && !same}
    <div class="pact">
      <button class="b p" disabled={busy} onclick={save}>{busy ? "Saving …" : "Save"}</button>
      <button class="b" disabled={busy} onclick={() => (picked = [...a.groups])}>Undo my picks</button>
    </div>
    <p class="small">{picked.some((g) => !a.groups.includes(g)) || (!picked.length && a.groups.length) ? "More people get in: it applies as one change, listed in Changes, and takes them in at their next sign-in." : "Fewer people get in, from their next sign-in."}</p>
  {/if}
{/if}

<style>
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
  }
  .cap2 {
    margin: 0 0 8px;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips button,
  .chips span {
    display: inline-flex;
    align-items: center;
    gap: 4px;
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
  .small {
    margin: 8px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
