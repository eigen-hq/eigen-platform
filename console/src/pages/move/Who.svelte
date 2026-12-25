<script lang="ts">
  // Who and what comes along (E-960): before the copy with a switch each,
  // afterwards with how far each one is, those who need a look first. A tap
  // on one shows the parts of it.
  import { SvelteSet } from "svelte/reactivity";
  import { slide } from "svelte/transition";
  import { moves } from "../../ds/alive";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import { ApiError } from "../../lib/api/client";
  import { brings, byState, partsOf, progress, type Move, type Person, type Team } from "../../lib/switchover";
  import { bytes } from "../../lib/change";
  import { initials } from "../../lib/team";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Switch from "../deploy/Switch.svelte";

  let { m, choose, busy = "", onflip }: { m: Move; /** Before the copy: a switch each. */ choose: boolean; busy?: string; onflip: (id: string, take: boolean) => void } = $props();

  type One = { id: string; name: string; note: string; says: string; take: boolean; state: Person["state"]; icon?: IconName; person?: Person; team?: Team };
  const teamLine = (t: Team) => [t.fileBytes ? `${bytes(t.fileBytes)} of files` : "no files", t.members?.length ? plural(t.members.length, "member") : ""].filter(Boolean).join(", ");
  const one = (p: Person): One => ({ id: p.address, name: p.name, note: p.address, says: choose ? (p.why ?? brings(p)) : progress(p), take: p.take, state: p.state, icon: p.kind === "shared" ? "mail" : p.kind === "group" ? "team" : undefined, person: p });
  const team = (t: Team): One => ({ id: t.id, name: t.name, note: "files of the team", says: choose ? teamLine(t) : t.says || (t.state === "waiting" ? "Waits its turn" : t.files?.here ? `${t.files.here.toLocaleString("en")} files` : t.state === "here" ? "Here" : "On the way"), take: t.take, state: t.state, icon: "files", team: t });

  // Those I would leave stand apart, with the reason: nobody misses them by accident.
  const groups = $derived.by(() => {
    if (!choose) return [{ key: "all", title: "", list: byState([...m.people.filter((p) => p.take).sort((a, b) => KINDS.indexOf(a.kind) - KINDS.indexOf(b.kind)).map(one), ...m.teams.filter((t) => t.take).map(team)]) }].filter((g) => g.list.length);
    const people = m.people.map(one), odd = (x: One) => !!x.person?.why && x.person.kind === "person";
    return [
      { key: "people", title: "People", list: people.filter((x) => x.person!.kind === "person" && !odd(x)) },
      { key: "shared", title: "Shared mailboxes and lists", list: people.filter((x) => x.person!.kind !== "person") },
      { key: "teams", title: "Files of teams", list: m.teams.map(team) },
      { key: "odd", title: "I would leave these", list: people.filter(odd) },
    ].filter((g) => g.list.length);
  });
  const KINDS: Person["kind"][] = ["person", "shared", "group"];
  const FEW = 8;
  const all = new SvelteSet<string>();
  let open = $state("");
  let q = $state("");
  const total = $derived(groups.reduce((n, g) => n + g.list.length, 0));
  const hit = (x: One) => !q.trim() || `${x.name} ${x.note}`.toLowerCase().includes(q.trim().toLowerCase());
</script>

{#if total > 20}<label class="find"><Icon name="search" size={14} /><input bind:value={q} placeholder="Find someone" aria-label="Find someone" autocomplete="off" /></label>{/if}
{#each groups as g (g.key)}
  {@const list = g.list.filter(hit)}
  {@const shown = all.has(g.key) || q.trim() || list.length <= FEW + 2 ? list : list.slice(0, FEW)}
  {#if g.title && list.length}<h3 class="lg-d">{g.title}</h3>{/if}
  <ul>
    {#each shown as x (x.id)}
      {@const parts = x.person ? partsOf(x.person) : x.team ? partsOf({ files: x.team.files }) : []}
      {@const more = !choose && (parts.length > 0 || !!x.person?.trouble)}
      <li class:off={choose && !x.take}>
        <span class="f {x.state}" aria-hidden="true">{#if x.icon}<Icon name={x.icon} size={16} />{:else}{initials(x.name)}{/if}{#if !choose && (x.state === "here" || x.state === "trouble")}<i><Icon name={x.state === "here" ? "check" : "warn"} size={9} /></i>{/if}</span>
        {#if more}<button type="button" class="n" aria-expanded={open === x.id} onclick={() => (open = open === x.id ? "" : x.id)}><b>{x.name}<Icon name="caret" size={11} /></b><small>{x.note}</small></button>
        {:else}<span class="n"><b>{x.name}</b>{#if x.note !== x.name}<small>{x.note}</small>{/if}</span>{/if}
        <span class="s" class:warn={x.state === "trouble"}>{x.says}</span>
        {#if choose}<Switch on={x.take} label="{x.name} comes along" disabled={busy === x.id} onflip={() => onflip(x.id, !x.take)} />{/if}
      </li>
      {#if open === x.id && more}
        <li class="det" transition:slide={{ duration: moves() ? 220 : 0 }}>
          {#if x.person?.trouble}<Failure error={new ApiError(x.person.trouble)} doing="bringing over {x.name}" />{/if}
          {#each parts as p (p.key)}
            <div class="part"><Icon name={p.icon} size={16} /><span><b>{p.title}</b><small class:warn={p.failed}>{p.note}</small>
              {#if p.left.length}<small>Does not come along: {p.left.join(", ")}{p.more ? ` and ${p.more} more` : ""}</small>{/if}</span></div>
          {/each}
          {#if m.stage === "copy"}<button type="button" class="b" disabled={busy === x.id} onclick={() => onflip(x.id, false)}>Leave {x.name.split(/\s+/)[0]} out</button>{/if}
        </li>
      {/if}
    {/each}
  </ul>
  {#if shown.length < list.length}<button type="button" class="lk rest" onclick={() => all.add(g.key)}>Show all {list.length}</button>{/if}
{/each}
{#if q.trim() && !groups.some((g) => g.list.some(hit))}<p class="small">Nobody by that name.</p>{/if}

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  h3 {
    margin: 0;
  }
  li:not(.det) {
    display: grid;
    grid-template-columns: 36px minmax(0, 1.2fr) minmax(0, 1fr) auto;
    align-items: center;
    gap: 4px 14px;
    min-height: 52px;
    padding: 8px 0;
    font-size: var(--t-sm);
  }
  li + li:not(.det) {
    border-top: 1px solid var(--hl);
  }
  .f {
    position: relative;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .f.waiting {
    color: var(--mute);
  }
  li.off .f {
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--mute);
  }
  .f.copying::before {
    content: "";
    position: absolute;
    inset: -2px;
    border-radius: 50%;
    border: 1.5px solid transparent;
    border-top-color: var(--g2, var(--accent));
    border-right-color: var(--g1, var(--ok));
  }
  .f i {
    position: absolute;
    right: -3px;
    bottom: -3px;
    display: grid;
    place-items: center;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    background: var(--ok);
    color: var(--bg-page);
    box-shadow: 0 0 0 2px var(--surface);
  }
  .f.trouble i {
    background: var(--warn);
  }
  .n {
    min-width: 0;
    text-align: left;
    padding: 0;
    background: none;
  }
  .n b {
    display: flex;
    align-items: center;
    gap: 6px;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .n b :global(svg) {
    color: var(--mute);
    transition: transform var(--d2) var(--ease);
  }
  .n[aria-expanded="true"] b :global(svg) {
    transform: rotate(180deg);
  }
  .n small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  li.off .n b {
    font-weight: 500;
    color: var(--mute);
  }
  .s {
    color: var(--t2);
    line-height: 1.35;
    font-variant-numeric: tabular-nums;
    text-wrap: pretty;
  }
  li.off .s {
    color: var(--mute);
  }
  .warn {
    color: var(--warn-ink);
  }
  .det {
    display: grid;
    justify-items: start;
    gap: var(--s3);
    margin: 0 0 var(--s3) 50px;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .det .b {
    background: var(--surface);
  }
  .part {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr);
    gap: 10px;
    font-size: var(--t-sm);
  }
  .part b {
    display: block;
    font-weight: 600;
  }
  .part small {
    display: block;
    color: var(--mute);
    line-height: 1.4;
    overflow-wrap: anywhere;
  }
  .part small.warn {
    color: var(--warn-ink);
  }
  .rest {
    margin-top: var(--s2);
    font-size: var(--t-sm);
  }
  .find {
    display: flex;
    align-items: center;
    gap: 8px;
    max-width: 320px;
    height: 36px;
    margin-bottom: var(--s2);
    padding: 0 14px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .find input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    outline: 0;
  }
  .find:focus-within {
    outline: 2px solid var(--focus);
  }
  @media (prefers-reduced-motion: no-preference) {
    .f.copying::before {
      animation: spin 1.6s linear infinite;
    }
  }
  @container sec (max-width: 560px) {
    li:not(.det) {
      grid-template-columns: 36px minmax(0, 1fr) auto;
    }
    .s {
      grid-column: 2 / -1;
      grid-row: 2;
    }
    .det {
      margin-left: 0;
    }
  }
</style>
