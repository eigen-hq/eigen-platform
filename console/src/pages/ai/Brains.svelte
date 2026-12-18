<script lang="ts">
  // Which brain works for what, one click deeper on the AI page: the model
  // providers in the order they answer (E-280), each with its usual and its
  // fast model (E-485), and how calls go. Each form opens in place.
  import { api, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { mark } from "../../lib/logos";
  import { newest, STALE } from "../../lib/newest";
  import { cheaper } from "../../lib/prices";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import { bare, host, hostLogo, type Provider } from "./askers";
  import ProviderForm from "./ProviderForm.svelte";
  import { keepEscape, pretty } from "./words";

  type S = components["schemas"];
  let { add = false, onclose }: { /** Opens on the form for a new provider. */ add?: boolean; onclose: () => void } = $props();

  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));
  let models = $state<S["Models"] | null>(null);
  let failed = $state<unknown>(null);
  let note = $state<{ text: string; bad?: boolean } | null>(null);
  let saving = $state(false);
  // svelte-ignore state_referenced_locally
  let form = $state<{ provider?: Provider } | null>(add ? {} : null);
  let removing = $state("");

  // A poll that started before a provider or routing save may answer after
  // it and bring back the old settings, which a later move() would send
  // back: saves go through the same guard, and no poll starts during one.
  const guard = newest();
  async function load() {
    if (saving) return;
    try {
      const answer = await guard(api.GET("/v0/models"));
      if (answer === STALE) return;
      models = must(answer);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  // What each provider has (E-485), as of the cell's daily look: a saved one
  // without a fast model shows the one suggested, taken with one press.
  let offers = $state<S["OfferedModels"][]>([]);
  async function loadOffers() {
    try {
      offers = must(await api.GET("/v0/models/offered"));
    } catch {
      offers = []; // Only the suggestion; the form says why a list is missing.
    }
  }
  $effect(() => {
    load();
    loadOffers();
    const t = setInterval(load, 5000);
    return () => clearInterval(t);
  });

  // change runs one save at a time and says what came of it.
  async function change(run: () => Promise<string | undefined>) {
    if (saving) return;
    saving = true;
    note = null;
    try {
      const text = await run();
      if (text) note = { text };
    } catch (e) {
      note = { text: msg(e), bad: true };
    } finally {
      saving = false;
    }
  }
  // save throws why it was refused, for the form that asked.
  async function save(body: S["ModelsRequest"]) {
    const answer = await guard(api.PUT("/v0/models", { body }));
    if (answer === STALE) return;
    models = applied(answer);
    form = null;
    loadOffers();
    note = { text: body.provider !== "cell" ? "Saved. The switch takes about a minute: agents wait for it, and an app's call may still go to the model before, or fail, until then." : "Your cell gets its own model now. It downloads once (2.5 GB), and the agents use it as soon as it runs." };
  }
  function fastFor(p: Provider) {
    const o = offers.find((x) => x.name === p.name);
    const m = !p.fast && o?.usual === p.model ? o.models.find((x) => x.name === o.fast) : undefined;
    return m && { name: m.name, less: cheaper(m, o?.models.find((x) => x.name === p.model)) };
  }
  const takeFast = (p: Provider, fast: string) =>
    change(async () => {
      await save({ name: p.name, provider: p.provider, baseUrl: p.baseUrl, model: p.model, fast });
      return `Saved. ${pretty(fast)} does the short, simple work in about a minute.`;
    });
  const remove = (p: Provider) =>
    change(async () => {
      const answer = await guard(api.DELETE("/v0/models/providers/{name}", { params: { path: { name: p.name } } }));
      if (answer === STALE) return undefined;
      models = must(answer);
      removing = "";
      return `${host(p)} is out. ${models.model ? `${pretty(models.model)} answers first now.` : "The agents wait until a provider is set."}`;
    });

  // How calls go: the order, the model for long conversations and the limit.
  let routing = $state<{ tokensPerHour: number | null; longModel: string; longTokens: number | null } | null>(null);
  const route = (order?: string[]) =>
    change(async () => {
      const f = routing, m = models;
      const long = f ? (f.longModel.trim() ? { model: f.longModel.trim(), tokens: f.longTokens ?? 0 } : undefined) : m?.longContext;
      const answer = await guard(api.PUT("/v0/models/routing", { body: { order, tokensPerHour: (f ? f.tokensPerHour : m?.tokensPerHour) || undefined, longContext: long } }));
      if (answer === STALE) return undefined;
      models = must(answer);
      routing = null;
      return order ? `${pretty(models.model ?? "")} answers first, within a minute.` : "Saved. It holds within a minute.";
    });
  function move(i: number, by: number) {
    const names = (models?.providers ?? []).map((p) => p.name);
    names.splice(i + by, 0, ...names.splice(i, 1));
    route(names);
  }
  const tokens = (n: number) => n.toLocaleString("en");
  const lead = $derived(
    models?.configured
      ? `${pretty(models.model ?? "")} answers first, for every agent and app. ${models.providers.length > 1 ? "A provider that fails twice in a row rests a minute, and the next one answers." : "Add a second provider, and it steps in while the first one fails."}`
      : models?.pending
        ? `${pretty(models.model ?? "")} is starting. The agents wait until it runs, about a minute.`
        : "No brain yet. The agents wait until you add one.",
  );
</script>

{#snippet brain(job: string, model: string, say: string)}
  <div class="j"><AppIcon title={pretty(model)} mark={mark(modelLogo(bare(model)))} size={28} /><span><small>{job}</small><b>{say}</b></span></div>
{/snippet}

<Sheet title="Which brain works for what" icon="spark" wide {onclose}>
  <div {@attach keepEscape}>
    {#if form}
      <ProviderForm provider={form.provider} first={!models?.providers.length} {save} onclose={() => (form = null)} />
    {:else if routing}
      {@const f = routing}
      <form class="frm" onsubmit={(e) => (e.preventDefault(), route())}>
        <h3 class="sh-h">How calls go</h3>
        {#if note?.bad}<p class="sh-said bad" role="alert">{note.text}</p>{/if}
        <label>Tokens per hour<input type="number" min="1" step="1" bind:value={f.tokensPerHour} placeholder="no limit" /><small>for each agent and app on its own</small></label>
        <label>Model for long conversations<input bind:value={f.longModel} list="long-models" placeholder="none: the oldest tool outputs drop" autocomplete="off" /><small>provider/model; takes an agent's conversation past about 100,000 tokens</small></label>
        <datalist id="long-models">{#each models?.providers ?? [] as p (p.name)}<option value={p.provider === "cell" ? p.model : `${p.name}/${p.model}`}></option>{/each}</datalist>
        {#if f.longModel.trim()}<label>Tokens it takes<input type="number" min="1" step="1" bind:value={f.longTokens} required placeholder="1000000" /><small>its context window; the conversation is trimmed to it</small></label>{/if}
        <div class="acts">
          <button class="b p" disabled={saving}>{saving ? "Saving …" : "Save"}</button>
          <button type="button" class="b" onclick={() => ((routing = null), (note = null))}>Cancel</button>
        </div>
      </form>
    {:else}
      {#if models}<p class="sh-p">{lead}</p>{:else if !failed}<p class="sh-p">Reading them …</p>{/if}
      {#if note}<p class="sh-said" class:bad={note.bad} role={note.bad ? "alert" : "status"}>{note.text}</p>{/if}
      {#if failed}<Failure error={failed} doing="reading the model providers" onretry={load} />{/if}
      {#each models?.providers ?? [] as p, i (p.name)}
        {@const s = p.provider !== "cell" ? fastFor(p) : undefined}
        {#if i}<div class="then"><i></i><span>and when it fails</span></div>{/if}
        <article class="pcard br">
          <div class="h">
            {#if p.provider === "cell"}<span class="home"><Icon name="home" size={22} /></span>{:else}<AppIcon title={host(p)} mark={mark(hostLogo(p))} size={44} />{/if}
            <span class="n"><b>{host(p)}</b><small>{i === 0 ? "Answers first" : `Steps in for ${host(models!.providers[i - 1]!)}`}</small></span>
            <span class="a">
              {#if i > 0}<button class="b ic" disabled={saving} onclick={() => move(i, -1)} aria-label="Move {host(p)} up" title="Earlier in the order"><Icon name="up" size={14} /></button>{/if}
              {#if i < models!.providers.length - 1}<button class="b ic dn" disabled={saving} onclick={() => move(i, 1)} aria-label="Move {host(p)} down" title="Later in the order"><Icon name="up" size={14} /></button>{/if}
              <button class="b" onclick={() => ((form = { provider: p }), (note = null))}>Change</button>
              <button class="b" disabled={saving} onclick={() => (removing = p.name)}>Remove</button>
            </span>
          </div>
          <div class="js">
            {@render brain("Thinks things through", p.model, pretty(p.model))}
            {@render brain("Short, simple work", p.fast || p.model, p.fast ? pretty(p.fast) : "The same one")}
          </div>
          {#if s}<div class="tip"><span>{pretty(s.name)} does short, simple work{s.less ? ` ${s.less}` : ""}.</span><button class="b" disabled={saving} onclick={() => takeFast(p, s.name)}>Use it as the fast one</button></div>{/if}
          {#if removing === p.name}
            <div class="cfm"><span>{models!.providers.length > 1 ? `${host(models!.providers[i === 0 ? 1 : 0]!)} answers then.` : "Without a provider the agents wait, and apps get no answer."} {p.provider === "cell" ? "" : "Its key goes with it."}</span><button class="b p" disabled={saving} onclick={() => remove(p)}>Remove</button><button class="b" onclick={() => (removing = "")}>Keep</button></div>
          {/if}
        </article>
      {/each}
      {#if models}
        <div class="add"><Ghost title="Add a provider" sub="A provider's key, or an open model that runs in your cell" onclick={() => ((form = {}), (note = null))} /></div>
        {#if models.providers.length}
          <div class="pcard">
            <Row icon="sliders" title="How calls go" note="{models.tokensPerHour ? `at most ${tokens(models.tokensPerHour)} tokens an hour each` : 'no limit per hour'} · {models.longContext ? `long conversations go to ${pretty(models.longContext.model)}` : 'long conversations drop their oldest tool output'}">
              {#snippet trail()}<button class="b" onclick={() => ((routing = { tokensPerHour: models?.tokensPerHour ?? null, longModel: models?.longContext?.model ?? "", longTokens: models?.longContext?.tokens ?? null }), (note = null))}>Change</button>{/snippet}
            </Row>
          </div>
          <Tech cells={models.providers.map((p): [string, string] => [p.name, `${p.model}${p.fast ? `, fast: ${p.fast}` : ""}, ${p.provider === "cell" ? "in the cell" : p.baseUrl || "Anthropic's own address"}`])} />
        {/if}
      {/if}
    {/if}
  </div>
</Sheet>

<style>
  .bad {
    color: var(--bad);
  }
  .br {
    padding: 16px;
    margin: 0;
  }
  .h {
    display: flex;
    align-items: center;
    gap: 14px;
    flex-wrap: wrap;
  }
  .n {
    display: grid;
    flex: 1 1 140px;
    min-width: 0;
  }
  .n b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .a {
    display: flex;
    gap: 6px;
  }
  .b.ic {
    width: 30px;
    padding: 0;
    justify-content: center;
  }
  .b.ic.dn :global(svg) {
    rotate: 180deg;
  }
  .home {
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border-radius: 10px;
    background: var(--surface);
  }
  .js {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
    margin-top: 14px;
  }
  .j {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--surface);
  }
  .j span {
    display: grid;
    min-width: 0;
  }
  .j b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .tip {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
    margin-top: 10px;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .br .cfm {
    margin: 12px 0 0;
    background: var(--surface);
  }
  .br .cfm .b:not(.p) {
    background: var(--bg-page);
  }
  /* The way from one provider to the next. */
  .then {
    display: flex;
    align-items: center;
    gap: 12px;
    padding-left: 37px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .then i {
    height: 28px;
    border-left: 1.5px dashed var(--hl3);
  }
  .add {
    margin: var(--s3) 0;
  }
  @media (max-width: 720px) {
    .js {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
