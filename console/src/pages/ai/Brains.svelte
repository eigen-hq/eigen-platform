<script lang="ts">
  // Which brain works for what, one click deeper on the AI page: the model
  // providers in the order they answer (E-280), each with its usual and its
  // fast model (E-485), and how calls go. Each form opens in place.
  import { api, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { mark } from "../../lib/logos";
  import { newest, STALE } from "@cell/ui/newest";
  import { cheaper } from "../../lib/prices";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import { bare, host, hostLogo, type Provider } from "./askers";
  import JobForm from "./JobForm.svelte";
  import Jobs from "./Jobs.svelte";
  import { JOB, type Job } from "./JobIcon.svelte";
  import ProviderForm from "./ProviderForm.svelte";
  import { keepEscape, pretty } from "./words";
  import Notice from "../../lib/ui/Notice.svelte";

  type S = components["schemas"];
  let { add = false, fix = "", job, currency, onclose }: { /** Opens on this job. */ job?: Job["job"]; /** Opens on the form for a new provider. */ add?: boolean; /** Or on the form of this one, which refuses the cell. */ fix?: string; /** The budget's. */ currency: string; onclose: () => void } = $props();

  let models = $state<S["Models"] | null>(null);
  let failed = $state<unknown>(null);
  let note = $state<{ text?: string; bad?: unknown } | null>(null);
  let saving = $state(false);
  // svelte-ignore state_referenced_locally
  let form = $state<{ provider?: Provider } | null>(add ? {} : null);
  let removing = $state("");

  // A poll that started before a provider or routing save may answer after
  // it and bring back the old settings, which a later move() would send
  // back: saves go through the same guard, and no poll starts during one.
  const guard = newest();
  // Who does what (E-1730): the job open, and for which one a provider is added.
  let jobs = $state<Job[]>([]);
  let cell = $state<S["CellModel"][]>([]);
  // svelte-ignore state_referenced_locally
  let task = $state(job);
  let want = $state<Job["job"] | undefined>();
  const open = $derived(jobs.find((j) => j.job === task));
  async function loadJobs() {
    try {
      [jobs, cell] = await Promise.all([api.GET("/v0/models/jobs").then(must), api.GET("/v0/models/cell").then(must)]);
    } catch (e) {
      if (!jobs.length) failed = e;
    }
  }
  async function setJob(name: Job["job"], way: S["ModelWay"]) {
    // The page's own look every five seconds waits, or it would pass this answer.
    saving = true;
    try {
      const answer = await guard(api.PUT("/v0/models/jobs/{job}", { params: { path: { job: name } }, body: way }));
      if (answer !== STALE) models = must(answer);
      await loadJobs();
      task = undefined;
      note = { text: "Saved. It holds within a minute." };
    } finally {
      saving = false;
    }
  }
  async function load() {
    if (saving) return;
    try {
      const answer = await guard(api.GET("/v0/models"));
      if (answer === STALE) return;
      models = must(answer);
      failed = null;
      if (fix) form = { provider: models.providers.find((p) => p.name === fix) };
      fix = "";
    } catch (e) {
      failed = e;
    }
  }
  // What each provider has (E-485), as of the cell's daily look: a saved one
  // without a fast model shows the one suggested, taken with one press.
  let offers = $state<S["OfferedModels"][]>([]);
  async function loadOffers() {
    try {
      void loadJobs();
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
      note = { bad: e };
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
    want = task = undefined;
    loadOffers();
    note = { text: body.provider !== "cell" ? `Saved. For about a minute, a call may still fail.${body.monthly ? ` AI costs at most ${body.monthly.toLocaleString("en", { style: "currency", currency, maximumFractionDigits: 0 })} a month.` : ""}` : "Saved. The model's file downloads once, then it answers." };
  }
  function fastFor(p: Provider) {
    const o = offers.find((x) => x.name === p.name);
    const m = !p.fast && o?.usual === p.model ? o.models.find((x) => x.name === o.fast) : undefined;
    return m && { name: m.name, less: cheaper(m, o?.models.find((x) => x.name === p.model)) };
  }
  const takeFast = (p: Provider, fast: string) =>
    change(async () => {
      await save({ name: p.name, provider: p.provider, baseUrl: p.baseUrl, model: p.model, fast });
      return `Saved. ${pretty(fast)} takes the quick work in a minute.`;
    });
  const remove = (p: Provider) =>
    change(async () => {
      const answer = await guard(api.DELETE("/v0/models/providers/{name}", { params: { path: { name: p.name } } }));
      if (answer === STALE) return undefined;
      models = must(answer);
      removing = "";
      return `${host(p)} is out. ${models.model ? `${pretty(models.model)} answers first now.` : "The agents wait for a new one."}`;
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
      ? ""
      : models?.pending
        ? `${pretty(models.model ?? "")} is ready in about a minute.`
        : "No model yet. The agents wait for one.",
  );
</script>

{#snippet brain(job: string, model: string, say: string)}
  <div class="j"><AppIcon title={pretty(model)} mark={mark(modelLogo(bare(model)))} size={28} /><span><small>{job}</small><b>{say}</b></span></div>
{/snippet}

<Sheet title="Models by task" icon="spark" wide {onclose}>
  <div {@attach keepEscape}>
    {#if open && !form}
      {#key open.job}<JobForm job={open} providers={models?.providers ?? []} {offers} {cell} save={setJob} onclose={() => (task = undefined)} onadd={() => ((want = open.job), (form = {}))} />{/key}
    {:else if form && (models || failed)}
      <!-- Not before they are here: it starts otherwise for the first one, whose name an existing one may have. -->
      <ProviderForm provider={form.provider} first={!models?.providers.length} {want} {currency} {save} onclose={() => ((form = null), (want = undefined))} />
    {:else if routing}
      {@const f = routing}
      <form class="frm" onsubmit={(e) => (e.preventDefault(), route())}>
        <h3 class="sh-h">How calls go</h3>
        {#if note?.bad}<Failure error={note.bad} doing="changing the models" />{/if}
        <label>Tokens per hour<input type="number" min="1" step="1" bind:value={f.tokensPerHour} placeholder="no limit" /><small>for each agent and app</small></label>
        <label>Model for long conversations<input bind:value={f.longModel} list="long-models" placeholder="provider/model" autocomplete="off" /><small>from 100,000 tokens on</small></label>
        <datalist id="long-models">{#each models?.providers ?? [] as p (p.name)}<option value={p.provider === "cell" ? p.model : `${p.name}/${p.model}`}></option>{/each}</datalist>
        {#if f.longModel.trim()}<label>Tokens it takes<input type="number" min="1" step="1" bind:value={f.longTokens} required placeholder="1000000" /><small>its context window</small></label>{/if}
        <div class="acts">
          <button class="b p" disabled={saving}>{saving ? "Saving …" : "Save"}</button>
          <button type="button" class="b" onclick={() => ((routing = null), (note = null))}>Cancel</button>
        </div>
      </form>
    {:else}
      {#if models}{#if lead}<p class="sh-p">{lead}</p>{/if}{:else if !failed}<p class="sh-p">Loading them …</p>{/if}
      {#if note}{#if note.bad}<Failure error={note.bad} doing="changing the models" />{:else}<Notice>{note.text}</Notice>{/if}{/if}
      {#if failed}<Failure error={failed} doing="loading the model providers" onretry={load} />{/if}
      {#if models?.providers.length}
        <Jobs {jobs} onjob={(j) => ((task = j.job), (note = null))} />
        <h3 class="sh-h">Providers</h3>
      {/if}
      {#each models?.providers ?? [] as p, i (p.name)}
        {@const s = p.provider !== "cell" ? fastFor(p) : undefined}
        {@const o = offers.find((x) => x.name === p.name)}
        {#if i}<div class="then"><Thread down state="rest" /><span>if it fails</span></div>{/if}
        <article class="pcard br" aria-label={host(p)}>
          <div class="h">
            {#if p.provider === "cell"}<span class="home"><Icon name="home" size={22} /></span>{:else}<AppIcon title={host(p)} mark={mark(hostLogo(p))} size={44} />{/if}
            <span class="n"><b>{host(p)}</b>{#if i === 0 && models!.providers.length > 1}<small>Answers first</small>{/if}</span>
            <span class="a">
              {#if i > 0}<button class="b ic" disabled={saving} onclick={() => move(i, -1)} aria-label="Move {host(p)} up" title="Earlier in the order"><Icon name="up" size={14} /></button>{/if}
              {#if i < models!.providers.length - 1}<button class="b ic dn" disabled={saving} onclick={() => move(i, 1)} aria-label="Move {host(p)} down" title="Later in the order"><Icon name="up" size={14} /></button>{/if}
              <button class="b" onclick={() => ((form = { provider: p }), (note = null))}>Change</button>
              <button class="b" disabled={saving} onclick={() => (removing = p.name)}>Remove</button>
            </span>
          </div>
          <div class="js">
            {@render brain(JOB.think, p.model, pretty(p.model))}
            {@render brain(JOB.quick, p.fast || p.model, p.fast ? pretty(p.fast) : "The same one")}
            {#if o?.image}{@render brain(JOB.image, o.image, pretty(o.image))}{/if}
            {#if o?.video}{@render brain(JOB.video, o.video, pretty(o.video))}{/if}
          </div>
          {#if p.refused}<Notice kind="care">{p.refused.detail} {p.refused.next}</Notice>{/if}
          {#if s}<div class="tip"><span>{pretty(s.name)} does quick work{s.less ? ` ${s.less}` : ""}.</span><button class="b" disabled={saving} onclick={() => takeFast(p, s.name)}>Use it</button></div>{/if}
          {#if removing === p.name}
            <div class="cfm"><span>{models!.providers.length > 1 ? `${host(models!.providers[i === 0 ? 1 : 0]!)} answers then.` : "Then agents and apps get no answer."} {p.provider === "cell" ? "" : "Its key goes too."}</span><button class="b p" disabled={saving} onclick={() => remove(p)}>Remove</button><button class="b" onclick={() => (removing = "")}>Keep</button></div>
          {/if}
        </article>
      {/each}
      {#if models}
        <div class="add"><Ghost title="Add a provider" sub="Or a model in your cell" onclick={() => ((form = {}), (note = null))} /></div>
        {#if models.providers.length}
          <div class="pcard">
            <Row icon="sliders" title="How calls go" note={[models.tokensPerHour ? `${tokens(models.tokensPerHour)} tokens an hour each` : "No hourly limit", models.longContext ? `long talks: ${pretty(models.longContext.model)}` : ""].filter(Boolean).join(" · ")}>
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
    gap: 26px;
    height: 32px;
    padding-left: 38px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .then > :global(.th) {
    flex: none;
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
