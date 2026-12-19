<script lang="ts">
  // One way outside (E-512): the app, the place it asked for, and how often
  // on each day. An admin says it is expected, asks why, or has the agent
  // close just this one.
  import { api, must } from "../../../lib/api/client";
  import { hostLogo, lookupWords } from "../../../lib/boundary";
  import { mark } from "../../../lib/logos";
  import { failureAsk } from "../../../lib/task";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import { ask } from "../../../shell/ask.svelte";
  import type { AppPage } from "./page.svelte";
  import Wires from "../../../ds/viz/Wires.svelte";
  import Bars from "./Bars.svelte";

  let { s }: { s: AppPage } = $props();
  const h = $derived(s.bound?.hosts.find((x) => x.host === s.way));
  const logo = $derived(h ? mark(hostLogo(h.host)) : undefined);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  async function expect(on: boolean) {
    if (busy || !h) return;
    busy = true;
    failed = null;
    try {
      const was = s.bound!.expected;
      must(await api.PUT("/v0/apps/{name}/expected-hosts", { params: { path: { name: s.name } }, body: { hosts: on ? [...was, h.host] : was.filter((x) => x !== h.host) } }));
      await s.slow();
    } catch (e) {
      failed = e;
    }
    busy = false;
  }
  // The name came from the app's own lookups, so it goes along as data.
  function tell(lead: string, close: string) {
    const host = s.way;
    s.close();
    ask.open(failureAsk([lead], host, close), `the app ${s.name}`, true);
  }
</script>

{#if h}
  <div class="rt">
    <Wires wires={[{ from: "app", to: "there", state: h.refused ? "cut" : "works", dashed: true }]} />
    <span class="a" data-at="app"><AppIcon title={s.title} mark={s.mark} size={36} /><span><b>{s.title}</b><small>in your house</small></span></span>
    <span class="b2" data-at="there">{#if logo}<AppIcon title={h.host} mark={logo} size={36} />{:else}<span class="mt neu"><Icon name="globe" /></span>{/if}<span><b>{h.host}</b><small>{h.refused ? "refused: it may not go there" : "outside your house"}</small></span></span>
  </div>
  <section class="ax-pic">
    <div class="ds-b first"><b>{h.refused ? "It tried, and I did not let it" : h.new ? "This one is new" : h.expected ? "You said this is expected" : "A way it uses regularly"}</b><span title={lookupWords(h)}>{(h.lookups || h.refused).toLocaleString("en")} {(h.lookups || h.refused) === 1 ? "time" : "times"}, last {ago(h.last)}, first {ago(h.first)}</span></div>
    <Bars days={h.days} label="How often {s.title} asked for {h.host} on each of the last seven days" />
  </section>
  {#if failed}<Failure error={failed} doing="marking a place {s.title} goes to as expected" />{/if}
  <div class="ax-acts gap">
    {#if s.admin}
      <button class="b" class:p={h.new} disabled={busy} onclick={() => expect(!h.expected)}>{h.expected ? "No longer expected" : "That is expected"}</button>
      {#if ask.can}
        <button class="b" onclick={() => tell(`The app ${s.name} connects to the outside place named below.`, "Why does it go there, and is that fine?")}>Why does it go there?</button>
        {#if !h.refused}<button class="b" onclick={() => tell(`The app ${s.name} connects to the outside place named below.`, "Stop it from reaching this place, and keep its other ways open. Check first what stops working.")}>Close only this way</button>{/if}
      {/if}
    {/if}
    <button class="lk" onclick={() => s.show("outside")}>All it may reach ›</button>
    <span class="enc" title="I see where it goes, not what it sends"><Icon name="lock" size={12} />Encrypted: I see where it goes, not what</span>
  </div>
{:else}<p class="ax-note">{s.title} has not asked for {s.way} in the last seven days.</p>{/if}

<style>
  .ds-b b {
    font-size: var(--t-lead);
  }
  .gap {
    margin-top: var(--s3);
    gap: 8px;
  }
  .enc {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-left: auto;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .rt {
    position: relative;
    display: flex;
    flex-wrap: nowrap;
    align-items: center;
    justify-content: space-between;
    gap: 36px clamp(40px, 12cqw, 120px);
    margin: 0 0 12px;
  }
  .a,
  .b2 {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    min-width: 0;
  }
  .a {
    flex: none;
    background: var(--bg-page);
  }
  .b2 {
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .rt span > span {
    display: grid;
    min-width: 0;
  }
  .rt b {
    font-size: var(--t-sm);
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .rt small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .mt {
    width: 36px;
    height: 36px;
    flex: none;
  }
  @container sheet (max-width: 480px) {
    .rt {
      flex-direction: column;
      align-items: stretch;
    }
  }
</style>
