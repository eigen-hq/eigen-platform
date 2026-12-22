<script lang="ts">
  // One model provider, in the sheet of the providers (E-280, E-485): its
  // key first, then its two models, read from its own list: the usual one
  // and a fast one for short, simple work. Both come suggested with their
  // prices; saving takes them.
  import type { ComponentProps, Snippet } from "svelte";
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { cheaper, perMillion } from "../../lib/prices";
  import { modelLogo } from "../../lib/aimodels";
  import { mark } from "../../lib/logos";
  import { newest, STALE } from "../../lib/newest";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Kinds from "../../ds/page/Kinds.svelte";
  import { pretty } from "./words";
  import Failure from "../../lib/ui/Failure.svelte";

  type Provider = components["schemas"]["ModelProviderView"];
  type Body = components["schemas"]["ModelsRequest"];
  type Offer = components["schemas"]["OfferedModels"];
  let { provider, first, asks = false, tip, onclose, save }: { provider?: Provider; first: boolean; /** The first setup asks: its question stands above, and there is no way back to cancel to. */ asks?: boolean; /** Under the form, as long as it asks for a key. */ tip?: Snippet; onclose?: () => void; save: (body: Body) => Promise<void> } = $props();

  const msg = (e: unknown) => {
    const t = e instanceof Error ? e.message : String(e);
    // The refusal people meet most, in their words.
    return /answered 40[13]\b/.test(t) ? "The provider does not take this key. Copy it there once more, or make a new one." : t;
  };
  // svelte-ignore state_referenced_locally
  const known = !!provider;
  // A first provider is Anthropic's; a second one, more often another kind.
  // svelte-ignore state_referenced_locally
  const kind: Provider["provider"] = provider?.provider ?? (first ? "anthropic" : "openai");
  // svelte-ignore state_referenced_locally
  let f = $state({
    name: provider?.name ?? (first ? "anthropic" : ""),
    provider: kind,
    baseUrl: provider?.baseUrl ?? "",
    apiKey: "",
    model: provider && kind !== "cell" ? provider.model : "",
    fast: provider?.fast ?? "",
  });
  let offer = $state<Offer | null>(null);
  let busy = $state<"" | "asking" | "saving">("");
  let failed = $state<unknown>(null);
  // A fast model the admin picked stays when the usual one changes.
  // svelte-ignore state_referenced_locally
  let picked = $state(!!provider?.fast);

  const own = $derived(f.provider === "cell");
  // A saved provider at another type or address is asked like a new one.
  const fresh = $derived(!provider || f.provider !== provider.provider || f.baseUrl.trim() !== (provider.baseUrl ?? ""));
  // Its models show once its list is there; a saved one has them anyway.
  const choosing = $derived(!own && (!fresh || !!offer));
  const list = $derived((offer?.models ?? []).filter((m) => m.kind === "chat" || !m.kind).sort((a, b) => a.name.localeCompare(b.name)));
  const of = (name: string) => offer?.models.find((m) => m.name === name);
  const suggested = $derived(offer?.fast ?? "");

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
      (e) => (failed = new ApiError({ error: "Its list of models did not come", code: "upstream", detail: "You can go on without it: type the names of the models you want to use.", raw: msg(e) })),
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
  const KINDS: ComponentProps<typeof Kinds<Provider["provider"]>>["options"] = [
    { v: "anthropic", title: "Anthropic", note: "Claude", logos: ["claude"] },
    { v: "openai", title: "Another provider", note: "Any with an OpenAI-style API", logos: ["openai", "openrouter", "mistralai"] },
    { v: "cell", title: "Your own cell", note: "Nothing leaves it", icon: "home" },
  ];
  // Its address names it, unless it has a name already.
  function nameIt() {
    if (!f.name.trim() && URL.canParse(f.baseUrl)) f.name = (new URL(f.baseUrl).hostname.split(".").at(-2) ?? "").replace(/[^a-z0-9-]/g, "");
  }
  function changeKind() {
    if (!known && f.provider !== "anthropic" && f.name === "anthropic") f.name = "";
    reset();
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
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
        return;
      }
      await save({
        name: f.name.trim() || undefined,
        provider: f.provider,
        ...(!own && { baseUrl: f.baseUrl.trim() || undefined, model: f.model.trim() || undefined, fast: f.fast.trim() || undefined, apiKey: f.apiKey || undefined }),
      });
    } catch (e) {
      failed = e;
    } finally {
      busy = "";
    }
  }
</script>

{#snippet price(name: string, than = "")}
  {@const m = of(name)}
  {@const less = than && m ? cheaper(m, of(than)) : ""}
  {#if m?.output != null}<small>{perMillion(m)}{less ? `, ${less}` : ""}</small>{:else if name && offer}<small>No known price. Set it under What a model costs.</small>{/if}
{/snippet}

<form class="frm" onsubmit={submit}>
  {#if !asks}<h3 class="sh-h">{known ? `Change ${f.name}` : "Add a provider"}</h3>{/if}
  {#if failed}<Failure error={failed} doing="reaching the provider" />{/if}
  <fieldset disabled={!!busy}>
    <legend>Where do the answers come from?</legend>
    <Kinds bind:value={f.provider} options={KINDS} label="Where the answers come from" onchange={changeKind} />
  </fieldset>
  {#if !asks || f.provider === "openai"}<div class:two={f.provider === "openai"}>
    {#if f.provider === "openai"}<label>Address<input type="url" bind:value={f.baseUrl} oninput={reset} onchange={nameIt} disabled={!!busy} required placeholder="https://api.openai.com/v1" autocomplete="off" /></label>{/if}
    <label>Name<input bind:value={f.name} disabled={known || !!busy} required={!own} pattern={"[a-z]([a-z0-9\\-]{0,22}[a-z0-9])?"} placeholder={own ? "open" : f.provider} autocomplete="off" /></label>
  </div>{/if}
  {#if own}
    <p class="sh-said">Slower than a provider, one task at a time. Downloads 2.5 GB once.</p>
  {:else}
    <label>Key<input type="password" bind:value={f.apiKey} oninput={reset} disabled={!!busy} required={fresh && f.provider === "anthropic"} autocomplete="new-password" placeholder={fresh ? "" : "empty keeps the key"} /><small>Stays in the cell. No agent or app sees it.</small></label>
    {#if f.provider === "anthropic"}
      <details open={!!f.baseUrl}><summary>Another address than Anthropic's own</summary><label>Address<input type="url" bind:value={f.baseUrl} oninput={reset} disabled={!!busy} placeholder="https://api.anthropic.com" autocomplete="off" /></label></details>
    {/if}
  {/if}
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
              {#each list as m (m.name)}<option value={m.name}>{pretty(m.name)}</option>{/each}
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
              {#each list.filter((m) => m.name !== f.model) as m (m.name)}<option value={m.name}>{pretty(m.name)}{m.name === suggested ? " (suggested)" : ""}</option>{/each}
            </select>
          {:else}
            <input bind:value={f.fast} placeholder="the same one" autocomplete="off" spellcheck="false" />
          {/if}
          {@render price(f.fast, f.model)}
        </label>
      </div>
      {#if suggested && f.fast !== suggested}
        <small>Suggested for quick work: <button type="button" class="lk" onclick={() => ((f.fast = suggested), (picked = true))}>{pretty(suggested)}</button></small>
      {/if}
    </fieldset>
  {/if}
  <div class="acts">
    <button class="b p" disabled={!!busy || following}>{busy === "asking" ? "Asking the provider …" : busy ? "Saving …" : own ? "Save" : !choosing ? "See its models" : fresh ? "Use these models" : "Save"}</button>
    {#if onclose}<button type="button" class="b" onclick={onclose}>Cancel</button>{/if}
  </div>
  {#if !own}{@render tip?.()}{/if}
</form>

<style>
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
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
</style>
