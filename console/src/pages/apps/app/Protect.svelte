<script lang="ts">
  // What protects an app (E-578), as layers side by side: the packages in
  // it, the internet, its keys, and who watches it while it runs. A layer
  // that needs a look says so; each opens what is behind it.
  import { took } from "../../../lib/apps";
  import { clean, MALWARE, openFinds } from "../../../lib/malware";
  import { needsYou } from "../../../lib/sensor";
  import { word } from "../../../lib/soul";
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Section from "../../../ds/page/Section.svelte";
  import Outages from "../../../ds/viz/Outages.svelte";
  import Limits from "./Limits.svelte";
  import type { AppPage } from "./page.svelte";
  import Scan from "./Scan.svelte";

  let { s, wide = false }: { s: AppPage; wide?: boolean } = $props();
  const app = $derived(s.app!);
  const check = $derived(app.malware);
  const finds = $derived(openFinds(check).length);
  const fresh = $derived(s.bound?.hosts.filter((h) => h.new).length ?? 0);
  const tried = $derived(s.bound?.hosts.filter((h) => h.refused).length ?? 0);
  const alerts = $derived(s.sensor?.alerts.filter(needsYou).length ?? 0);
  type Layer = { icon: IconName; title: string; note: string; ok: string; bad?: boolean; warn?: boolean; open?: () => void; href?: string };
  const layers = $derived<Layer[]>([
    check
      ? { icon: "shield", title: "Packages", note: `${check.packages.toLocaleString("en")} checked, ${ago(check.at)}`, ok: finds ? `${plural(finds, "is", "are")} malicious` : clean(check).tone === "ok" ? "none is malicious" : "not all could be read", bad: finds > 0, warn: clean(check).tone !== "ok", href: s.admin ? MALWARE : undefined }
      : { icon: "shield", title: "Packages", note: "not checked yet", ok: "I check them once it runs", warn: true },
    ...(app.copyOf ? [] : [{ icon: "globe" as const, title: "Internet", note: app.cutOff ? "cut off" : s.online ? "open" : "closed", ok: fresh ? `${plural(fresh, "new place", "new places")} this week` : tried ? `it tried ${plural(tried, "place")}` : s.online ? "nothing unusual" : "as you set it", warn: fresh > 0, open: () => s.show("outside") }]),
    ...(app.credentials.length ? [{ icon: "key" as const, title: "Keys", note: `${app.credentials.filter((c) => c.set).length} of ${app.credentials.length} set`, ok: s.missing.length ? `${plural(s.missing.length, "is", "are")} missing` : "locked away in the cell", bad: s.missing.length > 0, open: () => s.show("keys") }] : []),
    ...(app.owner
      ? [{ icon: "lock" as const, title: "Sandbox", note: "apart from the company's apps", ok: "it reaches none of them" }]
      : s.sensor
        ? [{ icon: "eye" as const, title: "Watched", note: s.sensor.watched < s.sensor.machines ? `on ${s.sensor.watched} of ${s.sensor.machines} machines` : "while it runs, day and night", ok: alerts ? `${plural(alerts, "thing")} to look at` : "does only its work", bad: alerts > 0, href: "/malware" }]
        : []),
  ]);
  const off = $derived(layers.filter((l) => l.bad));
  const down = $derived(s.week ? s.week.down.reduce((n, x) => n + x, 0) : 0);
  const statement = $derived(app.cutOff ? "Cut off, until it is clean" : off.length ? `${off.length === 1 ? `${off[0]!.title}: ${off[0]!.ok}` : `${off.length} layers need a look`}` : fresh ? `It goes to ${word(fresh)} new ${fresh === 1 ? "place" : "places"}` : check ? "Nothing suspicious" : "Not checked yet");
</script>

<Section icon="shield" title="Protection" {wide} {statement} caption="Each night I compare its packages with a list of known malicious ones. By day I watch what it does.">
  {#snippet link()}{#if s.sees}<a class="lk" href="/security">Security ›</a>{/if}{/snippet}
  <div class="lys" style:--n={layers.length === 4 && !wide ? 2 : layers.length}>
    {#each layers as l, i (l.title)}
      {#snippet inside()}<Icon name={l.icon} /><b>{l.title}</b><small>{l.note}</small><span class="okm" class:bad={l.bad} class:warn={l.warn && !l.bad}>{#if l.bad || l.warn}<i></i>{:else}<Icon name="check" size={13} />{/if}{l.ok}</span>{/snippet}
      {#if l.open}<button type="button" class="ly kb" style:--j={i} onclick={l.open}>{@render inside()}</button>
      {:else if l.href}<a class="ly kb" style:--j={i} href={l.href}>{@render inside()}</a>
      {:else}<span class="ly" style:--j={i}>{@render inside()}</span>{/if}
    {/each}
  </div>
  {#if s.week && app.url}
    <div class="wk">
      <Outages days={s.week.down.map((n, i) => ({ bad: n > 0, title: `${i === 6 ? "Today" : i === 5 ? "Yesterday" : `${6 - i} days ago`}: ${n > 0 ? `${took(n)} without answers` : "answered"}` }))} label="The last seven days, today on the right: a hollow stroke is a day with an outage" />
      <p class="small">{down ? `${took(down).replace(/^./, (x) => x.toUpperCase())} without answers in seven days.` : "It answered all week."}</p>
    </div>
  {/if}
  {#if !app.cutOff}<Limits {check} line="What the nightly check looks at" />{/if}
  {#if s.admin && s.needs.malwareScan === true}<Scan app={app.name} />{/if}
</Section>

<style>
  .lys {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: 8px;
    margin-bottom: 8px;
  }
  .ly {
    display: grid;
    align-content: start;
    justify-items: start;
    gap: 2px;
    min-width: 0;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-align: left;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
    animation: popin 0.4s calc(0.15s + var(--j) * 60ms) var(--ease) both;
  }
  .ly.kb:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .ly > :global(svg) {
    margin-bottom: 8px;
    color: var(--mute);
  }
  .ly b {
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .ly small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .okm {
    margin-top: 8px;
    white-space: normal;
  }
  .okm :global(svg) {
    color: var(--ok);
    flex: none;
  }
  .okm i {
    width: 7px;
    height: 7px;
    margin-right: 4px;
    border-radius: 50%;
    background: var(--warn);
    flex: none;
  }
  .okm.bad {
    color: var(--bad);
    font-weight: 500;
  }
  .okm.bad i {
    background: var(--bad);
  }
  .lys ~ :global(.prow.sr) {
    margin: 0 -12px;
  }
  .wk {
    margin-top: 16px;
  }
  @container sec (max-width: 380px) {
    .lys {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .ly {
      padding: 12px;
    }
  }
</style>
