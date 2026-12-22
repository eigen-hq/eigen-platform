<script lang="ts">
  // The first apps (E-652), picked by what they are for: as many as fit on
  // the machines, one button for all of them, then each one as it comes up.
  // An admin's own installs are approved by the click (E-49, E-221).
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { asksFor, shelf } from "../../lib/catalog";
  import { mb } from "../../lib/container";
  import { logoKeys, mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Bar from "../../ds/viz/Bar.svelte";

  type S = components["schemas"];
  type Entry = S["CatalogEntry"];
  let { ongo, onchanged }: { ongo: () => void; onchanged: () => unknown } = $props();

  let catalog = $state<Entry[] | null>(null);
  let apps = $state<S["App"][]>([]);
  let cap = $state<S["Capacity"]>();
  let failed = $state<unknown>(null);
  async function load() {
    try {
      const [c, a, m] = await Promise.all([api.GET("/v0/catalog").then(must), api.GET("/v0/apps").then(must), api.GET("/v0/capacity").then(must)]);
      // A person's own assistant is switched on by each person (Hermes, E-353).
      [catalog, apps, cap, failed] = [c.filter((e) => !e.perPerson), a, m, null];
    } catch (e) {
      failed = e;
    }
  }
  void load();

  let picked = $state<string[]>([]);
  // What each one asks for is in its manifest, read when it is picked.
  let needs = $state<Record<string, number>>({});
  async function pick(e: Entry) {
    picked = picked.includes(e.name) ? picked.filter((n) => n !== e.name) : [...picked, e.name];
    if (needs[e.name] !== undefined) return;
    try {
      needs[e.name] = asksFor(must(await api.GET("/v0/catalog/{name}", { params: { path: { name: e.name } } })).manifest);
    } catch {
      // Without it the bar leaves it out; the install itself checks the room.
    }
  }
  const sum = $derived(picked.reduce((n, x) => n + (needs[x] ?? 0), 0));
  const free = $derived(cap ? Math.max(0, cap.memory.size - cap.memory.reserved) : 0);
  const fits = $derived(!cap || sum <= free);
  const pct = (n: number) => (cap?.memory.size ? (100 * n) / cap.memory.size : 0);

  const here = (e: Entry) => apps.find((a) => a.name === e.name);
  const list = $derived(shelf(catalog ?? [], [], (e) => !!here(e)));
  const nameOf = (e: Entry) => e.usedFor || e.capabilities[0]?.title || e.title;
  const logo = (e: Entry) => mark(logoKeys({ name: e.name, spec: e.manifest }));

  // Asked for here, in the order they were asked, and what was refused.
  let asked = $state<string[]>([]);
  let refused = $state<Record<string, unknown>>({});
  let busy = $state(false);
  async function install(names: string[]) {
    busy = true;
    asked = [...new Set([...asked, ...names])];
    for (const name of names) {
      delete refused[name];
      try {
        const ch = must(await api.POST("/v0/apps", { body: { catalog: name, reason: "picked in the first setup" } }));
        // An install has no app yet: its revision is "" (E-247).
        must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: ch.name } }, body: { revision: "" } }));
      } catch (e) {
        refused[name] = e;
      }
    }
    picked = [];
    busy = false;
    await load();
    onchanged();
  }
  $effect(() => {
    if (!asked.length) return;
    const t = setInterval(load, 4000);
    return () => clearInterval(t);
  });
  const entry = (name: string) => catalog?.find((e) => e.name === name);
  const up = (name: string) => apps.find((a) => a.name === name)?.phase === "Ready";
  const coming = $derived(asked.filter((n) => !refused[n]));
  const ready = $derived(coming.filter(up).length);
</script>

{#if failed}
  <Failure error={failed} doing="reading the catalog" onretry={load} />
{:else if !catalog}
  <p class="q" role="status">Looking at the shelf …</p>
{:else if asked.length}
  <p class="q" role="status">{!coming.length ? "None of them went through." : ready === coming.length ? `${ready === 1 ? "It is" : "All are"} ready.` : "I am setting them up. That takes a few minutes, and you can go on."}</p>
  <ul class="way">
    {#each asked as n (n)}
      {@const e = entry(n)}
      {#if e}
        <li>
          <AppIcon title={e.title} mark={logo(e)} state={up(n) ? "" : refused[n] ? "need" : "new"} size={44} />
          <span><b>{nameOf(e)}</b>{#if nameOf(e) !== e.title}<small>{e.title}</small>{/if}</span>
          {#if up(n)}<a class="b" href={apps.find((a) => a.name === n)?.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" size={14} /></a>
          {:else if !refused[n]}<em>Being set up</em>{/if}
        </li>
        {#if refused[n]}<li class="no"><Failure error={refused[n]} doing="installing {e.title}" onretry={() => install([n])} /></li>{/if}
      {/if}
    {/each}
  </ul>
  <div class="act"><button class="b p" onclick={ongo} disabled={busy}>Go on</button><button class="b" onclick={() => (asked = [])} disabled={busy}>Pick more</button></div>
{:else}
  <div class="shelf" role="group" aria-label="What apps are for">
    {#each list as e, i (e.name)}
      {@const on = picked.includes(e.name)}
      <button type="button" class:on aria-pressed={on} disabled={!!here(e)} style:--i={i} title={e.description} onclick={() => pick(e)}>
        <span class="ic"><AppIcon title={e.title} mark={logo(e)} size={52} />{#if on || here(e)}<i><Icon name="check" size={12} /></i>{/if}</span>
        <b>{nameOf(e)}</b><small>{here(e) ? "Here already" : nameOf(e) === e.title ? "" : e.title}</small>
      </button>
    {/each}
  </div>
  {#if picked.length && cap && sum}
    <div class="rm">
      <Bar pct={pct(cap.memory.reserved + sum)} mark={pct(cap.memory.reserved)} bad={!fits} label="They ask for {mb(sum)} of memory; {mb(free)} are free" />
      <small class:bad={!fits}>{fits ? `${mb(sum)} of the ${mb(free)} of memory that are free` : `That is ${mb(sum - free)} of memory more than your machines have free. Leave one out, or add a machine first.`}</small>
    </div>
  {/if}
  <div class="act">
    <button class="b p" disabled={!picked.length || !fits || busy} onclick={() => install(picked)}>{picked.length > 1 ? `Set up these ${plural(picked.length, "app")}` : picked.length ? `Set up ${nameOf(entry(picked[0]!)!)}` : "Pick what you need"}</button>
    <a class="lk" href="/catalog">We have our own app ›</a>
  </div>
{/if}

<style>
  .q {
    margin: 0 0 var(--s4);
    font-size: var(--t-body);
    color: var(--t2);
  }
  .shelf {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(116px, 1fr));
    gap: 8px;
  }
  .shelf button {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 2px;
    padding: 16px 8px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: center;
    transition: box-shadow var(--d1) var(--ease), translate var(--d2) var(--ease);
  }
  .shelf button:not(:disabled):hover {
    box-shadow: inset 0 0 0 1.5px var(--line);
    translate: 0 -2px;
  }
  .shelf button.on {
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  .shelf button:disabled {
    cursor: default;
  }
  .ic {
    position: relative;
    margin-bottom: 8px;
  }
  .ic i {
    position: absolute;
    right: -6px;
    top: -6px;
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 3px var(--bg-page);
    animation: pop 0.4s var(--ease) both;
  }
  .shelf b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.25;
    text-wrap: balance;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .rm {
    display: grid;
    gap: 8px;
    margin-top: var(--s4);
  }
  small.bad {
    color: var(--bad);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px var(--s4);
    margin-top: var(--s4);
  }
  .act .lk {
    font-size: var(--t-sm);
  }
  .way {
    display: grid;
    gap: 12px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .way li:not(.no) {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px;
  }
  .way b {
    display: block;
    font-size: var(--t-body);
    font-weight: 600;
  }
  .way em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
