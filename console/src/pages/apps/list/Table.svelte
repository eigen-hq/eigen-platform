<script lang="ts">
  // The same apps as a list, with the facts side by side (E-552).
  import type { components } from "../../../lib/api/schema";
  import { purposeName } from "../../../lib/apps";
  import { mb } from "../../../lib/container";
  import { appBadge, appState, stuck } from "../../../lib/home";
  import { logoKeys, mark } from "../../../lib/logos";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Pulse from "../../../ds/viz/Pulse.svelte";

  type S = components["schemas"];
  type App = S["App"];
  let { apps, tasks, use, week }: { apps: App[]; tasks: S["Task"][]; use: Map<string, S["MappedApp"]["use"]>; week: Record<string, { use: number[] }> } = $props();
  const title = (a: App) => a.title || a.name;
  const host = (url?: string) => url?.replace(/^https?:\/\//, "").replace(/\/$/, "") ?? "";
</script>

<div class="ptab">
  <div class="th"><span></span><span>App</span><span>State</span><span class="q1">Address</span><span class="q2">Version</span><span class="q3">Memory</span><span class="q4">7 days</span><span></span></div>
  {#each apps as a (a.name)}
    {@const badge = appBadge(a, tasks)}
    {@const s = appState(a)}
    {@const p = a.named ? "" : purposeName(a.purpose?.capabilities, a.usedFor)}
    {@const u = use.get(a.name)}
    <div class="r">
      <AppIcon title={title(a)} mark={mark(logoKeys(a))} state={badge} size={32} />
      <span class="nm"><a class="ov" href="/apps/{encodeURIComponent(a.name)}"><b>{p || title(a)}</b></a><small>{p ? title(a) : (a.named && a.usedFor) || a.name}</small></span>
      {#if badge === "work"}<span class="cflag warn"><i></i><span>The agent is repairing it</span></span>
      {:else if badge === "new"}<span class="cflag warn"><i></i><span>The agent is setting it up</span></span>
      {:else}<span class="zs {stuck(a) ? "wait" : s.tone}"><i></i>{s.label}</span>{/if}
      <span class="q1 mu">{host(a.url) || "–"}</span>
      <span class="q2 num">{a.runningVersion || a.version}</span>
      <span class="q3 num">{u?.memory === undefined ? "–" : mb(u.memory)}</span>
      <span class="q4">{#if week[a.name]?.use.length}<Pulse days={week[a.name]!.use} label="{title(a)}: requests on each of the last seven days" />{/if}</span>
      {#if a.url && !a.cutOff && a.phase !== "Paused"}<a class="pa-o" href={a.url} target="_blank" rel="noopener noreferrer" aria-label="Open {title(a)}" title="Open {title(a)}"><Icon name="go" size={13} /></a>{:else}<span class="pa-o off"></span>{/if}
    </div>
  {:else}
    <p class="no">No app matches.</p>
  {/each}
</div>

<style>
  .ptab {
    --cols: 36px minmax(120px, 1.5fr) minmax(130px, 1fr) minmax(120px, 1fr) 84px 110px 52px 32px;
  }
  .th,
  .r {
    display: grid;
    grid-template-columns: var(--cols);
    gap: 16px;
    align-items: center;
  }
  .th {
    font-size: var(--t-micro);
    font-weight: 600;
    color: var(--mute);
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    height: 34px;
  }
  .r {
    position: relative;
    min-height: 54px;
    font-size: var(--t-cap);
    border-top: 1px solid var(--hl);
    margin: 0 calc(var(--s3) * -1);
    padding: 0 var(--s3);
    border-radius: var(--r-md);
    transition: background var(--d1) var(--ease);
  }
  .r:hover,
  .r:focus-within {
    background: var(--tint-ink);
  }
  /* The name is the row's link; it covers the whole row. */
  .ov {
    min-width: 0;
    color: inherit;
    text-decoration: none;
    outline: 0;
  }
  .ov::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: var(--r-md);
  }
  .ov:focus-visible::after {
    box-shadow: 0 0 0 2px var(--ink);
  }
  .nm {
    min-width: 0;
    display: grid;
  }
  .nm b,
  .nm small,
  .mu {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nm b {
    display: block;
    font-weight: 600;
  }
  .nm small,
  .mu,
  .no {
    color: var(--mute);
  }
  .no {
    font-size: var(--t-sm);
  }
  .num {
    font-variant-numeric: tabular-nums;
    color: var(--t2);
    white-space: nowrap;
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    white-space: nowrap;
    color: var(--ink);
  }
  .zs i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
    flex: none;
  }
  .zs.wait i {
    background: var(--warn);
  }
  .zs.bad i {
    background: var(--bad);
  }
  .zs.none {
    color: var(--mute);
  }
  .zs.none i {
    background: var(--mute);
  }
  .pa-o {
    position: relative;
    z-index: 1;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    display: grid;
    place-items: center;
    color: var(--ink);
    opacity: 0;
    transition: opacity var(--d2) var(--ease), background var(--d2) var(--ease), color var(--d2) var(--ease);
  }
  .r:hover .pa-o:not(.off),
  .pa-o:focus-visible {
    opacity: 1;
  }
  .pa-o:hover,
  .pa-o:focus-visible {
    background: var(--ink);
    color: var(--bg-page);
  }
  .off {
    pointer-events: none;
  }
  @media (hover: none) {
    .pa-o:not(.off) {
      opacity: 1;
    }
  }
  @container sheet (max-width: 1249px) {
    .ptab {
      --cols: 36px minmax(120px, 1.5fr) minmax(130px, 1fr) minmax(120px, 1fr) 84px 110px 32px;
    }
    .q4 {
      display: none;
    }
  }
  @container sheet (max-width: 999px) {
    .ptab {
      --cols: 36px minmax(120px, 1.5fr) minmax(130px, 1fr) 84px 32px;
    }
    .q1,
    .q3 {
      display: none;
    }
  }
  @container sheet (max-width: 560px) {
    .ptab {
      --cols: 32px minmax(0, 1fr) auto;
    }
    .q2,
    .th,
    .pa-o {
      display: none;
    }
  }
</style>
