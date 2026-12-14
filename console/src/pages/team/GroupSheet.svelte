<script lang="ts">
  // One group, one click deeper (E-552): who is in it, what kind it is,
  // and the apps it opens. A tap on a face adds or takes out that person;
  // it counts from their next sign-in. Also the form for a new group.
  import { api, must } from "../../lib/api/client";
  import { logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { initials, isRoleGroup, nameOf, peopleOf, reach, teamsOf, type Group } from "../../lib/team";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { TeamData } from "./data";

  let { g, d, admin, me, onchanged, oncreated }: { g?: Group; d: TeamData; admin: boolean; me?: string; onchanged: () => Promise<void>; oncreated?: (name: string) => void } = $props();

  const KINDS = [
    ["department", "Department", "holds teams; its teams get its apps too"],
    ["team", "Team", "belongs to a department and gets its apps too"],
    ["group", "Group", "everyone in it gets its apps"],
  ] as const;
  const role = $derived(!!g && isRoleGroup(g.name));
  const people = $derived(peopleOf(d.users).filter((u) => !u.deleteAt));
  const departments = $derived(teamsOf(d.groups).filter((x) => x.kind === "department" && x.name !== g?.name));
  const teams = $derived(g ? d.groups.filter((x) => x.parent === g!.name) : []);
  const own = $derived(g ? d.apps.filter((a) => !a.owner && reach(a, g) === "direct") : []);
  const via = $derived(g ? d.apps.filter((a) => !a.owner && reach(a, g) === "parent") : []);

  let busy = $state("");
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let said = $state("");
  let kind = $state<Group["kind"]>("group");
  let parent = $state("");
  let name = $state("");
  // The saved kind, as text: a reload with the same kind keeps a pick under way.
  const saved = $derived(`${g?.kind ?? "group"}/${g?.parent ?? ""}`);
  $effect.pre(() => {
    const [k, p] = saved.split("/");
    kind = k as Group["kind"];
    parent = p ?? "";
  });

  async function act(key: string, run: () => Promise<string>) {
    busy = key;
    failed = null;
    try {
      said = await run();
      await onchanged();
    } catch (e) {
      failed = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }
  const toggle = (username: string, on: boolean) =>
    act(`m/${username}`, async () => {
      must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: g!.name } }, body: on ? { add: [username] } : { remove: [username] } }));
      const who = nameOf(d.users.find((u) => u.username === username)!);
      return on ? `${who} is in ${g!.name} now. It counts from their next sign-in.` : `${who} left ${g!.name}. It counts from their next sign-in.`;
    });
  const setKind = () =>
    act("kind", async () => {
      const x = must(await api.PATCH("/v0/groups/{name}", { params: { path: { name: g!.name } }, body: { kind, ...(kind === "team" ? { parent } : {}) } }));
      return x.kind === "team" ? `${x.name} is a team of ${x.parent} now and gets its apps too.` : x.kind === "department" ? `${x.name} is a department now: teams can belong to it.` : `${x.name} is a plain group now, with its own apps only.`;
    });
  const create = (e: SubmitEvent) => {
    e.preventDefault();
    return act("new", async () => {
      const x = must(await api.POST("/v0/groups", { body: { name: name.trim(), kind, ...(kind === "team" ? { parent } : {}) } }));
      oncreated?.(x.name);
      return `${x.name} is there. Tap the people who belong to it.`;
    });
  };
  const changed = $derived(!!g && (kind !== g.kind || (kind === "team" && parent !== (g.parent ?? ""))));
</script>

{#if said}<p class="said" role="status"><Icon name="check" size={14} />{said}</p>{/if}
{#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}

{#if !g}
  <form class="f" onsubmit={create}>
    <label>Name<input bind:value={name} required pattern={"[a-z0-9][a-z0-9._\\-]{1,62}"} autocomplete="off" spellcheck="false" placeholder="sales" /><small>small letters, digits, . _ -</small></label>
    {@render kinds()}
    <span><button class="b p" disabled={!!busy || !name.trim() || (kind === "team" && !parent)}>Make the group</button></span>
  </form>
{:else}
  <p class="says">{role ? "A console role: who is in it decides what they see after signing in." : `${plural(g.members.length, "person", "people")}${teams.length ? ` and ${plural(teams.length, "team")}` : ""}.${g.parent ? ` A team of ${g.parent}.` : ""}`}</p>

  <span class="cap2">People{admin ? ": tap to add or take out" : ""}</span>
  <div class="chips" role="group" aria-label="Who is in {g.name}">
    {#each people.filter((u) => admin || g!.members.includes(u.username)) as u (u.username)}
      {@const on = g.members.includes(u.username)}
      {#if admin}
        <button type="button" class:on aria-pressed={on} disabled={!!busy || (role && u.username === me)} title={role && u.username === me ? "Your own role: another admin changes it" : undefined} onclick={() => toggle(u.username, !on)}><span class="fa">{initials(nameOf(u))}</span>{nameOf(u)}</button>
      {:else}
        <span class="on"><span class="fa">{initials(nameOf(u))}</span>{nameOf(u)}</span>
      {/if}
    {:else}
      <span class="none">nobody yet</span>
    {/each}
  </div>

  {#if !role}
    <span class="cap2">Opens {plural(own.length + via.length, "app")}{via.length ? `, ${via.length} through ${g.parent}` : ""}</span>
    <div class="pchips">
      {#each [...own, ...via] as a (a.name)}<a href={itemPath("/apps", a.name)}><AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={24} />{a.title || a.name}</a>{:else}<span class="none">only the apps open to everyone</span>{/each}
    </div>
    {#if admin}
      <span class="cap2">Kind</span>
      {@render kinds()}
      {#if changed}<span class="acts"><button class="b p sm" disabled={!!busy || (kind === "team" && !parent)} onclick={setKind}>Make it a {kind === "group" ? "plain group" : kind}</button></span>{/if}
    {/if}
  {/if}
{/if}

{#snippet kinds()}
  <div class="kinds" role="radiogroup" aria-label="Kind of group">
    {#each KINDS as [k, l, n] (k)}
      <button type="button" role="radio" aria-checked={kind === k} class:on={kind === k} disabled={k !== "department" && !!g && teams.length > 0} onclick={() => (kind = k)}><b>{l}</b><small>{n}</small></button>
    {/each}
  </div>
  {#if kind === "team"}
    <label class="dep">Department
      <select bind:value={parent} required>
        <option value="" disabled>{departments.length ? "Pick one" : "No department yet: make one first"}</option>
        {#each departments as x (x.name)}<option value={x.name}>{x.name}</option>{/each}
      </select>
    </label>
  {/if}
{/snippet}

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
    margin: var(--s4) 0 8px;
  }
  .chips,
  .pchips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips button,
  .chips span.on,
  .pchips a {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 12px 0 4px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    text-decoration: none;
    cursor: pointer;
  }
  .chips .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .chips .on .fa {
    background: color-mix(in oklch, var(--bg-page) 20%, transparent);
    color: var(--bg-page);
  }
  .fa {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--surface);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .none {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .kinds {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 6px;
  }
  .kinds button {
    display: grid;
    gap: 2px;
    padding: 10px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .kinds button.on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .kinds button:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .kinds b {
    font-size: var(--t-sm);
  }
  .kinds small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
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
  .dep {
    margin-top: 8px;
  }
  input,
  select {
    height: 36px;
    padding: 0 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  .acts {
    display: block;
    margin-top: 8px;
  }
  @container sheet (max-width: 520px) {
    .kinds {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
