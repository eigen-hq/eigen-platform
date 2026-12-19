<script lang="ts">
  // What protects an app (E-578): every package in it as a dot the nightly
  // check went over, and the layers around it: the way out, its keys, who
  // watches it. A part that needs a look says so; each opens what is behind.
  import { clean, MALWARE, openFinds, UNCHECKED } from "../../../lib/malware";
  import { needsYou } from "../../../lib/sensor";
  import { word } from "../../../lib/soul";
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Dots from "../../../ds/viz/Dots.svelte";
  import Limits from "./Limits.svelte";
  import type { AppPage } from "./page.svelte";
  import Scan from "./Scan.svelte";

  let { s, wide = false }: { s: AppPage; wide?: boolean } = $props();
  const app = $derived(s.app!);
  const check = $derived(app.malware);
  const finds = $derived(openFinds(check).length);
  const found = $derived(check ? clean(check) : undefined);
  const fresh = $derived(s.bound?.hosts.filter((h) => h.new).length ?? 0);
  const tried = $derived(s.bound?.hosts.filter((h) => h.refused).length ?? 0);
  const alerts = $derived(s.sensor?.alerts.filter(needsYou).length ?? 0);
  const out = $derived(!app.cutOff && s.online);
  const part = $derived(!!s.sensor && s.sensor.watched < s.sensor.machines);
  const looks = $derived([finds ? `${plural(finds, "package is", "packages are")} malicious` : "", s.missing.length ? `${plural(s.missing.length, "key is", "keys are")} missing` : "", alerts && !app.owner ? `${plural(alerts, "thing")} to look at` : ""].filter(Boolean));
  const statement = $derived(app.cutOff ? "Cut off, until it is clean" : looks.length > 1 ? `${looks.length} layers need a look` : looks[0] ? looks[0]![0]!.toUpperCase() + looks[0]!.slice(1) : fresh ? `It goes to ${word(fresh)} new ${fresh === 1 ? "place" : "places"}` : check ? "Nothing suspicious" : "Not checked yet");
</script>

<Section icon="shield" title="Protection" {wide} {statement}>
  {#snippet link()}{#if s.sees}<a class="lk" href="/security">Security ›</a>{/if}{/snippet}
  {#if check}
    <svelte:element this={s.admin ? "a" : "div"} class="pk" href={s.admin ? MALWARE : undefined}>
      {#if check.packages}<Dots n={check.packages} bad={finds} label="{check.packages.toLocaleString('en')} packages, {finds ? `${finds} malicious` : 'none known as malicious'}" />{/if}
      <span class="pl"><b>{check.packages ? plural(check.packages, "package") : found!.text}</b><span class="okm" class:bad={finds > 0} class:warn={!finds && found!.tone !== "ok"}>{#if finds}{finds} malicious{:else if found!.tone === "ok"}<Icon name="check" size={13} />checked {ago(check.at)}{:else if check.packages}{check.index ? "not all could be read" : "not compared yet"}{/if}</span></span>
    </svelte:element>
  {:else}<div class="pk none" title={UNCHECKED}><Icon name="shield" size={18} />My next check looks at it</div>{/if}
  <div class="ax-lys">
    {#if !app.copyOf}
      <button type="button" class="ax-ly" class:warn={fresh > 0} onclick={() => s.show("outside")}>
        <i><AppIcon title={s.title} mark={s.mark} size={20} /><u class:cut={!out} class:go={out && s.up && !!s.week?.busy}></u><Icon name="globe" size={18} /></i><b>Internet</b><small>{app.cutOff ? "cut off" : fresh ? plural(fresh, "new place") : tried ? `${plural(tried, "place")} refused` : out ? "open" : "closed"}</small>
      </button>
    {/if}
    {#if app.credentials.length}
      <button type="button" class="ax-ly" class:bad={s.missing.length > 0} style:--j={1} onclick={() => s.show("keys")}><i>{#each app.credentials.slice(0, 5) as k (k.name)}<span class:no={!k.set}><Icon name="key" size={18} /></span>{/each}</i><b>Keys</b><small>{s.missing.length ? `${s.missing.length} missing` : `${app.credentials.filter((c) => c.set).length} of ${app.credentials.length} set`}</small></button>
    {/if}
    {#if app.owner}<span class="ax-ly" style:--j={2}><i><span class="box"><AppIcon title={s.title} mark={s.mark} size={18} /></span></i><b>On its own</b><small>reaches no other app</small></span>
    {:else if s.sensor}
      <a class="ax-ly" class:bad={alerts > 0} class:warn={!alerts && part} style:--j={2} href="/malware"><i><span class="eye" class:on={s.up}><Icon name="eye" size={20} /></span></i><b>Watched</b><small>{alerts ? `${alerts} to look at` : part ? `on ${s.sensor.watched} of ${s.sensor.machines} machines` : "day and night"}</small></a>
    {/if}
    {#if s.admin && s.needs.malwareScan === true}<Scan app={app.name} />{/if}
  </div>
  {#if !app.cutOff}<Limits {check} bare />{/if}
</Section>

<style>
  .pk {
    display: block;
    margin-bottom: 8px;
    padding: 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  a.pk:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .pk.none {
    display: flex;
    align-items: center;
    gap: 10px;
    background: none;
    border: 1px dashed var(--hl3);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .pl {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 2px 12px;
  }
  .pl:not(:first-child) {
    margin-top: 12px;
  }
  .pl b {
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .okm :global(svg) {
    color: var(--ok);
  }
  .okm.bad {
    color: var(--bad);
    font-weight: 500;
  }
  .okm.warn {
    color: var(--ink);
  }
  u {
    position: relative;
    flex: 1;
    max-width: 44px;
    height: 2px;
    background: var(--hl3);
  }
  u.go {
    background: repeating-linear-gradient(90deg, var(--ink) 0 6px, var(--hl3) 6px 10px) 0 0 / 10px 100%;
  }
  u.cut {
    background: linear-gradient(90deg, var(--hl3) 0 30%, transparent 30% 70%, var(--hl3) 70%);
  }
  u.cut::after {
    content: "";
    position: absolute;
    left: 50%;
    top: -7px;
    height: 16px;
    border-left: 2px solid var(--ink);
    transform: rotate(20deg);
  }
  .no {
    color: var(--bad);
    opacity: 0.7;
  }
  .box {
    display: grid;
    padding: 3px;
    border-radius: 8px;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .eye {
    display: grid;
  }
  .ax-ly :global(.tile) {
    box-shadow: none;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) u.go {
      animation: way 0.9s linear infinite;
    }
    :global(:root[data-lv]) .eye.on {
      animation: blink 5s 2s ease-in-out infinite;
    }
  }
  @keyframes way {
    to {
      background-position: 10px 0;
    }
  }
  @keyframes blink {
    0%,
    94%,
    100% {
      transform: none;
    }
    97% {
      transform: scaleY(0.1);
    }
  }
</style>
