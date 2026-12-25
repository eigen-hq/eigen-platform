<script lang="ts">
  // Changes one click deeper (E-552): the latest changes as a short
  // timeline, what agents looked into on their own, and the week in numbers.
  import { ended, type Change } from "../../../lib/change";
  import { initials } from "../../../lib/team";
  import { looked } from "../../../lib/home";
  import { plain } from "../../../lib/prose";
  import { ago, clock24 } from "../../../lib/time";
  import { lower } from "../../../lib/weeklog";
  import { personName } from "../../../lib/who";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { named, type Data } from "../../start";

  let { d, title }: { d: Data; title: (app: string) => string } = $props();

  const DAY = 864e5;
  const agent = (c: Change) => c.requester.kind !== "Human";
  const latest = $derived([...d.changes].sort((x, y) => y.createdAt.localeCompare(x.createdAt)).slice(0, 4));
  const week = $derived(d.changes.filter((c) => Date.now() - Date.parse(c.createdAt) < 7 * DAY));
  const seen = $derived(looked(d.tasks ?? [], d.changes, d.findings?.all ?? [], d.apps, title).slice(0, 3));
  const when = (iso: string) => (Date.now() - Date.parse(iso) < DAY && new Date(iso).toDateString() === new Date().toDateString() ? clock24(iso) : ago(iso));
  const note = (c: Change) => {
    const e = ended(c);
    if (c.phase === "WaitingForApproval") return "waits for an OK";
    return [agent(c) ? "" : personName(c.requester.name), e.tone === "ok" ? "" : lower(e.label)].filter(Boolean).join(" · ") || (c.reason.length < 60 ? plain(c.reason) : "done");
  };
</script>

<div class="tl2">
  {#each latest as c (c.name)}
    {@const bad = c.phase === "Failed" || c.phase === "RolledBack"}
    <a href="/changes/{encodeURIComponent(c.name)}">
      {#if agent(c)}<span class="lead"><Mascot mood={bad ? "sorry" : "happy"} size={28} ring /></span>{:else}<span class="who" data-i={initials(personName(c.requester.name))}></span>{/if}
      <span class="tx">{named(c, title(c.app))}<small>{note(c)}</small></span>
      <time datetime={c.createdAt}>{when(c.createdAt)}</time>
    </a>
  {/each}
  {#if !latest.length}<p class="none">Nothing has changed yet.</p>{/if}
</div>
{#if seen.length}
  <span class="cap2">Agents looked into this on their own</span>
  <div class="tl2">
    {#each seen as l (l.task.name)}
      <a href="/agents/{encodeURIComponent(l.task.name)}">
        <span class="lead"><Mascot mood={l.state === "solved" ? "happy" : l.state === "failed" ? "sorry" : "think"} size={28} ring /></span>
        <span class="tx">{l.text}<small>{#if l.state === "solved"}solved{:else if l.state === "failed"}did not finish{:else}still there{/if}</small></span>
        <time datetime={l.at}>{ago(l.at)}</time>
      </a>
    {/each}
  </div>
{/if}
<div class="wf">
  <div class="st"><span>This week</span><b>{week.length} {week.length === 1 ? "change" : "changes"}</b></div>
  <div class="st"><span>By agents</span><b>{week.filter(agent).length}</b></div>
  <a class="lk" href="/changes">All ›</a>
</div>

<style>
  .tl2 {
    display: grid;
  }
  .tl2 a {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    padding: 4px 0;
    font-size: var(--t-cap);
    line-height: 1.2;
    color: inherit;
    text-decoration: none;
  }
  .tl2 a:hover .tx {
    color: var(--link);
  }
  .tx {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tx small {
    display: block;
    font-size: var(--t-micro);
    color: var(--mute);
    overflow: hidden;
    text-overflow: ellipsis;
  }
  time {
    font-size: var(--t-micro);
    color: var(--mute);
    align-self: start;
    padding-top: 2px;
    font-variant-numeric: tabular-nums;
  }
  .who {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    font-size: var(--t-micro);
    font-weight: 700;
    background: var(--bg-page);
  }
  .lead {
    display: grid;
    place-items: center;
  }
  .none {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
