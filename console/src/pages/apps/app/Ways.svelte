<script lang="ts">
  // How people get to an app (E-578): its address, the devices it opens on
  // as things to press, and the door in front of it with who it looks at.
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Section from "../../../ds/page/Section.svelte";
  import Code from "../../../ds/viz/Code.svelte";
  import Wires from "../../../ds/viz/Wires.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const comes = $derived((s.rules?.rules ?? []).filter((r) => r.direction !== "out"));
  const ruled = $derived(comes.some((r) => r.effect === "deny" || (!r.path && (r.effect === "allow" || r.effect === "signIn"))));
  const statement = $derived(
    !app.url
      ? app.ports.length ? `Reached on ${plural(app.ports.length, "port")} of its own` : s.block ? "Only other apps reach it" : "It works for the other apps"
      : app.cutOff
        ? "Opens for nobody now"
        : ruled
          ? "Opens where your rules allow"
          : app.open
            ? "Open to anyone"
            : app.reach === "network" ? "Only from your company's network" : app.reach === "signedIn" ? "Opens once signed in" : "Opens from anywhere",
  );
  const date = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "long" });
  const rules = $derived(s.rules?.rules?.length ?? s.bound?.rules ?? 0);
  // Who the door looks at: what its rules name, else what the app's reach says.
  const from = $derived.by((): IconName[] => {
    const m = comes.flatMap((r) => r.when ?? []);
    const named: IconName[] = [...(m.some((x) => x.countries?.length) ? ["map" as const] : []), ...(m.some((x) => x.places?.length || x.addresses?.length) ? ["home" as const] : []), ...(m.some((x) => x.network || x.mesh) ? ["lan" as const] : []), ...(m.some((x) => x.people?.length || x.groups?.length || x.signedIn) ? ["team" as const] : [])];
    return named.length ? named : [app.reach === "network" ? "lan" : "globe"];
  });
  let cert = $state(false);
  const goes = $derived(app.cutOff ? "cut" : s.up ? "works" : "rest");
</script>

<Section icon="globe" title="How you get there" {statement}>
  {#snippet link()}{#if app.url || app.ports.length || (s.admin && !s.block && !app.owner)}<button class="lk" onclick={() => s.show("address")}>Addresses ›</button>{/if}{/snippet}
  {#if app.url}
    <div class="ad">
      {#if s.cert?.notAfter && !s.certWait}<button class="lo" class:late={s.cert.late} aria-expanded={cert} aria-label="Its certificate: {s.cert.late ? 'late to renew' : 'valid'}" title="Encrypted" onclick={() => (cert = !cert)}><Icon name="lock" size={15} /></button>{:else}<span class="lo" class:late={!!s.certWait}><Icon name="lock" size={15} /></span>{/if}
      <b>{s.host}</b>
      <button class="cpy" onclick={() => s.copy(app.url!)}><Icon name={s.copied === app.url ? "check" : "copy"} size={14} />{s.copied === app.url ? "Copied" : "Copy"}</button>
    </div>
    {#if s.certWait}<p class="small ce">Certificate: {s.certWait === "being issued" ? "on its way, usually within a minute" : s.certWait}.</p>
    {:else if s.cert?.notAfter && (cert || s.cert.late)}<p class="small ce">Encrypted. The certificate holds until {date(s.cert.notAfter)} {s.cert.late ? "and is late to renew" : "and renews by itself"}.</p>{/if}
    <div class="dv">
      <a class="d" href={app.url} target="_blank" rel="noopener noreferrer"><span class="br" aria-hidden="true"><u><i></i><i></i><i></i></u><AppIcon title={s.title} mark={s.mark} size={38} /></span><b>Browser</b></a>
      <button type="button" class="d" onclick={() => s.show("devices")}><span class="ph"><Code text={app.url} size={96} /></span><b>On the phone</b></button>
      {#if app.downloads.some((d) => d.platform === "desktop") || app.clients.length}
        <button type="button" class="d" onclick={() => s.show("devices")}><span class="pc" aria-hidden="true"><AppIcon title={s.title} mark={s.mark} size={38} /></span><b>On a computer</b></button>
      {/if}
    </div>
  {/if}
  {#if s.attack}
    <button type="button" class="door atk" onclick={() => s.show("door")}><Wires wires={[{ from: "from", to: "lock", state: goes }, { from: "lock", to: "app", state: goes === "cut" ? "rest" : goes }]} /><span class="o" data-at="from"><Icon name="globe" size={18} /><Icon name="robot" size={18} /></span><span class="g"><span data-at="lock"><Icon name="shield" size={15} /></span></span><span class="to" data-at="app"><AppIcon title={s.title} mark={s.mark} size={28} /></span><span class="t"><b>Under attack</b><small>Every browser is checked until {new Date(s.attack.until).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}, since {ago(s.attack.since)}</small></span></button>
  {:else if s.sees && s.ruled && (app.url || app.ports.length)}
    <button type="button" class="door" onclick={() => s.show("door")}><Wires wires={[{ from: "from", to: "lock", state: goes }, { from: "lock", to: "app", state: goes === "cut" ? "rest" : goes }]} /><span class="o" data-at="from">{#each from as f (f)}<Icon name={f} size={18} />{/each}</span><span class="g"><span data-at="lock"><Icon name={app.cutOff ? "x" : app.open || app.reach === "network" ? "arrow" : "lock"} size={14} /></span></span><span class="to" data-at="app"><AppIcon title={s.title} mark={s.mark} size={28} /></span><span class="t"><b>The door ›</b>{#if rules}<small>{plural(rules, "rule")}</small>{/if}</span></button>
  {/if}
  {#if !app.url && app.ports.length}<div class="ax-pills">{#each app.ports as p (p.name)}<button class="ax-pill" onclick={() => s.show("address")}><Icon name="net" size={15} />{p.name}</button>{/each}</div>{/if}
</Section>

<style>
  .ad {
    display: flex;
    align-items: center;
    gap: 4px;
    min-height: 44px;
    padding: 4px 5px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
  }
  .ad b {
    flex: 1;
    min-width: 0;
    font-size: var(--t-body);
    font-weight: 600;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .lo {
    display: grid;
    place-items: center;
    width: 34px;
    height: 34px;
    flex: none;
    padding: 0;
    border-radius: 50%;
    background: none;
    color: var(--ok);
  }
  button.lo:hover {
    background: var(--tint2);
  }
  .lo.late {
    color: var(--warn-ink);
  }
  .cpy {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex: none;
    height: 34px;
    padding: 0 14px;
    border-radius: var(--r-pill);
    background: var(--surface);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .cpy:hover {
    background: var(--tint2);
  }
  .ce {
    margin: 8px 16px 0;
  }
  .dv {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(104px, 1fr));
    gap: 8px;
    margin-top: 8px;
  }
  .d {
    display: grid;
    grid-template-rows: 124px auto;
    justify-items: center;
    align-items: center;
    gap: 8px;
    min-width: 0;
    padding: 12px 8px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .d:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .d b {
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .br,
  .pc,
  .ph {
    display: grid;
    place-items: center;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
    transition: box-shadow var(--d1) var(--ease);
  }
  .d:hover :is(.br, .pc, .ph) {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .br {
    grid-template-rows: 16px 1fr;
    width: 112px;
    height: 90px;
    border-radius: 10px;
  }
  .br u {
    display: flex;
    align-items: center;
    gap: 4px;
    width: 100%;
    height: 100%;
    padding: 0 8px;
    border-bottom: 1.5px solid var(--hl3);
    text-decoration: none;
  }
  .br i {
    width: 4px;
    height: 4px;
    border-radius: 50%;
    background: var(--mute);
  }
  .ph {
    position: relative;
    padding: 9px 6px 13px;
    border-radius: 14px;
  }
  .ph::after {
    content: "";
    position: absolute;
    bottom: 5px;
    width: 22px;
    height: 3px;
    border-radius: 2px;
    background: var(--hl3);
  }
  .pc {
    position: relative;
    width: 116px;
    height: 78px;
    margin-bottom: 14px;
    border-radius: 10px;
  }
  .pc::after {
    content: "";
    position: absolute;
    top: 100%;
    width: 46px;
    height: 11px;
    border-bottom: 2px solid var(--hl3);
    background: linear-gradient(var(--hl3), var(--hl3)) 50% 0 / 2px 100% no-repeat;
  }
  /* Who comes, the wall with its lock, the app behind it. */
  .door {
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(46px, 1fr) auto auto;
    align-items: center;
    width: 100%;
    margin-top: 8px;
    padding: 0 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .door:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .o {
    display: flex;
    gap: 8px;
    padding-right: 8px;
  }
  .to {
    display: grid;
    padding-left: 6px;
  }
  .g {
    position: relative;
    display: grid;
    place-items: center;
    align-self: stretch;
    min-height: 56px;
    background: linear-gradient(transparent, var(--ink), transparent) 50% 0 / 2px 100% no-repeat;
  }
  .g > span {
    display: grid;
  }
  .g :global(svg) {
    padding: 6px;
    box-sizing: content-box;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .t {
    display: grid;
    padding-left: 16px;
    min-width: 0;
  }
  .t b {
    font-size: var(--t-sm);
    line-height: 1.35;
    white-space: nowrap;
  }
  .t small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .atk .g {
    background-image: linear-gradient(transparent, var(--warn), transparent);
  }
  .atk .g :global(svg) {
    background: var(--warn);
  }
  @container sec (max-width: 360px) {
    .door {
      grid-template-columns: auto minmax(46px, 1fr) auto;
      padding-bottom: 12px;
    }
    .t {
      grid-column: 1 / -1;
      padding: 4px 0 0;
    }
  }
</style>
