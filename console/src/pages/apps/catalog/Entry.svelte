<script lang="ts">
  // One app of the catalog (E-552, E-577): what comes with it as a picture,
  // the room it takes out of what is left, what does the job already, and
  // Install. Once asked, the same sheet is the way: asked, set up, answers,
  // and a happy end with Open it.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { purposeName } from "../../../lib/apps";
  import { alreadyHere } from "../../../lib/capabilities";
  import { asksFor } from "../../../lib/catalog";
  import { mb } from "../../../lib/container";
  import { logoKeys, mark } from "../../../lib/logos";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { ask } from "../../../shell/ask.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Mascot from "../../../ds/Mascot.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import Kit from "./Kit.svelte";
  import Way from "./Way.svelte";
  import Bar from "../../../ds/viz/Bar.svelte";

  type S = components["schemas"];
  let {
    e,
    apps,
    cell,
    state: st,
    asked = false,
    waits,
    error,
    oninstall,
    onclose,
  }: {
    e: S["CatalogEntry"];
    apps: S["App"][];
    cell: string;
    state: "own" | "here" | "coming" | "asked" | "free";
    /** It was installed from this sheet: the end is said here. */
    asked?: boolean;
    /** Its install waits for room (E-790): the change. */
    waits?: S["ChangeRequest"];
    error?: unknown;
    /** With true it waits for room instead of failing (E-790). */
    oninstall: (whenRoom?: boolean) => void;
    onclose: () => void;
  } = $props();

  let full = $state<S["CatalogEntry"]>();
  let cap = $state<S["Capacity"]>();
  let people = $state<S["User"][]>([]);
  let failed = $state<unknown>(null);
  async function load() {
    failed = null;
    try {
      [full, cap, people] = await Promise.all([api.GET("/v0/catalog/{name}", { params: { path: { name: e.name } } }).then(must), api.GET("/v0/capacity").then(must), api.GET("/v0/users").then(must)]);
    } catch (x) {
      failed = x;
    }
  }
  void load();

  const logo = $derived(mark(logoKeys({ name: e.name, spec: full?.manifest })));
  const groups = $derived((full?.manifest as { access?: { groups?: string[] } } | undefined)?.access?.groups ?? []);
  const needs = $derived(asksFor(full?.manifest));
  const free = $derived(cap ? Math.max(0, cap.memory.size - cap.memory.reserved) : 0);
  const fits = $derived(!needs || !cap || needs <= free);
  const app = $derived(apps.find((a) => a.name === e.name));
  const same = $derived(app ? [] : alreadyHere(apps, e.capabilities.map((j) => j.capability)));
  const way = $derived(st === "here" ? 2 : st === "coming" ? 1 : 0);
  const pct = (n: number) => (cap ? (100 * n) / cap.memory.size : 0);
</script>

<Sheet title={purposeName(e.capabilities, e.usedFor) || e.title} icon="apps" wide {onclose}>
  <div class="hd"><span><b>{e.title}</b><small>{e.version}</small></span><p>{e.description}</p></div>

  {#if st === "coming" || st === "asked" || (asked && st === "here")}
    <Way at={way} room={!!waits} />
    {#if waits}<p class="wt">It installs by itself once there is room. <a class="lk" href="/changes/{encodeURIComponent(waits.name)}">What it needs, and how to call it off ›</a></p>{/if}
    {#if st === "here"}
      <div class="yay">
        <Mascot mood="happy" size={56} ring />
        <b>{e.title} is yours.</b>
        <span class="act">{#if app?.url}<a class="b p" href={app.url} target="_blank" rel="noopener noreferrer">Open it<Icon name="go" size={14} /></a>{/if}<a class="b" href="/apps/{encodeURIComponent(e.name)}">Who may open it</a></span>
      </div>
    {/if}
  {/if}

  <Kit {e} {logo} {people} {groups} {cell} />
  {#if failed}<Failure error={failed} doing="reading what it needs" onretry={load} />{/if}

  {#if cap && needs && st === "free"}
    <div class="rm">
      <Bar pct={pct(cap.memory.reserved + needs)} mark={pct(cap.memory.reserved)} bad={!fits} label="It asks for {mb(needs)} of memory; {mb(free)} are free" />
      <span class="lg"><b>{mb(needs)}</b> of {mb(free)} free{#if !fits}<em>Too little room</em>{/if}</span>
    </div>
  {/if}

  {#if same.length && st === "free"}
    <div class="same"><span>{#each same.slice(0, 4) as x (x.app.name)}<a href="/apps/{encodeURIComponent(x.app.name)}" aria-label="{x.app.title || x.app.name} does this already"><AppIcon title={x.app.title || x.app.name} mark={mark(logoKeys(x.app))} size={32} /></a>{/each}</span><b>You have this already</b>{#if ask.can}<button class="b" onclick={() => ask.open(`Do we need ${e.title} beside ${same.map((x) => x.app.title || x.app.name).join(" and ")}?`, "Catalog")}>Ask</button>{/if}</div>
  {/if}

  {#if error}<Failure {error} doing="installing {e.title}" onretry={() => oninstall()} onwait={() => oninstall(true)} />{/if}
  {#if st === "own"}<div class="act end"><a class="b p" href="/assistant">Switch yours on</a></div>
  {:else if st === "free" && !error}<div class="act end"><button class="b p" onclick={() => oninstall()}>Install</button></div>
  {:else if st === "here" && !asked}<div class="act end"><a class="b p" href="/apps/{encodeURIComponent(e.name)}">Open its page</a></div>{/if}
</Sheet>

<style>
  .hd {
    margin-bottom: var(--s4);
  }
  .hd b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .hd small {
    margin-left: 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .hd p {
    margin: 4px 0 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
    text-wrap: pretty;
  }
  .rm {
    display: grid;
    gap: 8px;
    margin-top: var(--s4);
  }
  .lg {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .lg b {
    color: var(--ink);
  }
  .lg em {
    margin-left: 10px;
    font-style: normal;
    font-weight: 600;
    color: var(--bad);
  }
  .same {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .same span {
    display: flex;
    gap: 6px;
  }
  .same .b {
    margin-left: auto;
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    justify-content: center;
  }
  .act .b {
    height: 36px;
    padding: 0 18px;
    text-decoration: none;
  }
  .end {
    margin-top: var(--s5);
    justify-content: flex-start;
  }
  .wt {
    margin: var(--s3) 0 0;
    text-align: center;
    font-size: var(--t-sm);
    color: var(--t2);
    text-wrap: pretty;
  }
  .yay {
    display: grid;
    justify-items: center;
    gap: var(--s3);
    padding: var(--s5) 0;
    text-align: center;
  }
  .yay b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .hd ~ :global(.kit) {
    margin-top: var(--s5);
  }
  @media (prefers-reduced-motion: no-preference) {
    .yay {
      animation: popin 0.5s var(--ease) backwards;
    }
  }
</style>
