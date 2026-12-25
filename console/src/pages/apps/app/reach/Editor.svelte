<script lang="ts">
  // One rule of the door (E-578), picked from the combinations that hold:
  // what does not go together is not offered. It reads as a sentence while
  // one picks, so nobody has to guess what it will do.
  import { untrack } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Seg from "../../../../ds/page/Seg.svelte";
  import { countries, countryName, lacks, ruleWords, toRule, type Form, type Rule } from "./rules";
  import { groupName } from "../../../../lib/groupname";

  let {
    start,
    others,
    names,
    groups,
    places,
    ports,
    web,
    ondone,
    oncancel,
    onplaces,
  }: { start: Form; /** The rules next to this one, whose names are taken. */ others: Rule[]; names: Record<string, string>; groups: string[]; places: string[]; ports: string[]; web: boolean; ondone: (r: Rule) => void; oncancel: () => void; onplaces: () => void } = $props();

  let f = $state<Form>(untrack(() => structuredClone($state.snapshot(start)) as Form));
  let server = $state("");
  const port = $derived(f.target.startsWith("port:"));
  const missing = $derived(lacks(f));
  const rule = $derived(toRule(f, others, names));
  const words = $derived(ruleWords(rule, names));
  const flip = (l: string[], x: string) => (l.includes(x) ? l.filter((y) => y !== x) : [...l, x]);
  // A port sees an address, not a person or a country (the platform refuses both).
  function aim(t: string) {
    f.target = t;
    if (!t.startsWith("port:")) return;
    Object.assign(f, { who: "anyone", countries: [], effect: f.effect === "deny" ? "deny" : "allow" });
  }
  function does(e: Form["effect"]) {
    f.effect = e;
    if (e !== "allow") Object.assign(f, { who: "anyone", mesh: false });
  }
  function addServer() {
    const name = server.trim().toLowerCase().replace(/^https?:\/\//, "").replace(/\/.*$/, "");
    if (name && !f.servers.includes(name)) f.servers = [...f.servers, name];
    server = "";
  }
  const effects = $derived<[Form["effect"], string][]>([["allow", "Let in"], ["deny", "Keep out"], ...(port ? [] : ([["limit", "Slow down"], ["check", "Check first"]] as [Form["effect"], string][]))]);
  const whos: [Form["who"], string][] = [["anyone", "Anyone"], ["signedIn", "Anyone signed in"], ["groups", "Groups"], ["people", "Single people"]];
  const more = $derived(countries.filter((c) => !f.countries.includes(c.code)));
</script>

<form class="ed" onsubmit={(e) => (e.preventDefault(), missing || ondone(rule))}>
  <p class="says" class:todo={!!missing} aria-live="polite">{missing || `${words}.`}</p>

  {#if f.dir === "in"}
    <div class="r"><span>What it does</span><Seg bind:value={() => f.effect, does} options={effects} label="What the rule does" /></div>
    {#if f.effect === "allow" && !port}
      <div class="r"><span>Who</span>
        <div class="v">
          <Seg bind:value={f.who} options={whos} label="Who" />
          {#if f.who === "groups"}<span class="ax-chips">{#each groups as g (g)}{@const on = f.groups.includes(g)}<button type="button" class:on aria-pressed={on} onclick={() => (f.groups = flip(f.groups, g))}>{groupName(g)}</button>{:else}<small>There is no group yet.</small>{/each}</span>{/if}
          {#if f.who === "people"}<span class="ax-chips">{#each Object.entries(names) as [u, n] (u)}{@const on = f.people.includes(u)}<button type="button" class:on aria-pressed={on} onclick={() => (f.people = flip(f.people, u))}>{n}</button>{/each}</span>{/if}
        </div>
      </div>
    {/if}
    <div class="r"><span>From where</span>
      <div class="v">
        <span class="ax-chips">
          {#each places as p (p)}{@const on = f.places.includes(p)}<button type="button" class:on aria-pressed={on} onclick={() => (f.places = flip(f.places, p))}><Icon name="home" size={13} />{p}</button>{/each}
          <button type="button" class:on={f.network} aria-pressed={f.network} onclick={() => (f.network = !f.network)}><Icon name="lan" size={13} />The company's network</button>
          {#if f.effect === "allow"}<button type="button" class:on={f.mesh} aria-pressed={f.mesh} onclick={() => (f.mesh = !f.mesh)}><Icon name="lock" size={13} />The cell's network</button>{/if}
          {#each f.countries as c (c)}<button type="button" class="on" aria-label="{countryName(c)}, take away" onclick={() => (f.countries = flip(f.countries, c))}>{countryName(c)}<Icon name="x" size={10} /></button>{/each}
          {#if !port}<select value="" aria-label="Add a country" onchange={(e) => ((f.countries = [...f.countries, e.currentTarget.value]), (e.currentTarget.value = ""))}><option value="">+ Country</option>{#each more as c (c.code)}<option value={c.code}>{c.name}</option>{/each}</select>{/if}
        </span>
        <small>{f.places.length || f.network || f.mesh || f.countries.length ? "Any of these is enough." : "Nothing picked: from anywhere."} <button type="button" class="lk" onclick={onplaces}>Offices and partners ›</button></small>
      </div>
    </div>
    <div class="r"><span>Of the app</span>
      <div class="v">
        <span class="ax-chips">
          {#if web}<button type="button" class:on={!f.target} aria-pressed={!f.target} onclick={() => aim("")}>All of it</button><button type="button" class:on={!!f.target && !port} aria-pressed={!!f.target && !port} onclick={() => aim("/")}>Only a part</button>{/if}
          {#each ports as p (p)}{@const on = f.target === `port:${p}`}<button type="button" class:on aria-pressed={on} onclick={() => aim(`port:${p}`)}>Port {p}</button>{/each}
        </span>
        {#if f.target && !port}<label class="ax-fl"><input bind:value={f.target} spellcheck="false" autocapitalize="off" placeholder="/api" aria-label="The part's path" /><small>As in its address after the name: /api is everything that starts with it.</small></label>{/if}
      </div>
    </div>
    {#if f.effect === "limit"}
      <div class="r"><span>One visitor may</span>
        <div class="v nums">
          <label class="ax-fl"><input type="number" min="0" max="100000" bind:value={f.perMinute} />requests a minute</label>
          <label class="ax-fl"><input type="number" min="0" max="10000000" bind:value={f.perDay} />requests a day</label>
          <label class="ax-fl"><input type="number" min="0" max="100000" bind:value={f.upload} />MB in one upload</label>
        </div>
      </div>
      <p class="ax-note">0 sets no limit.</p>
    {/if}
  {:else}
    <div class="r"><span>What it does</span><Seg bind:value={f.effect} options={[["allow", "Connect only to"], ["deny", "Never connect to"]]} label="What the rule does" /></div>
    <div class="r"><span>Where to</span>
      <div class="v">
        <span class="ax-chips">
          <button type="button" class:on={f.internet} aria-pressed={f.internet} onclick={() => (f.internet = !f.internet)}><Icon name="globe" size={13} />The internet</button>
          <button type="button" class:on={f.apps} aria-pressed={f.apps} onclick={() => (f.apps = !f.apps)}><Icon name="apps" size={13} />The cell's other apps</button>
          {#each places as p (p)}{@const on = f.places.includes(p)}<button type="button" class:on aria-pressed={on} onclick={() => (f.places = flip(f.places, p))}><Icon name="home" size={13} />{p}</button>{/each}
          {#each f.servers as h (h)}<button type="button" class="on" aria-label="{h}, take away" onclick={() => (f.servers = flip(f.servers, h))}>{h}<Icon name="x" size={10} /></button>{/each}
        </span>
        <!-- A name lets out; it keeps nothing in (rule-names-deny). -->
        {#if f.effect === "allow"}<label class="ax-fl"><input bind:value={server} spellcheck="false" autocapitalize="off" placeholder="api.example.com, then Enter" aria-label="A server by its name" onkeydown={(e) => e.key === "Enter" && (e.preventDefault(), addServer())} onblur={addServer} /><small>A server by its name; *.example.com is every name below it.</small></label>{/if}
      </div>
    </div>
  {/if}

  <div class="ax-acts"><button class="b p" disabled={!!missing || (f.dir === "out" && f.effect === "deny" && f.servers.length > 0)}>Put it at the door</button><button type="button" class="b" onclick={oncancel}>Cancel</button></div>
</form>

<style>
  .ed {
    display: grid;
    gap: var(--s4);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    animation: fadein 0.25s var(--ease) both;
  }
  .says {
    margin: 0;
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.35;
    text-wrap: pretty;
  }
  .todo {
    color: var(--mute);
  }
  .r {
    display: grid;
    grid-template-columns: 96px minmax(0, 1fr);
    gap: 8px 12px;
    align-items: start;
    font-size: var(--t-sm);
  }
  .r > span:first-child {
    color: var(--mute);
    line-height: 28px;
  }
  .r > :global(.seg2) {
    justify-self: start;
    flex-wrap: wrap;
  }
  .v {
    display: grid;
    gap: 8px;
    justify-items: start;
    min-width: 0;
  }
  .v :global(.seg2) {
    flex-wrap: wrap;
  }
  .ed :global(.seg2) {
    background: var(--surface);
    padding: 3px;
    font-size: var(--t-cap);
  }
  .ed :global(.seg2 button) {
    padding: 4px 10px;
  }
  .ax-chips button:not(.on),
  .ax-chips select {
    background: var(--surface);
  }
  .ax-chips select {
    height: 28px;
    width: 112px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--r-pill);
    font-size: var(--t-cap);
    font-weight: 500;
    box-shadow: inset 0 0 0 1px var(--edge);
    cursor: pointer;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.4;
  }
  .ax-fl {
    width: 100%;
  }
  .ax-fl input {
    background: var(--surface) !important;
  }
  .nums {
    grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
    justify-items: stretch;
  }
  .ax-note {
    margin-top: -8px;
  }
  @container sec (max-width: 460px) {
    .r {
      grid-template-columns: minmax(0, 1fr);
      gap: 4px;
    }
  }
</style>
