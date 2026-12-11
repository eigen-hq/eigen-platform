<script lang="ts">
  // One model provider in a drawer (E-280, E-485): its key first, then its
  // two models, read from its own list: the usual one and a fast one for
  // short, simple work. Both come suggested with their prices; saving
  // takes them.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { cheaper, perMillion } from "../lib/prices";
  import { modelLogo } from "../lib/aimodels";
  import { newest, STALE } from "../lib/newest";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Logo from "../lib/ui/Logo.svelte";

  type Provider = components["schemas"]["ModelProviderView"];
  type Body = components["schemas"]["ModelsRequest"];
  type Offer = components["schemas"]["OfferedModels"];
  let { provider, first, onclose, save }: { provider?: Provider; first: boolean; onclose: () => void; save: (body: Body) => Promise<void> } = $props();

  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));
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
  let failed = $state("");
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
      (e) => (failed = `Its list of models is not there: ${msg(e)}. Type the names instead.`),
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
      failed = msg(e);
      following = false;
    }
  }
  // Another kind, address or key is another list.
  function reset() {
    if (fresh) offer = null;
  }
  function changeKind() {
    if (!known && f.provider !== "anthropic" && f.name === "anthropic") f.name = "";
    reset();
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    failed = "";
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
      failed = msg(e);
    } finally {
      busy = "";
    }
  }
</script>

{#snippet price(name: string, than = "")}
  {@const m = of(name)}
  {@const less = than && m ? cheaper(m, of(than)) : ""}
  {#if m?.output != null}<small>{perMillion(m)}{less ? `, ${less} than the usual one` : ""}</small>{:else if name && offer}<small>No list says its price; set it under Budget if one bounds the agents.</small>{/if}
{/snippet}

<Drawer title={known ? `Provider ${f.name}` : "Add a provider"} {onclose}>
  <form class="form" onsubmit={submit}>
    {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
    <label class="field">Provider<select bind:value={f.provider} onchange={changeKind} disabled={!!busy}><option value="anthropic">Anthropic</option><option value="openai">OpenAI-compatible</option><option value="cell">Open model in the cell</option></select></label>
    <label class="field">Name<input class="mono" bind:value={f.name} disabled={known || !!busy} required={!own} pattern={"[a-z]([a-z0-9\\-]{0,22}[a-z0-9])?"} placeholder={own ? "open" : f.provider} autocomplete="off" /><small>its models are name/model for agents, tasks and keys</small></label>
    {#if own}
      <p class="note">Runs an open model on the cell's own processors: no key, no provider, nothing leaves the cell. It answers slower than a provider, one task at a time, and its first start downloads 2.5 GB.</p>
    {:else}
      <label class="field">Address<input type="url" bind:value={f.baseUrl} oninput={reset} disabled={!!busy} required={f.provider === "openai"} placeholder={f.provider === "openai" ? "https://api.openai.com/v1" : "https://api.anthropic.com"} autocomplete="off" /></label>
      <label class="field">Key<input type="password" bind:value={f.apiKey} oninput={reset} disabled={!!busy} required={fresh && f.provider === "anthropic"} autocomplete="new-password" placeholder={fresh ? "" : "empty keeps the key"} /></label>
    {/if}
    {#if choosing}
      <fieldset class="levels" disabled={!!busy}>
        <legend>Its models</legend>
        {#if offer && !f.model}<p class="hint">No clear pick here, so choose the usual one. A fast one of the same maker follows where there is one.</p>{/if}
        <div class="level">
          <Logo keys={modelLogo(f.model)} icon="spark" size={32} title={f.model} />
          <label class="field"><span><b>Usual</b>: thinks things through</span>
            {#if list.length}
              <select class="mono" bind:value={f.model} onchange={changeUsual} required>
                {#if !f.model}<option value="" disabled>Choose a model</option>{/if}
                {#if f.model && !list.some((m) => m.name === f.model)}<option value={f.model}>{f.model}</option>{/if}
                {#each list as m (m.name)}<option value={m.name}>{m.name}</option>{/each}
              </select>
            {:else}
              <input class="mono" bind:value={f.model} required autocomplete="off" spellcheck="false" />
            {/if}
            {@render price(f.model)}
          </label>
        </div>
        <div class="level">
          <Logo keys={modelLogo(f.fast || f.model)} icon="spark" size={32} title={f.fast || f.model} />
          <label class="field"><span><b>Fast</b>: short, simple work, cheaper</span>
            {#if list.length}
              <select class="mono" bind:value={f.fast} onchange={() => (picked = true)}>
                <option value="">None, the usual one</option>
                {#if f.fast && !list.some((m) => m.name === f.fast)}<option value={f.fast}>{f.fast}</option>{/if}
                {#each list.filter((m) => m.name !== f.model) as m (m.name)}<option value={m.name}>{m.name}{m.name === suggested ? " (suggested)" : ""}</option>{/each}
              </select>
            {:else}
              <input class="mono" bind:value={f.fast} placeholder="none, the usual one" autocomplete="off" spellcheck="false" />
            {/if}
            {@render price(f.fast, f.model)}
          </label>
        </div>
        {#if suggested && f.fast !== suggested}
          <p class="hint">Suggested as the fast one: <button type="button" class="link mono" onclick={() => ((f.fast = suggested), (picked = true))}>{suggested}</button></p>
        {/if}
      </fieldset>
    {/if}
    <div class="buttons">
      <Button type="submit" disabled={!!busy || following}>{busy === "asking" ? "Asking the provider" : busy ? "Saving" : own ? "Save" : !choosing ? "See its models" : fresh ? "Use these models" : "Save"}</Button>
      <Button kind="plain" onclick={onclose}>Cancel</Button>
    </div>
  </form>
</Drawer>

<style>
  .form {
    display: grid;
    gap: 16px;
  }
  .field small,
  .hint {
    color: var(--color-muted);
    font-size: 12.5px;
  }
  .hint {
    margin: 0;
  }
  .note {
    margin: 0;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-ok-tile);
    color: var(--color-ink);
  }
  .levels {
    display: grid;
    gap: 16px;
    min-width: 0;
    margin: 0;
    padding: 12px 14px 14px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
  }
  legend {
    padding: 0 4px;
    font-size: 13px;
  }
  .level {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 12px;
  }
  .level b {
    color: var(--color-ink);
    font-weight: 600;
  }
  .level select {
    width: 100%;
    font-size: 13px;
    text-overflow: ellipsis;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-ink);
    font-size: inherit;
    text-decoration: underline;
    text-underline-offset: 3px;
    cursor: pointer;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
</style>
