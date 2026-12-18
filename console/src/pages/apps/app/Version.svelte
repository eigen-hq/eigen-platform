<script lang="ts">
  // An app's versions as a line (E-578): the ones before, the one it runs,
  // the one that comes; and what happens with new ones.
  import { runsIn, isVersion, versionOf, whenOf } from "../../../lib/updates";
  import { ago } from "../../../lib/time";
  import { ended } from "../../../lib/change";
  import { undoable } from "../../../lib/weeklog";
  import Icon from "../../../ds/Icon.svelte";
  import Mascot from "../../../ds/Mascot.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const ups = $derived(s.changes.filter(isVersion));
  const done = $derived(ups.filter((c) => c.phase === "Succeeded"));
  const last = $derived(ups.find((c) => c.phase === "Succeeded" || c.phase === "RolledBack" || c.phase === "Failed"));
  const plan = $derived(s.plans[0]);
  const next = $derived(s.updating ? versionOf(s.updating) : s.newer || (app.runningVersion && app.runningVersion !== app.version ? app.version : ""));
  const running = $derived(s.updating?.phase === "Running" || app.phase === "Updating");
  const day = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short" });

  type Stop = { v: string; note: string; at: "old" | "on" | "next" | "run" };
  const stops = $derived.by((): Stop[] => {
    const seen = new Set([s.runs, next]);
    const old = done.filter((c) => !seen.has(versionOf(c)) && seen.add(versionOf(c))).slice(0, 2).reverse();
    const now = done.find((c) => versionOf(c) === s.runs);
    return [
      ...old.map((c): Stop => ({ v: versionOf(c), note: day(whenOf(c)), at: "old" })),
      { v: s.runs || "?", note: now ? `since ${day(whenOf(now))}` : "runs now", at: "on" },
      ...(next && next !== s.runs ? [{ v: next, note: running ? "coming now" : s.updating ? "waits for a yes" : plan?.state === "window" && plan.runsAt ? runsIn(plan.runsAt) : plan?.state === "postponed" ? "put off" : plan?.state === "wentBack" ? "did not work" : "is out", at: running ? "run" : "next" } satisfies Stop] : []),
    ];
  });

  // A catalog app takes new versions or holds; one from a repository may also ask before each.
  type Policy = "self" | "ask" | "hold";
  const catalog = $derived(s.admin && !!s.offered && !app.owner && !app.copyOf && !app.adapted);
  const policy = $derived<Policy>(s.gitSource ? (s.following === "hold" ? "hold" : app.owner || s.applies === "apply" ? "self" : "ask") : s.autoUpdate ? "self" : "hold");
  const options = $derived<[Policy, string][]>([["self", "By themselves"], ...(s.gitSource && !app.owner ? [["ask", "Ask me first"] as [Policy, string]] : []), ["hold", "Hold this one"]]);
  function choose(p: Policy) {
    if (p === policy) return;
    if (!s.gitSource) return s.setAutoUpdate(p === "self");
    return s.setUpdates(p === "hold" ? "hold" : s.following === "hold" ? "releases" : s.following, p === "hold" ? undefined : p === "ask" ? "wait" : "apply");
  }
  const says = $derived(
    app.adapted
      ? "Your changes ride on each new version of its project."
      : policy === "self"
        ? `I take new versions at night, after a backup. If one does not work, I put it back.`
        : policy === "ask"
          ? "I build each new version and ask you before it runs."
          : s.admin && (catalog || s.gitSource)
            ? "It stays at this version until you say otherwise."
            : "Each update backs up first and rolls back by itself if it fails.",
  );
  const statement = $derived(running ? "An update runs right now" : s.updating ? `${next} waits for a yes` : s.newer ? `${s.newer} is out` : app.adapted ? "Runs with your changes" : s.offered ? "The newest version" : `Runs ${s.runs}`);
</script>

<Section icon="up" title="Version" {statement} caption={says}>
  {#snippet link()}{#if s.admin}<button class="lk" onclick={() => s.show("update")}>Versions ›</button>{/if}{/snippet}
  <ol class="vl" style:--n={stops.length + 1} aria-label="Its versions, oldest first">
    {#each stops as x, i (x.v)}<li class={x.at} style:--j={i}><i></i><b title={x.v}>{x.v}</b><small>{x.note}</small></li>{/each}
  </ol>
  {#if s.admin && s.newer && !s.updating && !s.paused}
    <div class="pact"><button class="b p" onclick={() => s.change({ version: s.newer }, `version ${s.newer} from the catalog, from the console`)}>Update to {s.newer}</button></div>
  {/if}
  {#if catalog || (s.admin && s.gitSource)}
    <div class="pol">
      <span>New versions</span>
      {#if s.autoAsked}<small>A change of its updates is on its way</small>{:else}<Seg bind:value={() => policy, choose} {options} label="New versions" />{/if}
    </div>
  {/if}
  {#if last}
    {@const e = ended(last)}
    <Row title="Update to {versionOf(last)}" note="{last.phase === 'Succeeded' ? 'went well' : 'did not work, so it runs as before'}, {ago(whenOf(last))}">
      {#snippet lead()}{#if last.requester.kind === "Human"}<span class="mt neu"><Icon name="log" /></span>{:else}<Mascot mood={last.phase === "Succeeded" ? "happy" : "sorry"} size={30} />{/if}{/snippet}
      {#snippet trail()}
        {#if last.phase !== "Succeeded"}<a class="lk" href="/changes/{encodeURIComponent(last.name)}">{e.label} ›</a>
        {:else if s.admin && undoable(last)}<button class="b" onclick={() => s.undo(last!)}>Undo</button>
        {:else}<a class="lk" href="/changes/{encodeURIComponent(last.name)}">What changed ›</a>{/if}
      {/snippet}
    </Row>
  {/if}
</Section>

<style>
  .vl {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    margin: 8px 0 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: grid;
    justify-items: start;
    gap: 2px;
    padding-top: 26px;
    min-width: 0;
    animation: popin 0.4s calc(0.2s + var(--j) * 90ms) var(--ease) both;
  }
  li::before {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: 7px;
    border-top: 1.5px solid var(--hl3);
    transform-origin: 0 50%;
    animation: growx 0.5s calc(0.25s + var(--j) * 90ms) var(--ease) both;
  }
  li:last-child {
    grid-column: span 2;
  }
  li:last-child::before {
    border-top-style: dashed;
    right: auto;
    width: 70%;
  }
  li.on:last-child::before {
    width: 50%;
  }
  i {
    position: absolute;
    left: 0;
    top: 2px;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .on i {
    background: var(--ink);
    box-shadow: 0 0 0 4px var(--tint2);
  }
  .next i {
    box-shadow: none;
    border: 1.5px dashed var(--mute);
  }
  .run i {
    box-shadow: none;
    border: 1.5px solid var(--ink);
    border-right-color: transparent;
    animation: spin 1s linear infinite;
  }
  b {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-sm);
    font-weight: 500;
    line-height: 1.35;
    font-variant-numeric: tabular-nums;
    color: var(--mute);
  }
  .on b {
    font-weight: 600;
    color: var(--ink);
  }
  li small {
    padding-right: 8px;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .pol {
    display: grid;
    justify-items: start;
    gap: 8px;
    margin: 20px 0 8px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
</style>
