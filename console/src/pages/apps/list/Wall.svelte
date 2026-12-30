<script lang="ts">
  // The apps as they lie on a phone (E-552, E-577): large icons, the most
  // used first, found by typing. The picture is alive where something
  // happens: an update runs around its icon, a repair and a setup carry the
  // agent's ring, a paused app breathes in its sleep. The line under them
  // tells about the one you point at: its people, its week, the way in.
  import type { components } from "../../../lib/api/schema";
  import { appsWith, purposeName, useLine } from "../../../lib/apps";
  import { deployState, given, phases, type Deploy } from "../../../lib/deploy";
  import { appBadge, appState, stuck } from "../../../lib/home";
  import { logoKeys, mark } from "../../../lib/logos";
  import { plural } from "../../../lib/text";
  import { ask } from "../../../shell/ask.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import { phone } from "../../../ds/phone.svelte";
  import { called } from "../../deploy/words";
  import Icon from "@cell/ui/Icon.svelte";
  import Pulse from "../../../ds/viz/Pulse.svelte";

  type S = components["schemas"];
  type App = S["App"];
  let {
    apps,
    tasks,
    use,
    week,
    arriving,
    find = "",
    admin = false,
  }: {
    /** In the order they lie there. */
    apps: App[];
    tasks: S["Task"][];
    use: Map<string, S["MappedApp"]["use"]>;
    /** Requests on each of the last seven days, by app. */
    week: Record<string, { use: number[] }>;
    arriving: Deploy[];
    /** What somebody types to find one. */
    find?: string;
    admin?: boolean;
    /** Opens "Your own app". */
  } = $props();

  const title = (a: App) => a.title || a.name;
  // A name the company gave it comes first (E-1336), and what it is for goes below.
  const name = (a: App) => (!a.named && purposeName(a.purpose?.capabilities, a.usedFor)) || title(a);
  const below = (a: App, over: string) => (over !== title(a) ? title(a) : a.named && a.usedFor !== over ? (a.usedFor ?? "") : "");
  // Under an icon there is room for the first job only; the line below says all.
  const brief = (a: App) => (!a.named && (a.usedFor || a.purpose?.capabilities[0]?.title)) || title(a);
  // What moves or waits lies on the wall; a longer queue is one tile that leads to all of them.
  const NEW = 4;
  const coming = $derived(arriving.length > NEW + 1 ? arriving.slice(0, NEW) : arriving);
  const hit = $derived(appsWith(apps, find));
  let over = $state("");
  const at = $derived(hit.find((a) => a.name === over) ?? hit[0]);
  const step = (d: Deploy) => {
    const p = phases(d).filter((x) => x.state !== "skipped");
    return p.length ? p.filter((x) => x.state === "done").length / p.length : 0;
  };
  // What a state says under the icon; a running app shows its product's name there.
  const says = (a: App): { text: string; tone: string } | null => {
    const b = appBadge(a, tasks);
    if (b === "work") return { text: "I am repairing it", tone: "warn" };
    if (b === "new") return { text: "I am setting it up", tone: "warn" };
    if (a.cutOff) return { text: "Disconnected", tone: "bad" };
    if (b === "need") return { text: appState(a).label, tone: "bad" };
    if (b === "upd") return { text: a.phase === "Updating" ? "Gets its update" : a.phase === "Restoring" ? "Comes back" : "Goes one step back", tone: "warn" };
    if (b === "sleep") return { text: "Paused", tone: "" };
    const s = appState(a);
    return s.tone === "ok" ? null : { text: s.label, tone: stuck(a) ? "back" : s.tone === "bad" ? "bad" : "warn" };
  };
</script>

{#if hit.length || !find.trim()}
  <ul class="wall">
    {#each hit as a, i (a.name)}
      {@const b = appBadge(a, tasks)}
      {@const s = says(a)}
      <li style:--i={i}>
        <a class="w" href="/apps/{encodeURIComponent(a.name)}" onpointerenter={() => (over = a.name)} onfocus={() => (over = a.name)}>
          <span class="ic {b}"><AppIcon title={title(a)} mark={mark(logoKeys(a))} state={b === "upd" ? "" : b} size={phone.current ? 60 : 68} />{#if b === "upd" || b === "work" || b === "new"}<span class="halo"></span>{/if}</span>
          <!-- What is wrong needs the name the page's head says. -->
          <b>{s?.tone === "back" || s?.tone === "bad" ? title(a) : brief(a)}</b>
          <small class={s?.tone}>{phone.current && !s ? "" : s ? s.text : a.owner ? `${a.owner}'s own` : below(a, brief(a))}</small>
        </a>
      </li>
    {/each}
    {#if !find.trim()}
      {#each coming as d, i (d.name)}
        {@const s = deployState(d)}
        {@const t = called(d)}
        <li style:--i={hit.length + i}>
          <a class="w" href="/deploys/{encodeURIComponent(d.name)}" title={given(d)}>
            <span class="ic way" class:bad={s.tone === "bad"} class:failed={s.tone === "warn"} style:--p={step(d)}><AppIcon title={t} mark={mark(logoKeys({ name: d.start?.name ?? d.proposedName ?? d.name, title: t }))} state={s.tone === "bad" ? "need" : d.stage === "WaitingForYou" || s.tone === "warn" ? "ask" : "new"} size={phone.current ? 60 : 68} /></span>
            <b>{t}</b>
            <small class={s.tone === "bad" ? "bad" : s.tone === "warn" ? "back" : "warn"}>{s.label}</small>
          </a>
        </li>
      {/each}
      {#if arriving.length > coming.length}
        <li style:--i={hit.length + coming.length}><a class="w add" href="/deploys"><span class="plus num">+{arriving.length - coming.length}</span><b>More installs</b><small></small></a></li>
      {/if}
    {/if}
  </ul>
{:else}
  <div class="none">
    <p><b>None of your apps is called that or does that.</b><span>It may be in the catalog, or I look for one.</span></p>
    {#if admin}<a class="b p" href="/catalog">Look in the catalog</a>{/if}
    {#if ask.can}<button type="button" class="b" onclick={() => ask.open(`We need an app for ${find.trim()}. Which one fits us?`, "Apps")}>Find us one</button>{/if}
  </div>
{/if}

{#if at && !phone.current}
  {@const u = use.get(at.name)}
  {@const days = week[at.name]?.use ?? []}
  <div class="told" aria-hidden="true">
    {#key at.name}
      <span class="tn"><b>{name(at)}</b>{#if below(at, name(at))}{" "}<small>{below(at, name(at))}</small>{/if}</span>{" "}
      <span class="tu">{#if u?.mayOpen && u.signedIn}{u.signedIn} of {plural(u.mayOpen, "person", "people")} in 30 days{:else}{useLine(u) || appState(at).label}{/if}</span>
      {#if days.some(Boolean)}<span class="tp"><small>7 days</small><Pulse {days} label="{title(at)}: requests on each of the last seven days" /></span>{/if}
    {/key}
    {#if at.url && !at.cutOff && at.phase !== "Paused"}<a class="b" href={at.url} target="_blank" rel="noopener noreferrer" tabindex="-1">Open<Icon name="go" size={13} /></a>{/if}
  </div>
{/if}

<style>
  .wall {
    list-style: none;
    margin: 0;
    padding: var(--s5) 0 var(--s2);
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(7.25rem, 44%), 1fr));
    gap: var(--s5) var(--s2);
  }
  .w {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 2px;
    width: 100%;
    padding: var(--s2) 4px;
    border: 0;
    border-radius: var(--r-lg);
    background: none;
    color: inherit;
    font: inherit;
    text-align: center;
    text-decoration: none;
    cursor: pointer;
  }
  .w b {
    max-width: 100%;
    margin-top: 12px;
    font-size: var(--t-sm);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.25;
    overflow-wrap: anywhere;
    text-wrap: balance;
  }
  .w small {
    max-width: 100%;
    min-height: 1.3em;
    font-size: var(--t-cap);
    line-height: 1.3;
    color: var(--mute);
    hyphens: auto;
    overflow-wrap: break-word;
  }
  .w small.bad {
    color: var(--bad);
    font-weight: 500;
  }
  .w small.warn {
    color: var(--ink);
    font-weight: 500;
  }
  .ic {
    position: relative;
    display: inline-grid;
    transition: transform var(--d2) var(--ease);
  }
  .w:hover .ic,
  .w:focus-visible .ic {
    transform: translateY(-4px) scale(1.04);
  }
  .w:active .ic {
    transform: scale(0.94);
  }
  .ic.way::before {
    content: "";
    position: absolute;
    inset: -7px;
    border-radius: 23px;
    padding: 2.5px;
    -webkit-mask: linear-gradient(#000 0 0) content-box exclude, linear-gradient(#000 0 0);
    mask: linear-gradient(#000 0 0) content-box exclude, linear-gradient(#000 0 0);
  }
  /* An install on its way: how far it is. */
  .ic.way::before {
    background: conic-gradient(var(--ink) calc(var(--p) * 100%), var(--tint2) 0);
  }
  .ic.way.bad::before {
    background: conic-gradient(var(--bad) calc(var(--p) * 100%), var(--tint2) 0);
  }
  .ic.way.failed::before {
    background: conic-gradient(var(--warn) calc(var(--p) * 100%), var(--tint2) 0);
  }
  .w small.back {
    color: var(--warn-ink);
    font-weight: 500;
  }
  .plus {
    width: 68px;
    height: 68px;
    border-radius: 16px;
    background: var(--bg-page);
    display: grid;
    place-items: center;
    color: var(--mute);
    transition: color var(--d1) var(--ease), box-shadow var(--d1) var(--ease);
  }
  .num {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .add:hover .plus {
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl3);
  }

  .told {
    container: told / inline-size;
    display: flex;
    align-items: center;
    gap: var(--s5);
    min-height: 46px;
    margin-top: var(--s4);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .tn {
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
  }
  .tn > * {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  /* The kind gives way before the name does. */
  .tn small {
    flex-shrink: 1000;
  }
  .tn b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    white-space: nowrap;
  }
  .tn small,
  .tp small,
  .tu {
    font-size: var(--t-sm);
    color: var(--mute);
    white-space: nowrap;
  }
  .tp {
    display: inline-flex;
    align-items: center;
    gap: 10px;
  }
  @container told (max-width: 680px) {
    .tp {
      display: none;
    }
  }
  .told .b {
    margin-left: auto;
    text-decoration: none;
  }
  .none {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2);
    padding: var(--s8) 0;
  }
  .none p {
    flex: 1 1 280px;
    margin: 0;
  }
  .none b {
    display: block;
    font-size: var(--t-lead);
    letter-spacing: var(--tr-s);
  }
  .none span {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .none .b {
    text-decoration: none;
  }

  @media (prefers-reduced-motion: no-preference) {
    .wall li {
      animation: pop 0.45s calc(var(--i) * 28ms) var(--ease) backwards;
    }
    .ic.sleep {
      animation: doze 4.6s ease-in-out infinite;
    }
    .tn,
    .tu,
    .tp {
      animation: fadein 0.3s var(--ease);
    }
  }
  @keyframes doze {
    0%,
    100% {
      transform: scale(0.95);
    }
    50% {
      transform: scale(1.01);
    }
  }
  @media (hover: none), (max-width: 720px) {
    .told {
      display: none;
    }
  }
  @media (max-width: 720px) {
    .wall {
      grid-template-columns: repeat(3, minmax(0, 1fr));
      gap: var(--s4) 4px;
    }
  }
  /* On a phone as on its own first screen: four in a row, a sign and its name. */
  @media (max-width: 720px) {
    .wall {
      grid-template-columns: repeat(4, minmax(0, 1fr));
      gap: var(--s3) 2px;
      padding: var(--s4) 0 0;
    }
    .w {
      padding: 4px 0;
    }
    .w b {
      margin-top: 6px;
      font-size: var(--t-cap);
      font-weight: 500;
      hyphens: auto;
    }
    .w small {
      min-height: 0;
      max-width: calc(100% + 10px);
      margin-inline: -5px;
    }
  }
  @media (max-width: 21.25em) {
    .wall {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
  }
</style>
