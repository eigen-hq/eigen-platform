<script lang="ts">
  // What stands behind one layer of protection: who or what is open, the
  // one thing to do about it, and the way to everything else.
  import type { components } from "../../lib/api/schema";
  import { edgeToday, type Behind, type Key, type Layer } from "../../lib/layers";
  import type { Mark } from "../../lib/logos";
  import { badPackages, MALWARE, scannerSaid } from "../../lib/malware";
  import { gaps, settingsOf } from "../../lib/protections";
  import { headline as alertLine, needsYou, verdictLine, type Alert } from "../../lib/sensor";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Folk from "../../ds/viz/Folk.svelte";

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
    lagging,
    logo,
    second,
    onguards,
    onkept,
    onalert,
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
    lagging?: Behind[];
    logo: (app: string) => Mark | undefined;
    /** Requiring the second factor: its state and the call. */
    second: { busy: boolean; done?: string; failed?: { error: unknown; again: () => void }; run: () => void };
    onguards: () => void;
    onkept: () => void;
    onalert: (a: Alert) => void;
  } = $props();

  const key = $derived<Key>(layer.key);
  const missing = $derived((security?.noSecondFactor ?? []).flatMap((n) => users?.filter((u) => u.username === n && u.active && !u.machine) ?? []));
  const open = $derived(protection ? gaps(settingsOf(protection)) : []);
  const infected = $derived((malware?.apps ?? []).filter((a) => (a.malware?.open ?? 0) > 0));
  const alerts = $derived((sensor?.alerts ?? []).filter((a) => a.state === "sorting" || needsYou(a)));
  const held = $derived((quarantine?.finds ?? []).filter((f) => f.state === "held"));
</script>

<div class="lm">
  {#if key === "second" && security}
    {#if missing.length}
      <Folk who={missing.map((u) => ({ key: u.username, name: u.name || u.username, note: "password only", tone: "warn" as const, href: `/team/${encodeURIComponent(u.username)}` }))} />
    {/if}
    <p>With a second factor, a stolen password alone gets nobody in.</p>
    {#if policy?.secondFactorRequired}
      <p class="did"><Icon name="check" size={14} /><span>Required for everyone: who has none sets it up at their next sign-in.</span></p>
    {:else if admin && policy}
      {#if second.done}<p class="did"><Icon name="check" size={14} /><span>{second.done}</span></p>{:else}
        {#if second.failed}<Failure error={second.failed.error} onretry={second.failed.again} />{/if}
        <div class="acts"><button type="button" class="b p" disabled={second.busy} onclick={second.run}>Ask everyone for it at their next sign-in</button></div>
      {/if}
    {/if}
  {:else if key === "edge" && protection}
    {@const t = edgeToday(protection)}
    <p>Whoever guesses passwords or looks for weak spots is refused for 4 hours. {t.refused ? `${t.refused.toLocaleString("en")} requests that came too fast were turned away in the last day.` : ""}</p>
    {#each open as g (g.key)}<p class="gap"><b>{g.label}: off.</b> {g.risk}</p>{/each}
    {#each t.unknown as w (w)}<p>{w}</p>{/each}
    <div class="acts">
      <button type="button" class="b" class:p={admin && open.length} onclick={onguards}>{admin ? "Switch and tune" : "Every protection"}</button>
      <button type="button" class="b" onclick={onkept}>{t.banned ? `${plural(t.banned, "address", "addresses")} kept out now` : "Who is kept out"}</button>
    </div>
    <a class="lk" href="/in-and-out">Who gets in and what leaves ›</a>
  {:else if key === "sensor" && sensor}
    <p>I watch what each app starts and opens while it runs. An app that does what only an attacker does is cut off at once.</p>
    {#each alerts.slice(0, 3) as a (a.name)}
      <Row title={alertLine(a)} note={verdictLine(a)}>
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state={needsYou(a) ? "need" : "work"} size={32} />{/snippet}
        {#snippet trail()}<button type="button" class="b" onclick={() => onalert(a)}>What it did</button>{/snippet}
      </Row>
    {/each}
    {#if admin}<a class="lk" href={MALWARE}>All alerts ›</a>{/if}
  {:else if key === "files" && quarantine}
    {@const s = scannerSaid(quarantine.scanner, (iso) => ago(iso))}
    <p><b>{s.title}.</b> {s.text}</p>
    {#each held.slice(0, 3) as f (f.id)}
      <Row icon={f.kind === "mail" ? "mail" : "files"} title={f.kind === "mail" ? (f.subject ?? "A mail") : (f.path ?? f.files[0]?.name ?? "A file")} note="{f.title ?? f.app ?? (f.kind === 'mail' ? 'mail' : 'a file')} · held {ago(f.at)}" href={admin ? MALWARE : undefined} />
    {/each}
    {#if admin}<a class="lk" href={MALWARE}>Held files and mail ›</a>{/if}
  {:else if key === "packages" && malware}
    {#each infected as a (a.app)}
      <Row title={a.title} note={badPackages(a.malware?.open ?? 0)} href="/apps/{encodeURIComponent(a.app)}">
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state="need" size={32} />{/snippet}
      </Row>
    {/each}
    <p>Every part your apps are built from is compared with a list of parts known to be harmful{malware.index.refreshed ? `, last refreshed ${ago(malware.index.refreshed)}` : ""}.</p>
    {#if admin}<a class="lk" href={MALWARE}>Malware protection ›</a>{/if}
  {:else if key === "updates" && lagging}
    {#if lagging.length}<Folk who={lagging.map((b) => ({ key: b.app, name: b.title, note: b.tried ? "went back once" : b.auto ? "next window" : "holds its version", kind: "app" as const, mark: logo(b.app), href: `/apps/${encodeURIComponent(b.app)}` }))} />{/if}
    <p>Old versions are the most common way in. Each update takes a backup first and goes back by itself if the app is not healthy afterwards.</p>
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
  .did {
    display: flex;
    gap: 8px;
  }
  .did :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .lk {
    font-size: var(--t-sm);
  }
</style>
