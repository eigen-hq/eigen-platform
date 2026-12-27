<script lang="ts">
  // What stands behind one layer of protection: who or what is open, the
  // one thing to do about it, and the way to everything else.
  import type { components } from "../../lib/api/schema";
  import { edgeToday, type Behind, type Key, type Layer } from "../../lib/layers";
  import type { Mark } from "../../lib/logos";
  import { badPackages, heldName, MALWARE, scannerSaid } from "../../lib/malware";
  import { gaps, settingsOf } from "../../lib/protections";
  import { headline as alertLine, needsYou, type Alert } from "../../lib/sensor";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { ACT_ORDER, blind, count, countsSaid, holesSaid, serious, type ScanApp } from "../../lib/vulns";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Folk from "../../ds/viz/Folk.svelte";
  import HoleLights from "../../ds/viz/HoleLights.svelte";
  import Jar from "../../ds/viz/Jar.svelte";
  import Notice from "../../lib/ui/Notice.svelte";

  type S = components["schemas"];
  let {
    layer,
    admin,
    users,
    security,
    policy,
    protection,
    sensor,
    quarantine,
    malware,
    vulns,
    lagging,
    logo,
    second,
    onguards,
    onkept,
    onalert,
    onholes,
  }: {
    layer: Layer;
    admin: boolean;
    users?: S["User"][];
    security?: S["Security"];
    policy?: S["LoginPolicy"];
    protection?: S["Protection"];
    sensor?: S["Sensor"];
    quarantine?: S["Quarantine"];
    malware?: S["Malware"];
    vulns?: S["Vulnerabilities"];
    lagging?: Behind[];
    logo: (app: string) => Mark | undefined;
    /** Requiring the second factor: its state and the call. */
    second: { busy: boolean; done?: string; failed?: { error: unknown; again: () => void }; run: () => void };
    onguards: () => void;
    onkept: () => void;
    onalert: (a: Alert) => void;
    onholes: (a: ScanApp) => void;
  } = $props();

  const key = $derived<Key>(layer.key);
  const missing = $derived((security?.noSecondFactor ?? []).flatMap((n) => users?.filter((u) => u.username === n && u.active && !u.machine) ?? []));
  const open = $derived(protection ? gaps(settingsOf(protection)) : []);
  const infected = $derived((malware?.apps ?? []).filter((a) => (a.malware?.open ?? 0) > 0));
  const alerts = $derived((sensor?.alerts ?? []).filter((a) => a.state === "sorting" || needsYou(a)));
  const held = $derived((quarantine?.finds ?? []).filter((f) => f.state === "held"));
  // The apps with serious holes or an image not scanned, as the API orders them; the clean ones after.
  const scanned = $derived((vulns?.apps ?? []).filter((a) => a.check));
  const holed = $derived(
    scanned.filter((a) => serious(a.check!.counts) > 0 || a.check!.images?.some((i) => i.unread)).sort((x, y) => ACT_ORDER[holesSaid(x.check, x.takesUpdates, x.title).act] - ACT_ORDER[holesSaid(y.check, y.takesUpdates, y.title).act]),
  );
  let every = $state(false);
</script>

<div class="lm">
  {#if key === "second" && security}
    {#if missing.length}
      <Folk who={missing.map((u) => ({ key: u.username, name: u.name || u.username, note: "password only", tone: "warn" as const, href: `/team/${encodeURIComponent(u.username)}` }))} />
    {/if}
    {#if policy?.secondFactorRequired}
      <Notice>Asked for at the next sign-in</Notice>
    {:else if admin && policy}
      {#if second.done}<Notice>{second.done}</Notice>{:else}
        {#if second.failed}<Failure error={second.failed.error} onretry={second.failed.again} />{/if}
        <div class="acts"><button type="button" class="b p" disabled={second.busy} onclick={second.run}>Ask everyone for it</button></div>
      {/if}
    {/if}
  {:else if key === "edge" && protection}
    {@const t = edgeToday(protection)}
    {#each open as g (g.key)}<p class="gap"><b>{g.what}</b> {g.risk}</p>{/each}
    {#each t.unknown as w}<p>{w}</p>{/each}
    <div class="acts">
      <button type="button" class="b" class:p={admin && open.length} onclick={onguards}>{admin && open.length ? "Turn on the protection" : "The protections"}</button>
      <button type="button" class="b" onclick={onkept}>{t.banned ? `${plural(t.banned, "address", "addresses")} kept out now` : "Who is kept out"}</button>
    </div>
    <a class="lk" href="/in-and-out">Who gets in and what leaves ›</a>
  {:else if key === "sensor" && sensor}
    {#each alerts.slice(0, 3) as a (a.name)}
      <Row title={alertLine(a)}>
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state={needsYou(a) ? "need" : "work"} size={32} />{/snippet}
        {#snippet trail()}<button type="button" class="b" onclick={() => onalert(a)}>What it did</button>{/snippet}
      </Row>
    {/each}
    {#if admin}<a class="lk" href={MALWARE}>All alerts ›</a>{/if}
  {:else if key === "files" && quarantine}
    {@const s = scannerSaid(quarantine.scanner, (iso) => ago(iso))}
    {#if s.tone === "warn"}<p class="gap">{s.title}</p>{/if}
    {#if held.length}<div class="jars">{#each held.slice(0, 4) as f (f.id)}<a href={admin ? `${MALWARE}/${encodeURIComponent(f.id)}` : undefined} title={heldName(f)}><Jar seed={f.id} size={58} /><span>{heldName(f)}</span></a>{/each}</div>{/if}
    {#if admin}<a class="lk" href={MALWARE}>The whole shelf ›</a>{/if}
  {:else if key === "packages" && malware}
    {#each infected as a (a.app)}
      <Row title={a.title} note={badPackages(a.malware?.open ?? 0)} href="/apps/{encodeURIComponent(a.app)}">
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state="need" size={32} />{/snippet}
      </Row>
    {/each}
    {#if admin}<a class="lk" href={MALWARE}>Malware protection ›</a>{/if}
  {:else if key === "holes" && vulns}
    {#if vulns.database.error && vulns.database.stale}<p class="gap">I could not fetch the list of known vulnerabilities: {vulns.database.error}</p>{/if}
    {#each every ? holed : holed.slice(0, 5) as a (a.app)}
      {@const said = holesSaid(a.check, a.takesUpdates, a.title)}
      <button type="button" class="hrow" onclick={() => onholes(a)}>
        <AppIcon title={a.title} mark={logo(a.app)} state={said.act === "update" ? "need" : undefined} size={28} />
        <span class="ht"><b>{a.title}</b><small class:warn={said.tone === "warn"}>{said.title}</small></span>
        {#if !blind(a.check)}<HoleLights critical={count(a.check!.counts, "critical")} high={count(a.check!.counts, "high")} fixCritical={count(a.check!.fixable, "critical")} fixHigh={count(a.check!.fixable, "high")} act={said.act === "update"} max={24} label="{a.title}: {countsSaid(a.check!.counts)} known, {countsSaid(a.check!.fixable)} with a fix" />{/if}
      </button>
    {/each}
    {#if scanned.length > holed.length}<p>{holed.length ? (scanned.length - holed.length === 1 ? "The other app has no serious vulnerability known" : `The other ${scanned.length - holed.length} apps have no serious vulnerability known`) : scanned.length === 1 ? "The one app has no serious vulnerability known" : `None of the ${scanned.length} apps has a serious vulnerability known`}.</p>{/if}
    {#if holed.length > 5 && !every}<button type="button" class="lk" onclick={() => (every = true)}>{plural(holed.length - 5, "more app")} ›</button>{/if}
  {:else if key === "updates" && lagging}
    {#if lagging.length}<Folk who={lagging.map((b) => ({ key: b.app, name: b.title, note: b.tried ? "went back once" : b.auto ? "next window" : "holds its version", kind: "app" as const, mark: logo(b.app), href: `/apps/${encodeURIComponent(b.app)}` }))} />{/if}
    <a class="lk" href="/updates">Updates ›</a>
  {/if}
</div>

<style>
  .lm {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s3);
    justify-items: start;
  }
  .lm > :global(:is(.prow, .folk)) {
    width: 100%;
  }
  p {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
    max-width: 52ch;
    text-wrap: pretty;
  }
  .gap {
    padding-left: 12px;
    border-left: 2px solid var(--warn);
  }
  .jars {
    display: flex;
    flex-wrap: wrap;
    gap: 16px;
  }
  .jars a {
    display: grid;
    justify-items: center;
    gap: 8px;
    width: 96px;
    color: inherit;
    font-size: var(--t-cap);
    text-align: center;
    text-decoration: none;
    overflow-wrap: anywhere;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .lk {
    font-size: var(--t-sm);
  }
  .hrow {
    display: grid;
    grid-template-columns: auto minmax(0, 9rem) minmax(0, 1fr);
    align-items: center;
    gap: 10px 12px;
    width: 100%;
    padding: 6px 8px;
    margin: 0 -8px;
    border: 0;
    border-radius: var(--r-md);
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .hrow:hover {
    background: var(--bg-page);
  }
  .ht {
    display: grid;
    min-width: 0;
  }
  .ht b {
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .ht small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ht small.warn {
    color: var(--ink);
  }
  @container sheet (max-width: 520px) {
    .hrow {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .hrow :global(.hl) {
      grid-column: 1 / -1;
    }
  }
</style>
