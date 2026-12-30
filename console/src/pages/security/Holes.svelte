<script lang="ts">
  // One app's known holes (E-606), one click below the picture: what to do
  // about them first, the serious ones with the version that fixes each,
  // the minor ones on request, and the scan's facts for technicians.
  import { api, must } from "../../lib/api/client";
  import { plural } from "../../lib/text";
  import { ago, day } from "../../lib/time";
  import { blind, count, countsSaid, holesSaid, imageName, serious, SEVERITY, total, type Check, type Vuln } from "../../lib/vulns";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Glance from "../../ds/page/Glance.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import HoleLights from "../../ds/viz/HoleLights.svelte";

  let { app, title, check, takesUpdates, admin, onupdate }: { app: string; title: string; check?: Check; takesUpdates: boolean; admin: boolean; /** Opens the app's update; without it the row links to the app. */ onupdate?: () => void } = $props();

  let all = $state(false);
  let list = $state<Vuln[]>();
  let limits = $state("");
  let failed = $state<unknown>();
  let tries = $state(0);
  let whole = $state(false);
  $effect(() => {
    void tries;
    const min = all ? "low" : "high";
    failed = undefined;
    api.GET("/v0/vulnerabilities", { params: { query: { app, min } } }).then(must).then(
      (v) => ((list = v.apps[0]?.vulnerabilities ?? []), (limits = v.limits)),
      (e: unknown) => (failed = e),
    );
  });
  const said = $derived(holesSaid(check, takesUpdates, title));
  const shown = $derived(whole ? (list ?? []) : (list ?? []).slice(0, 25));
  const minor = $derived(total(check?.counts) - serious(check?.counts));
  const multi = $derived((check?.images ?? []).length > 1);
  const unread = $derived((check?.images ?? []).filter((i) => i.unread));
  const none = $derived(blind(check));
  const pkgs = (v: Vuln) => {
    const p = v.packages[0]!;
    const others = new Set(v.packages.map((x) => x.name)).size - 1;
    const name = `${p.name}${others ? ` and ${plural(others, "more")}` : ""}`;
    return p.fixed ? `${name} ${p.installed}, fixed in ${p.fixed}` : `${name} ${p.installed}, no fix yet`;
  };
</script>

<div class="ho" class:act={said.act === "update"}>
  <Glance says={said.text ? `${said.title}. ${said.text}` : `${said.title}.`}>
    {#snippet pic()}
      {#if check && !none}
        <div class="pic">
          <HoleLights critical={count(check.counts, "critical")} high={count(check.counts, "high")} fixCritical={count(check.fixable, "critical")} fixHigh={count(check.fixable, "high")} act={said.act === "update"} max={120} label="{countsSaid(check.counts)} known; {countsSaid(check.fixable)} with a fix" />
          <p class="key"><span><i class="lit"></i>a newer package fixes it</span><span><i></i>no fix yet</span><span><i class="big"></i>critical</span></p>
        </div>
      {/if}
    {/snippet}
    {#snippet acts()}
      {#if said.act === "update" && admin}
        {#if onupdate}<button type="button" class="b p" onclick={onupdate}>Update to {check?.update}</button>
        {:else}<a class="b p" href="/apps/{encodeURIComponent(app)}">Update {title}</a>{/if}
      {/if}
    {/snippet}
    {#each unread as i (i.image)}
      <Failure error={i.unread} doing="scanning {imageName(i.image)}, an image of {title}" />
    {/each}
    {#snippet more()}
      {#if none}
        <!-- Nothing was scanned: the failures above say why. -->
      {:else if failed}
        <Failure error={failed} doing="loading the known vulnerabilities of {title}" onretry={() => tries++} />
      {:else if !list}
        <p class="quiet">Loading the vulnerabilities...</p>
      {:else}
    {#if list.length}
      <ul>
        {#each shown as v (v.id)}
          <li class:crit={v.severity === "critical"}>
            <i class:lit={v.fixable} class:big={v.severity === "critical"} title={SEVERITY[v.severity]}></i>
            <div>
              <b>{v.title || v.id}</b>
              <span class="pk">{SEVERITY[v.severity]} · {pkgs(v)}{multi && v.packages[0]?.image ? ` · ${imageName(v.packages[0].image)}` : ""}</span>
            </div>
            <a class="id" href="https://osv.dev/vulnerability/{encodeURIComponent(v.id)}" target="_blank" rel="noreferrer noopener">{v.id}</a>
          </li>
        {/each}
      </ul>
      {#if list.length > shown.length}<button type="button" class="lk" onclick={() => (whole = true)}>Show all {list.length.toLocaleString("en")} ›</button>{/if}
    {:else if !all}
      <p class="quiet"><Icon name="check" size={14} />No critical or high vulnerability is known.</p>
    {/if}
    {#if minor > 0 && !all}<button type="button" class="lk" onclick={() => ((all = true), (whole = false))}>Also the {plural(minor, "minor one")} ›</button>{/if}
      {/if}
      {#if check}
    <Tech
      cells={[
        ["Scanned", ago(check.at)],
        ...(check.database ? [["Database of", day(check.database)] as [string, string]] : []),
        ["Known", `${total(check.counts).toLocaleString("en")}: ${countsSaid(check.counts, ["critical", "high", "medium", "low", "unknown"])}`],
        ["With a fix", countsSaid(check.fixable, ["critical", "high", "medium", "low", "unknown"])],
        ...(check.images ?? []).map((i) => [imageName(i.image), i.unread ? "not scanned" : `${i.os ? `${i.os}, ` : ""}${total(i.counts)} known`] as [string, string]),
      ]}
    />
      {/if}
      {#if limits}<p class="quiet small">{limits}</p>{/if}
    {/snippet}
  </Glance>
</div>

<style>
  .ho {
    display: grid;
    gap: var(--s4);
  }
  .pic {
    display: grid;
    gap: var(--s4);
    padding: var(--s5) var(--s4) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  a.b.p {
    color: var(--on-primary);
  }
  .key {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .key span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  i {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 22%, transparent);
  }
  i.big {
    width: 11px;
    height: 11px;
  }
  i.lit {
    background: var(--ink);
  }
  :global(:root[data-lv]) i.lit {
    background: radial-gradient(circle at 40% 35%, var(--g1), var(--g2));
  }
  :global(:root) .act i.lit {
    background: var(--warn);
  }
  ul {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 14px minmax(0, 1fr) auto;
    align-items: baseline;
    gap: 2px 10px;
    padding: 9px 0;
    border-top: 1px solid var(--line);
  }
  li > i {
    align-self: center;
    justify-self: center;
  }
  li b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 500;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .pk {
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .id {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: var(--t-cap);
    white-space: nowrap;
  }
  .quiet {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .small {
    font-size: var(--t-cap);
  }
  .lk {
    justify-self: start;
    font-size: var(--t-sm);
  }
  @container sheet (max-width: 520px) {
    li {
      grid-template-columns: 14px minmax(0, 1fr);
    }
    .id {
      grid-column: 2;
    }
  }
</style>
