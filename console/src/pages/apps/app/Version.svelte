<script lang="ts">
  // An app's versions as a line (E-578): the app itself stands at the one
  // it runs, the ones before lie behind it, the next one ahead, with a
  // backup on the way. What happens with new ones is the same line, small.
  import { runsIn, isVersion, versionOf, whenOf } from "../../../lib/updates";
  import { ago } from "../../../lib/time";
  import { ended } from "../../../lib/change";
  import { undoable } from "../../../lib/weeklog";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Section from "../../../ds/page/Section.svelte";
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
  const options = $derived<[Policy, string, IconName][]>([["self", "By themselves", "moon"], ...(s.gitSource && !app.owner ? [["ask", "Ask me first", "user"] as [Policy, string, IconName]] : []), ["hold", "Hold this one", "lock"]]);
  function choose(p: Policy) {
    if (p === policy) return;
    if (!s.gitSource) return s.setAutoUpdate(p === "self");
    return s.setUpdates(p === "hold" ? "hold" : s.following === "hold" ? "releases" : s.following, p === "hold" ? undefined : p === "ask" ? "wait" : "apply");
  }
  const statement = $derived(running ? "An update runs right now" : s.updating ? `${next} waits for a yes` : s.newer ? `${s.newer} is out` : app.adapted ? "Runs with your changes" : s.offered ? "The newest version" : `Runs ${s.runs}`);
</script>

<Section icon="up" title="Version" {statement}>
  {#snippet link()}{#if s.admin}<button class="lk" onclick={() => s.show("update")}>Versions ›</button>{/if}{/snippet}
  <ol class="vl" aria-label="Its versions, oldest first">
    {#each stops as x, i (x.v)}
      <li class={x.at} style:--j={i}>
        {#if x.at === "next" || x.at === "run"}<span class="bk" title="Backed up before" aria-hidden="true"><Icon name="backup" size={13} /></span>{/if}
        <span class="st" aria-hidden="true">{#if x.at === "on"}<AppIcon title={s.title} mark={s.mark} state={running ? "upd" : s.paused ? "sleep" : ""} size={44} />{:else}<i></i>{/if}</span>
        <b title={x.v}>{x.v}</b><small>{x.note}</small>
        {#if x.at === "next" && s.admin && s.newer && !s.updating && !s.paused}<button class="b p" onclick={() => s.change({ version: s.newer }, `version ${s.newer} from the catalog, from the console`)}>Update now</button>
        {:else if x.at === "on" && last?.phase === "Succeeded" && versionOf(last) === x.v}
          {#if s.admin && undoable(last)}<button class="b" onclick={() => s.undo(last!)}><Icon name="undo" size={13} />Undo</button>{:else}<a class="lk" href="/changes/{encodeURIComponent(last.name)}">What changed ›</a>{/if}
        {/if}
      </li>
    {/each}
    {#if stops.length === 1}<li class="next" aria-hidden="true"><span class="st"><i></i></span><small>the next</small></li>{/if}
  </ol>
  {#if last && last.phase !== "Succeeded"}<a class="went" href="/changes/{encodeURIComponent(last.name)}"><Icon name="undo" size={15} /><span><b>{versionOf(last)} did not work</b> It runs as before. {ended(last).label}, {ago(whenOf(last))} ›</span></a>{/if}
  {#if catalog || (s.admin && s.gitSource)}
    <div class="pol">
      <span class="ax-cap">New versions</span>
      {#if s.autoAsked}<p class="small">A change of its updates is on its way</p>
      {:else}
        <div class="ps" role="group" aria-label="New versions">
          {#each options as [k, label, sign] (k)}
            <button type="button" class={k} class:pick={policy === k} aria-pressed={policy === k} onclick={() => choose(k)}>
              <span class="w" aria-hidden="true"><AppIcon title={s.title} mark={s.mark} size={22} /><u></u><em><Icon name={sign} size={13} /></em><u></u><i></i></span>
              <b>{label}</b>
            </button>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
</Section>

<style>
  .vl {
    display: flex;
    margin: 12px 0 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    flex: 1 1 0;
    display: grid;
    align-content: start;
    justify-items: start;
    gap: 2px;
    min-width: 0;
    animation: popin 0.4s calc(0.2s + var(--j) * 90ms) var(--ease) both;
  }
  li.on {
    flex-grow: 1.5;
  }
  /* The line runs from each stop to the one after it. */
  li::before {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: 21px;
    border-top: 2px solid var(--hl3);
    transform-origin: 0 50%;
    animation: growx 0.5s calc(0.25s + var(--j) * 90ms) var(--ease) both;
  }
  li.on::before {
    border-top-style: dashed;
  }
  li.next::before,
  li.run::before {
    content: none;
  }
  .st {
    position: relative;
    display: grid;
    align-items: center;
    height: 44px;
    margin-bottom: 8px;
  }
  .st i {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: inset 0 0 0 2px var(--hl3);
  }
  .next .st i {
    width: 20px;
    height: 20px;
    box-shadow: none;
    border: 2px dashed var(--ink);
  }
  .run .st i {
    width: 20px;
    height: 20px;
    box-shadow: none;
    border: 2px solid var(--ink);
    border-right-color: transparent;
    animation: spin 1s linear infinite;
  }
  .bk {
    position: absolute;
    left: -42px;
    top: 10px;
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--mute);
    box-shadow: 0 0 0 4px var(--surface);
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
  .on b,
  .next b,
  .run b {
    font-weight: 600;
    color: var(--ink);
  }
  li small {
    padding-right: 8px;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  li > .b,
  li > .lk {
    margin-top: 8px;
    font-size: var(--t-sm);
  }
  .went {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    margin-top: 16px;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.4;
    text-decoration: none;
  }
  .went > :global(svg) {
    flex: none;
    margin-top: 1px;
  }
  .went b {
    display: block;
    color: var(--ink);
    font-weight: 600;
  }
  /* What happens with a new one: the app, the way, what stands on it. */
  .pol {
    display: grid;
    gap: 8px;
    margin-top: 24px;
  }
  .ps {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(104px, 1fr));
    gap: 8px;
  }
  .ps button {
    display: grid;
    gap: 10px;
    min-width: 0;
    padding: 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .ps button:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .ps .pick {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .ps b {
    white-space: normal;
  }
  .ps .pick b {
    color: var(--ink);
    font-weight: 600;
  }
  .w {
    display: grid;
    grid-template-columns: 22px minmax(4px, 1fr) 24px minmax(4px, 1fr) 14px;
    align-items: center;
    opacity: 0.55;
    transition: opacity var(--d1) var(--ease);
  }
  .pick .w,
  button:hover .w {
    opacity: 1;
  }
  .w u {
    height: 2px;
    background: var(--ink);
  }
  .w em {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
  }
  .w i {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 2px solid var(--ink);
  }
  /* Asked: it stops at the person. Held: it goes nowhere. */
  .ask em,
  .hold em {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ask em + u,
  .hold em + u {
    background: none;
    border-top: 2px dashed var(--hl3);
    height: 0;
  }
  .ask i,
  .hold i {
    border-color: var(--hl3);
  }
  .hold u:first-of-type {
    background: none;
  }
  .hold em + u {
    border: 0;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .self.pick:hover .w > :global(.tile) {
      animation: there 1.6s var(--ease);
    }
  }
  @keyframes there {
    60%,
    80% {
      transform: translateX(46px);
    }
  }
</style>
