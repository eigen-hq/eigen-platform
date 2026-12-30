<script lang="ts">
  // One model provider, in the sheet of the providers (E-280, E-485): its
  // key first, then its two models, read from its own list: the usual one
  // and a fast one for short, simple work. Both come suggested with their
  // prices; saving takes them.
  import { tick, type ComponentProps, type Snippet } from "svelte";
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { cheaper, perMillion } from "../../lib/prices";
  import { modelLogo } from "../../lib/aimodels";
  import { mark } from "../../lib/logos";
  import { newest, STALE } from "@cell/ui/newest";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Kinds from "../../ds/page/Kinds.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Step from "../../ds/page/Step.svelte";
  import { fetches, fetching } from "../../lib/fetching";
  import { AI_SERVICES, ANTHROPIC, serviceOf } from "../../lib/keyhelp";
  import Amount from "./Amount.svelte";
  import OpenModels from "./OpenModels.svelte";
  import { runModel } from "./openmodels";
  import { JOB, type Job } from "./JobIcon.svelte";
  import { pretty } from "./words";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { signOf } from "../../lib/spend";

  type Provider = components["schemas"]["ModelProviderView"];
  type Body = components["schemas"]["ModelsRequest"];
  type Offer = components["schemas"]["OfferedModels"];
  let { provider, first, want, currency = "USD", asks = false, mine, onclose, save }: { provider?: Provider; first: boolean; /** The job it is for (E-1730). */ want?: Job["job"]; /** The budget's. */ currency?: string; /** The first setup asks: its question stands above, and there is no way back to cancel to. */ asks?: boolean; /** How the assistant a person already pays for does the work instead (E-893). */ mine?: Snippet; onclose?: () => void; save: (body: Body) => Promise<void> } = $props();

  // svelte-ignore state_referenced_locally
  const known = !!provider;
  // A first provider is Anthropic's; a second one, more often another kind.
  // svelte-ignore state_referenced_locally
  const kind: Provider["provider"] = provider?.provider ?? (first && !want ? "anthropic" : "openai");
  // svelte-ignore state_referenced_locally
  let f = $state({
    name: provider?.name ?? (first && !want ? "anthropic" : ""),
    provider: kind,
    baseUrl: provider?.baseUrl ?? "",
    apiKey: "",
    model: provider && kind !== "cell" ? provider.model : "",
    fast: provider?.fast ?? "",
  });
  // svelte-ignore state_referenced_locally
  let choice = $state<Provider["provider"] | "mine">(kind);
  let offer = $state<Offer | null>(null);
  let busy = $state<"" | "asking" | "saving">("");
  let failed = $state<unknown>(null);
  // A fast model the admin picked stays when the usual one changes.
  // svelte-ignore state_referenced_locally
  let picked = $state(!!provider?.fast);

  // The first setup names the services people know and leads to their keys;
  // any other one is an address and a key.
  // One for pictures or videos starts at the service that has the most of them.
  // svelte-ignore state_referenced_locally
  let service = $state(want ? "openrouter" : AI_SERVICES[0]!.id);
  // svelte-ignore state_referenced_locally
  let went = $state(asks && kind === "anthropic" && fetching(ANTHROPIC.id));
  const guide = $derived(!asks ? undefined : f.provider === "anthropic" ? ANTHROPIC : f.provider === "openai" ? AI_SERVICES.find((s) => s.id === service) : undefined);
  $effect(() => {
    if (!asks || f.provider !== "openai") return;
    f.baseUrl = guide?.baseUrl ?? "";
    f.name = guide?.id ?? "";
    f.apiKey = "";
    went = !!guide && fetching(guide.id);
    offer = null;
  });

  // A further one takes its address and name from the service, too.
  const plain = $derived(!asks && !provider && f.provider === "openai");
  $effect(() => {
    if (!plain) return;
    const s = AI_SERVICES.find((x) => x.id === service);
    [f.baseUrl, f.name] = [s?.baseUrl ?? "", s?.id ?? ""];
    offer = null;
  });

  // Whoever comes back from there, also in another tab, goes on where they left (E-1520).
  function go() {
    went = true;
    if (guide) fetches(guide.id);
    // The field for it is there now, and in sight also in a small place.
    void tick().then(() => key?.focus());
  }
  let key = $state<HTMLInputElement>();

  /** The way to the provider is still ahead: its words, the field and the limit come once they were there (E-1334). */
  const ahead = $derived(!!guide && !went);

  const own = $derived(f.provider === "cell");
  /** The model the cell runs itself (E-1560). */
  let open = $state<components["schemas"]["OpenModel"]>();
  // A saved provider at another type or address is asked like a new one.
  const fresh = $derived(!provider || f.provider !== provider.provider || f.baseUrl.trim() !== (provider.baseUrl ?? ""));
  // Its models show once its list is there; a saved one has them anyway.
  const choosing = $derived(!own && (!fresh || !!offer));
  const list = $derived((offer?.models ?? []).filter((m) => m.kind === "chat" || !m.kind).sort((a, b) => a.name.localeCompare(b.name)));
  const of = (name: string) => offer?.models.find((m) => m.name === name);
  const suggested = $derived(offer?.fast ?? "");

  // The first one that costs money comes with a limit for the month
  // (E-897); empty is none.
  let monthly = $state<number | null>(50);
  const limits = $derived(first && f.provider !== "cell");

  const asked = newest();
  async function ask(model: string) {
    const answer = await asked(
      api.POST("/v0/models/offered", { body: { name: f.name.trim() || undefined, provider: f.provider, baseUrl: f.baseUrl.trim() || undefined, apiKey: f.apiKey || undefined, model: model || undefined } }),
    );
    return answer === STALE ? null : must(answer);
  }
  // A saved provider answers from the cell's last look, without its key.
  if (known && kind !== "cell") {
    // svelte-ignore state_referenced_locally
    ask(f.model).then(
      (o) => o && (offer = o),
      (e) => (failed = new ApiError({ error: "Its list of models did not come", code: "upstream", detail: "You can go on without it: type the names of the models you want to use.", raw: e instanceof ApiError ? e.problem.raw : String(e) })),
    );
  }
  // Saving waits for the fast model that goes with another usual one.
  let following = $state(false);
  async function changeUsual() {
    if (!picked) f.fast = "";
    following = true;
    try {
      const o = await ask(f.model);
      if (!o) return;
      offer = o;
      if (!picked && fresh) f.fast = o.fast ?? "";
      following = false;
    } catch (e) {
      failed = e;
      following = false;
    }
  }
  // Another kind, address or key is another list.
  function reset() {
    if (fresh) offer = null;
  }
  // Where the answers come from, by logo; any provider that speaks the same
  // API as OpenAI goes under the second.
  // svelte-ignore state_referenced_locally
  const KINDS: ComponentProps<typeof Kinds<Provider["provider"] | "mine">>["options"] = [
    { v: "anthropic", title: "Anthropic", note: "Claude", logos: ["claude"] },
    { v: "openai", title: "Another provider", note: asks ? "OpenAI, Mistral and others" : "Any with an OpenAI-style API", logos: ["openai", "openrouter", "mistralai"] },
    { v: "cell", title: "Your own cell", note: "Nothing leaves it", icon: "home" },
    ...(mine ? [{ v: "mine" as const, title: "Your own assistant", note: "The one you already pay for", icon: "user" as const }] : []),
  ];
  // Its address names it, unless it has a name already.
  function nameIt() {
    if (!f.name.trim() && URL.canParse(f.baseUrl)) f.name = (new URL(f.baseUrl).hostname.split(".").at(-2) ?? "").replace(/[^a-z0-9-]/g, "");
  }
  function changeKind() {
    if (choice === "mine" || choice === f.provider) return;
    f.provider = choice;
    // With the name of another kind it would replace that provider, and at its address it would hand over the key.
    if (!known) f.name = first && choice === "anthropic" ? "anthropic" : "";
    f.baseUrl = provider?.provider === choice ? (provider.baseUrl ?? "") : "";
    f.apiKey = "";
    went = asks && f.provider === "anthropic" && fetching(ANTHROPIC.id);
    reset();
  }

  async function submit() {
    if (busy) return;
    failed = null;
    busy = !own && !choosing ? "asking" : "saving";
    try {
      if (busy === "asking") {
        const o = await ask("");
        if (!o) return;
        offer = o;
        f.model = o.usual ?? "";
        f.fast = o.fast ?? "";
        picked = false;
        // The first setup takes what the list suggests; AI changes it at any time.
        if (!asks || !f.model) return;
        busy = "saving";
      }
      // One found by its link runs first; the ones offered start by name.
      if (own && open && !open.says && !open.running) await runModel(open);
      await save({
        name: f.name.trim() || undefined,
        provider: f.provider,
        ...(limits && { monthly: monthly || 0 }),
        ...(own && open && { model: `cell-${open.name}` }),
        ...(!own && { baseUrl: f.baseUrl.trim() || undefined, model: f.model.trim() || undefined, fast: f.fast.trim() || undefined, apiKey: f.apiKey || undefined }),
      });
    } catch (e) {
      failed = e;
      // The setup shows models only to who has to choose another one.
      if (asks && !(e instanceof ApiError && ["ai-model", "ai-refused"].includes(e.problem.code))) offer = null;
    } finally {
      busy = "";
    }
  }
</script>

{#snippet price(name: string, than = "")}
  {@const m = of(name)}
  {@const less = than && m ? cheaper(m, of(than)) : ""}
  {#if m?.output != null}<small>{perMillion(m)}{less ? `, ${less}` : ""}</small>{:else if name && offer}<small>I do not know its price and count it as expensive. You can set it later.</small>{/if}
{/snippet}

<form class="frm" onsubmit={(e) => (e.preventDefault(), void submit())}>
  {#if !asks}<h3 class="sh-h">{known ? `Change ${f.name}` : "Add a provider"}</h3>{/if}
  {#if !failed && provider?.refused}
    {@const at = serviceOf(provider)}
    <Notice kind="care">{#if provider.refused.reason === "refused"}Create a new key {#if at}<a class="lk" href={at.keys} target="_blank" rel="noreferrer">at {at.title} ↗</a>{:else}in your account there{/if} and enter it here.{:else if provider.refused.reason === "unknown"}It does not have {pretty(provider.model)}{provider.fast ? ` or ${pretty(provider.fast)}` : ""} any more. Choose another one below.{:else}There is nothing to change here. Add credit {#if at?.credit}<a class="lk" href={at.credit} target="_blank" rel="noreferrer">at {at.title} ↗</a>{:else}in your account there{/if}, or raise the limit there.{/if}</Notice>
  {/if}
  <fieldset disabled={!!busy} role="none">
    <legend>Where do the answers come from?</legend>
    <Kinds bind:value={choice} options={KINDS} label="Where do the answers come from?" onchange={changeKind} />
  </fieldset>
  {#if choice === "mine"}{@render mine?.()}{:else}
  {#if asks && f.provider === "openai"}<span class="which"><Seg bind:value={service} options={[...AI_SERVICES.map((s): [string, string, string] => [s.id, s.title, s.logo]), ["other", "Another"]]} label="Which provider" /></span>{/if}
  {#if guide}
    {@const pasted = !!f.apiKey.trim()}
    <ol class="steps">
      <Step n={1} title="Open {guide.title} and sign in" note="Or create an account there, with your mail address. You pay {guide.title} for what I use." state={went || pasted ? "done" : "now"} always>
        <div class="go"><a class="b" class:p={!went && !pasted} href={guide.keys} target="_blank" rel="noreferrer" onclick={go}>Open {guide.title} <span aria-hidden="true">↗</span></a>{#if !went}<button type="button" class="lk" onclick={go}>I have the key already</button>{/if}</div>
      </Step>
      <Step n={2} title={went ? `Press “${guide.press}” and copy the key` : "Copy a key there"} note={went ? "It shows only once." : "It lets me think there for you, like a password. I show you what to press once you are there."} state={pasted ? "done" : went ? "now" : "later"}>
        {#if guide.credit}<p class="pay">Without some credit there I stay silent. <a class="lk" href={guide.credit} target="_blank" rel="noreferrer">Add credit ↗</a></p>{/if}
      </Step>
      <Step n={3} title="Paste it here" state={pasted ? "now" : "later"} always={went}>
        <label><span class="vh">Key</span><input type="password" bind:this={key} bind:value={f.apiKey} oninput={reset} disabled={!!busy} required autocomplete="new-password" /><small>Stays in the cell. No agent or app sees it.</small></label>
      </Step>
    </ol>
  {:else}
    {#if plain}{@const s = AI_SERVICES.find((x) => x.id === service)}
      <span class="which"><Seg bind:value={service} options={[...AI_SERVICES.map((x): [string, string, string] => [x.id, x.title, x.logo]), ["other", "Another"]]} label="Which provider" /></span>
      {#if s}<small>You get the key <a class="lk" href={s.keys} target="_blank" rel="noreferrer">at {s.title} ↗</a></small>{/if}
    {/if}
    {#if (!asks && !plain) || (f.provider === "openai" && service === "other")}<div class:two={f.provider === "openai"}>
      {#if f.provider === "openai"}<label>Address<input type="url" bind:value={f.baseUrl} oninput={reset} onchange={nameIt} disabled={!!busy} required placeholder="https://api.openai.com/v1" autocomplete="off" /></label>{/if}
      {#if !own}<label>Name<input bind:value={f.name} disabled={known || !!busy} required pattern={"[a-z]([a-z0-9\\-]{0,22}[a-z0-9])?"} placeholder={f.provider} autocomplete="off" /></label>{/if}
    </div>{/if}
    {#if own}
      <p class="sh-said">Free per question, and nothing leaves. It knows less than a provider's, and without a graphics card I need minutes for an answer.</p>
      <OpenModels bind:picked={open} start={kind === "cell" ? provider?.model.replace(/^cell-/, "") : ""} disabled={!!busy} />
    {:else}
      <label>Key<input type="password" bind:value={f.apiKey} oninput={reset} disabled={!!busy} required={fresh && f.provider === "anthropic"} autocomplete="new-password" placeholder={fresh ? "" : "empty keeps the key"} /><small>Stays in the cell. No agent or app sees it.</small></label>
      {#if f.provider === "anthropic"}
        <details open={!!f.baseUrl}><summary>Another address than Anthropic's own</summary><label>Address<input type="url" bind:value={f.baseUrl} oninput={reset} disabled={!!busy} placeholder="https://api.anthropic.com" autocomplete="off" /></label></details>
      {/if}
    {/if}
  {/if}
  <!-- Between the key and the models: where the eyes are, and where it is mended. -->
  {#if failed}<Failure error={failed} doing="reaching the provider" onretry={submit} />{/if}
  {#if choosing}
    <fieldset disabled={!!busy}>
      <legend>Its models</legend>
      {#if offer && !f.model}<small>Choose the one that thinks.</small>{/if}
      <div class="lvl">
        <AppIcon title={pretty(f.model || "model")} mark={mark(modelLogo(f.model))} size={32} />
        <label><span><b>Thinking</b></span>
          {#if list.length}
            <select bind:value={f.model} onchange={changeUsual} required>
              {#if !f.model}<option value="" disabled>Choose a model</option>{/if}
              {#if f.model && !list.some((m) => m.name === f.model)}<option value={f.model}>{pretty(f.model)}</option>{/if}
              {#each list as m}<option value={m.name}>{pretty(m.name)}</option>{/each}
            </select>
          {:else}
            <input bind:value={f.model} required autocomplete="off" spellcheck="false" />
          {/if}
          {@render price(f.model)}
        </label>
      </div>
      <div class="lvl">
        <AppIcon title={pretty(f.fast || f.model || "model")} mark={mark(modelLogo(f.fast || f.model))} size={32} />
        <label><span><b>Quick work</b></span>
          {#if list.length}
            <select bind:value={f.fast} onchange={() => (picked = true)}>
              <option value="">The same one</option>
              {#if f.fast && !list.some((m) => m.name === f.fast)}<option value={f.fast}>{pretty(f.fast)}</option>{/if}
              {#each list.filter((m) => m.name !== f.model) as m}<option value={m.name}>{pretty(m.name)}{#if m.name === suggested}{" "}(suggested){/if}</option>{/each}
            </select>
          {:else}
            <input bind:value={f.fast} placeholder="the same one" autocomplete="off" spellcheck="false" />
          {/if}
          {@render price(f.fast, f.model)}
        </label>
      </div>
      {#each [["image", offer?.image], ["video", offer?.video]] as const as [job, model] (job)}
        {#if model}<div class="lvl can"><AppIcon title={pretty(model)} mark={mark(modelLogo(model))} size={32} /><span><b>{JOB[job]}</b><small>{pretty(model)}</small></span></div>{/if}
      {/each}
      {#if suggested && f.fast !== suggested}
        <small>Suggested for quick work: <button type="button" class="lk" onclick={() => ((f.fast = suggested), (picked = true))}>{pretty(suggested)}</button></small>
      {/if}
    </fieldset>
  {/if}
  {#if limits && !ahead}
    <div class="cap">
      <span><b>At most a month</b><small>{monthly ? `${asks ? "I pause" : "All AI pauses"} there, and you hear before.` : `Nothing stops ${asks ? "me" : "it"} but your account there.`}</small></span>
      <Amount bind:value={monthly} label="At most a month" sign={signOf(currency)} />
    </div>
  {/if}
  {#if !ahead}<div class="acts">
    <button class="b p" disabled={!!busy || following || (own && !open)}>{busy === "asking" ? (asks ? "Connecting …" : "Asking the provider …") : busy ? "Saving …" : own ? "Save" : !choosing ? (asks ? "Connect" : "See its models") : fresh ? "Use these models" : "Save"}</button>
    {#if onclose}<button type="button" class="b" onclick={onclose}>Cancel</button>{/if}
  </div>{/if}
  {/if}
</form>

<style>
  .which :global(.seg2) {
    flex-wrap: wrap;
    background: var(--bg-page);
  }
  .steps {
    margin: var(--s2) 0 0;
    padding: 0;
  }
  .steps a.b {
    text-decoration: none;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2) var(--s4);
    font-size: var(--t-sm);
  }
  .pay {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
    text-wrap: pretty;
  }
  details {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  summary {
    cursor: pointer;
  }
  details label {
    margin-top: 8px;
  }
  .cap {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .cap span {
    display: grid;
    gap: 2px;
  }
  .cap b {
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
  }
  .lvl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 12px;
    align-items: start;
  }
  .lvl b {
    color: var(--ink);
    font-weight: 600;
  }
  .can {
    align-items: center;
  }
  .can span {
    display: grid;
    font-size: var(--t-cap);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
</style>
