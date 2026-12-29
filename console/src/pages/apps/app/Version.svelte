<script lang="ts">
  // An app's versions as a road (E-578, E-587): the app itself stands at the
  // one it runs, the ones before lie behind it, the next one ahead, with a
  // backup on the way. Light runs to the next one while the update does.
  // It leads the page (E-1340): what runs, how to go back, what comes next.
  import { goesBack, runsIn, isVersion, leftBehind, versionOf, whenOf } from "../../../lib/updates";
  import { ago } from "../../../lib/time";
  import { ended } from "../../../lib/change";
  import { isDown } from "../../../lib/home";
  import { waits } from "../../../lib/decide";
  import { api, must } from "../../../lib/api/client";
  import { again } from "../../../lib/deploy";
  import { undoable } from "../../../lib/weeklog";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Seg from "../../../ds/page/Seg.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Wires, { type Wire } from "../../../ds/viz/Wires.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const ups = $derived(s.changes.filter(isVersion));
  const done = $derived(ups.filter((c) => c.phase === "Succeeded"));
  const last = $derived(ups.find((c) => c.phase === "Succeeded" || c.phase === "RolledBack" || c.phase === "Failed"));
  const plan = $derived(s.plans[0]);
  const next = $derived(s.updating ? versionOf(s.updating) : s.newer || (app.runningVersion && app.runningVersion !== app.version ? app.version : ""));
  // A new setting goes through the same steps, and brings no version.
  const other = $derived(s.changes.some((c) => c.phase === "Running" && !isVersion(c)));
  const running = $derived(s.updating?.phase === "Running" || (app.phase === "Updating" && !other));
  const back = $derived(!!s.updating && goesBack(s.updating));
  // The version a person went back from: it stands after the one that runs, as what it is.
  const left = $derived(s.updating || running ? "" : leftBehind(ups, s.runs));
  // Set up for the first time: nothing runs yet (F91).
  const coming = $derived(app.phase === "" || app.phase === "Installing");
  const day = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short" });

  type Stop = { v: string; note: string; at: "old" | "on" | "next" | "run" };
  const stops = $derived.by((): Stop[] => {
    const seen = new Set([s.runs, next, left]);
    const old = done.filter((c) => !seen.has(versionOf(c)) && seen.add(versionOf(c))).slice(0, 3).reverse();
    const now = done.find((c) => versionOf(c) === s.runs);
    return [
      ...old.map((c): Stop => ({ v: versionOf(c), note: day(whenOf(c)), at: "old" })),
      { v: s.runs || "?", note: now ? `since ${day(whenOf(now))}` : coming ? "coming now" : s.paused || isDown(app) ? "" : "runs now", at: "on" },
      ...(next && next !== s.runs ? [{ v: next, note: running ? (back ? "comes back now" : "coming now") : s.updating ? (waits(s.updating) ? "waits for approval" : "coming now") : plan?.state === "window" && plan.runsAt ? runsIn(plan.runsAt) : plan?.state === "postponed" ? "put off" : plan?.state === "wentBack" ? "waits for you" : plan?.state === "noBackup" ? "waits for a place for copies" : "is out", at: running ? "run" : "next" } satisfies Stop] : left ? [{ v: left, note: "undone", at: "old" } satisfies Stop] : []),
    ];
  });

  // What I do on the way to the next one: said here, so nobody wonders whether it is safe to press.
  const WAY: { key: string; icon: IconName; says: string }[] = [
    { key: "w-backup", icon: "backup", says: "Back it up" },
    { key: "w-update", icon: "up", says: "Update" },
    { key: "w-check", icon: "check", says: "Check it, or go back" },
  ];
  // The way behind is done; the one ahead waits until the update runs.
  const road = $derived<Wire[]>([
    ...stops.slice(1).map((x, i): Wire => ({ from: stops[i]!.v, to: x.at === "old" || x.at === "on" ? x.v : WAY[0]!.key, state: x.at === "run" ? "works" : "rest", dashed: x.at === "next" })),
    ...(stops.length === 1 ? [{ from: stops[0]!.v, to: "ahead", state: "rest", dashed: true } as const] : ["on", "old"].includes(stops.at(-1)!.at) ? [] : WAY.map((w, i): Wire => ({ from: w.key, to: WAY[i + 1]?.key ?? stops.at(-1)!.v, state: running ? "works" : "rest", dashed: !running }))),
  ]);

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
  // What lies in its repository now, built and brought in: no sheet in between.
  const fromSource = $derived((s.admin || s.mine) && !!s.source && !app.adapted && again(s.source) === "read" && !s.updating && !s.paused);
  const build = () => s.toDeploy(async () => must(await api.POST("/v0/deploys/{name}/again", { params: { path: { name: s.source!.name } }, body: {} })));
  // Whoever just brought one out wonders whether it was seen at all, and
  // whoever took one back whether it returns at night.
  const caption = $derived.by(() => {
    if (running || s.updating) return "";
    const gone = plan?.state === "wentBack" ? s.newer : s.newer ? "" : left;
    if (gone) return policy === "self" ? `${gone} does not come again by itself. A newer one does.` : `${gone} does not come again by itself.`;
    if (!s.offered || s.newer || s.soon || app.adapted || !app.catalog?.follows) return "";
    const at = app.catalog.follows.lookedAt;
    if (unread) return `Whether a newer one is out, I do not know right now: where it comes from did not answer${at ? ` ${ago(at)}` : ""}. I ask again within the hour.`;
    return at ? `I look for a newer one every hour, last ${ago(at)}.` : "I look for a newer one every hour.";
  });
  const unread = $derived(!!app.catalog?.follows?.unread);
  const statement = $derived(coming ? "It is being set up" : running ? (back ? `It goes back to ${next}` : "An update runs right now") : s.updating ? (waits(s.updating) ? `${next} waits for approval` : `${next} is on its way`) : (s.newer ? plan?.state === "wentBack" : left) ? `It stays at ${s.runs}` : s.newer ? `${s.newer} is out` : app.adapted ? "Runs with your changes" : s.soon ? `${s.soon} ${s.autoUpdate ? `comes on ${day(app.catalog!.follows!.from!)}` : "is out"}` : s.offered && !unread ? `${s.runs} is the newest I know` : `Runs ${s.runs}`);
</script>

<Section icon="up" title="Version" {statement} {caption} wide>
  {#snippet link()}{#if s.admin}<button class="lk" onclick={() => s.show("update")}>Versions ›</button>{/if}{/snippet}
  <div class="road"><Wires wires={road} /><ol class="vl" aria-label="Its versions, oldest first">
    {#each stops as x, i (x.v)}
      {#if x.at === "next" || x.at === "run"}
        {#each WAY as w (w.key)}<li class="mid" style:--j={i}><span class="st" data-at={w.key} aria-hidden="true"><em><Icon name={w.icon} size={15} /></em></span><small>{w.says}</small></li>{/each}
      {/if}
      <li class={x.at} style:--j={i}>
        <span class="st" data-at={x.v} aria-hidden="true">{#if x.at === "on"}<AppIcon title={s.title} mark={s.mark} state={running ? "upd" : s.paused ? "sleep" : ""} size={44} />{:else}<i></i>{/if}</span>
        <b title={x.v}>{x.v}</b><small>{x.note}</small>
        {#if x.at === "next" && s.admin && s.newer && !s.updating && !s.paused}<button class="b p" onclick={() => s.change({ version: s.newer }, `version ${s.newer} from the catalog, from the console`)}>Update now</button>
        {:else if x.at === "on" && last?.phase === "Succeeded" && versionOf(last) === x.v}
          {#if s.admin && undoable(last) && !goesBack(last)}<button class="b" onclick={() => s.undo(last!)}><Icon name="undo" size={13} />Undo</button>{:else}<a class="lk" href="/changes/{encodeURIComponent(last.name)}">What changed ›</a>{/if}
        {/if}
      </li>
    {/each}
    {#if stops.length === 1}<li class="next" aria-hidden="true"><span class="st" data-at="ahead"><i></i></span><small>the next</small></li>{/if}
  </ol></div>
  {#if last && last.phase !== "Succeeded"}<a class="went" href="/changes/{encodeURIComponent(last.name)}"><Icon name="undo" size={15} /><span><b>{versionOf(last)} did not work</b> It runs as before. {ended(last).label}, {ago(whenOf(last))} ›</span></a>{/if}
  {#if catalog || (s.admin && s.gitSource) || fromSource}
    <div class="pol">
      {#if catalog || (s.admin && s.gitSource)}
        <span class="ax-cap">New versions</span>
        {#if s.autoAsked}<p class="small">A change of its updates is on its way</p>
        {:else}<Seg bind:value={() => policy, choose} {options} label="New versions" />{/if}
      {/if}
      {#if fromSource}<button class="b" onclick={build}><Icon name="reset" size={14} />Get the newest from its source</button>{/if}
    </div>
  {/if}
</Section>

<style>
  .road {
    position: relative;
  }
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
  /* The way goes from edge to edge, however wide the page is: the last one stands at its end. */
  li:last-child:not(:first-child) {
    flex: 0 1 auto;
    justify-items: end;
    text-align: right;
  }
  li:last-child small {
    padding-right: 0;
  }
  em {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--mute);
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
    background: var(--hl3);
  }
  .next .st i {
    width: 20px;
    height: 20px;
    background: radial-gradient(circle, var(--ink) 0 3px, transparent 4px);
    box-shadow: inset 0 0 0 1px var(--hl3), 0 0 18px color-mix(in oklch, var(--g2) 60%, transparent);
  }
  .next:last-child:not(:has(b)) .st i,
  :global(:root:not([data-lv])) .next .st i {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .next:last-child:not(:has(b)) .st i {
    background: none;
  }
  .run .st i {
    width: 20px;
    height: 20px;
    background: none;
    border: 2px solid var(--ink);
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
  @container sec (max-width: 640px) {
    .mid small {
      font-size: 0;
    }
  }
  .pol {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2) var(--s3);
    margin-top: var(--s5);
  }
  .pol .b {
    margin-left: auto;
  }
</style>
