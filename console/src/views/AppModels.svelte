<script lang="ts">
  // The AI of an app (E-447): the models it calls under names of its own and the cell's speech.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { obj, open, type Change } from "../lib/change";
  import { itemPath } from "../lib/route";
  import { plural } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  type App = components["schemas"]["App"];
  // act runs an action and puts what became of it on the page; outcome says
  // what the API made of a change. asking is the page's one request at a time.
  type Act = (what: () => Promise<{ text: string; task?: string }>) => Promise<void>;
  import { answeredBy, answering, fastModel, modelLogo, sum, target, usageLine, usageOf, type AppModel as AiModel, type ModelUsage } from "../lib/aimodels";
  import { money } from "../lib/deploy";

  let {
    app,
    admin,
    me,
    changes,
    act,
    outcome,
    asking = $bindable(),
  }: { app: App; admin: boolean; me: string; changes: Change[]; act: Act; outcome: (c: Change) => { text: string }; asking: boolean } = $props();
  const why = (e: unknown) => (e instanceof Error ? e.message : String(e));
  const title = $derived(app.title || app.name);
  const path = $derived({ params: { path: { name: app.name } } });

  // What the owner's apps together may spend on the models (E-492).
  let aiLimit = $state<components["schemas"]["MyModels"]>();
  $effect(() => {
    if (app.owner === me && aiModels.length) api.GET("/v0/me/models").then((r) => (aiLimit = r.data), () => {});
  });
  // The models it calls under names of its own, and the cell's speech
  // (E-447). An admin points a name at another model: a change of the app
  // that restarts nothing, since the app sends the same name.
  const aiModels = $derived.by(() => {
    const list = obj(obj(app.spec).needs).models;
    return (Array.isArray(list) ? list.map(obj) : []) as AiModel[];
  });
  const speaks = $derived(obj(obj(app.spec).needs).speech === true);
  const aiAsked = $derived(changes.find((c) => open(c) && c.action === "update" && "models" in obj(obj(c.patch).needs)));
  // The model a change on its way gives a name, when it gives another.
  const aiAskedFor = $derived.by(() => {
    const list = obj(obj(aiAsked?.patch).needs).models;
    return new Map(((Array.isArray(list) ? list.map(obj) : []) as AiModel[]).map((m) => [m.name, target(m)]));
  });
  let aiView = $state<{ models: components["schemas"]["Models"] | null; cell: components["schemas"]["CellModel"][]; usage: ModelUsage[]; failed?: string } | null>(null);
  $effect(() => {
    if (!admin || (!aiModels.length && !speaks)) return;
    const account = `app-${app.name}`;
    let gone = false;
    async function read() {
      try {
        const [m, c, u] = await Promise.all([api.GET("/v0/models"), api.GET("/v0/models/cell"), api.GET("/v0/models/usage")]);
        const v = { models: must(m), cell: must(c), usage: must(u).accounts.find((a) => a.account === account)?.models ?? [] };
        if (!gone) aiView = v;
      } catch (e) {
        if (!gone) aiView = { models: null, cell: [], usage: [], failed: why(e) };
      }
    }
    read();
    const t = setInterval(read, 60000);
    return () => {
      gone = true;
      clearInterval(t);
    };
  });
  const heard = $derived(aiView?.usage.filter((u) => u.operation === "transcription") ?? []);
  const spoken = $derived(aiView?.usage.filter((u) => u.operation === "speech") ?? []);
  // The models an admin may pick: the cell's usual and fast one (E-485),
  // each provider's own, and the models the cell runs; any other model of a
  // provider by its name.
  const aiChoices = $derived([
    { value: "default", model: "The cell's usual model", by: `thinks things through${aiView?.models?.model ? `, now ${aiView.models.model}` : ""}` },
    { value: "fast", model: "The cell's fast model", by: `short, simple work${aiView?.models?.model ? `, now ${fastModel(aiView.models)}` : ""}` },
    ...(aiView?.models?.providers.filter((p) => p.provider !== "cell").map((p) => ({ value: `${p.name}/${p.model}`, model: p.model, by: `from ${p.name}` })) ?? []),
    ...(aiView?.cell.filter((m) => !m.embeddings).map((m) => ({ value: m.model, model: m.model, by: "runs in the cell" })) ?? []),
  ]);
  let aiEditing = $state<{ name: string; pick: string; other: string } | null>(null);
  function editModel(m: AiModel) {
    const t = target(m);
    aiEditing = aiChoices.some((c) => c.value === t) ? { name: m.name, pick: t, other: "" } : { name: m.name, pick: "other", other: t };
  }
  async function saveModel(e: SubmitEvent) {
    e.preventDefault();
    const d = aiEditing;
    if (asking || !d) return;
    const model = (d.pick === "other" ? d.other : d.pick).trim();
    const was = aiModels.find((m) => m.name === d.name);
    if (!model || !was || model === target(was)) {
      aiEditing = null;
      return;
    }
    asking = true;
    const list = aiModels.map((m) => (m.name === d.name ? { name: m.name, ...(model === "default" ? {} : { model }) } : m));
    await act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { needs: { models: list } }, reason: `Its ${d.name} model is now ${model}, from the console` } }));
      aiEditing = null;
      return outcome(c);
    });
    asking = false;
  }
</script>

{#if aiModels.length || speaks}
  {@const known = aiView?.models ?? null}
  <section class="sec" aria-labelledby="h-ai">
    <div class="sec-head">
      <h2 id="h-ai">AI</h2>
      <span>{[aiModels.length ? plural(aiModels.length, "model") : "", speaks ? "dictation and reading aloud" : ""].filter(Boolean).join(", ")}, with a key of its own</span>
      {#if aiAsked}<span class="end"><a class="muted" href={itemPath("/changes", aiAsked.name)}>A change of its models is on its way</a></span>{/if}
    </div>
    {#if aiLimit}<p class="hint" class:fail={!!aiLimit.closed || aiLimit.reached}>{aiLimit.closed ?? `Counts toward your AI limit: ${money(aiLimit.spent, aiLimit.currency)} of ${money(aiLimit.limit, aiLimit.currency)} used this month by all your own apps.${aiLimit.reached ? " It is used up: the app gets no answer until next month, or until an admin raises it." : ""}`}</p>{/if}
    <ul class="list ports">
      {#each aiModels as m, i (m.name)}
        {@const t = target(m)}
        {@const used = sum(usageOf(answering(t, known), aiView?.usage ?? []))}
        <li class="port reach ai">
          <span class="plug"><Logo keys={modelLogo(answering(t, known))} icon="spark" size={32} title={t} /></span>
          <span class="txt">
            {m.name}
            <small>Answered by {answeredBy(t, known)}{i === 0 && aiModels.length > 1 ? "; also any name it does not declare" : ""}.</small>
            {#if aiAsked && aiAskedFor.has(m.name) && aiAskedFor.get(m.name) !== t}
              <a class="asked" href={itemPath("/changes", aiAsked.name)}><Tag>Asked for</Tag>{answeredBy(aiAskedFor.get(m.name) ?? "", known)}</a>
            {/if}
          </span>
          <span class="where">
            {#if aiView && !aiView.failed}<small class="use">{used.requests ? usageLine(used) : "No calls since the gateway started"}</small>{/if}
            {#if admin && !aiAsked && aiEditing?.name !== m.name}
              <button class="go" onclick={() => editModel(m)}>Change model<Icon name="arrow" size={13} stroke={2.2} /></button>
            {/if}
          </span>
          {#if aiEditing?.name === m.name}
            <form class="form swap" onsubmit={saveModel}>
              <fieldset class="picks">
                <legend class="vh">Model for {m.name}</legend>
                {#each aiChoices as c (c.value)}
                  <label class="pick" class:on={aiEditing.pick === c.value}>
                    <input type="radio" name="ai-pick" value={c.value} bind:group={aiEditing.pick} />
                    <span class:mono={c.value !== "default" && c.value !== "fast"}>{c.model}</span><small>{c.by}</small>
                  </label>
                {/each}
                <label class="pick" class:on={aiEditing.pick === "other"}>
                  <input type="radio" name="ai-pick" value="other" bind:group={aiEditing.pick} />
                  <span>Another model of a provider</span>
                </label>
              </fieldset>
              {#if aiEditing.pick === "other"}
                <label class="field">
                  Provider and model
                  <input class="mono" bind:value={aiEditing.other} required maxlength="128" placeholder="anthropic/claude-haiku-4-5" autocomplete="off" spellcheck="false" />
                </label>
              {/if}
              <small class="muted">{title} keeps sending the name {m.name}, so it switches without a restart.</small>
              <span class="row">
                <Button type="submit" size="sm" disabled={asking}>Switch</Button>
                <Button kind="plain" size="sm" onclick={() => (aiEditing = null)}>Cancel</Button>
              </span>
            </form>
          {/if}
          <details class="raw">
            <summary>For its maintainers</summary>
            <dl>
              <dt>Name it sends</dt><dd>{app.name}/{m.name}</dd>
              <dt>Template</dt><dd>{`{{ .models.names.${m.name} }}`}</dd>
              <dt>Model</dt><dd>{t}</dd>
            </dl>
          </details>
        </li>
      {/each}
      {#if speaks}
        <li class="port reach ai">
          <span class="plug"><Icon name="mic" size={16} stroke={2} /></span>
          <span class="txt">
            Dictation and reading aloud
            <small>Writes down what is said and reads text aloud, inside the cell.</small>
          </span>
          <span class="where">
            {#if aiView && !aiView.failed}<small class="use">{heard.length || spoken.length ? [...heard, ...spoken].map(usageLine).join(", ") : "Nothing yet since the gateway started"}</small>{/if}
          </span>
          <details class="raw">
            <summary>For its maintainers</summary>
            <dl>
              <dt>Transcription</dt><dd>POST {`{{ .speech.url }}`}/audio/transcriptions, model {`{{ .speech.transcriptionModel }}`}</dd>
              <dt>Voice</dt><dd>POST {`{{ .speech.url }}`}/audio/speech, model {`{{ .speech.speechModel }}`}, WAV</dd>
            </dl>
          </details>
        </li>
      {/if}
    </ul>
    {#if aiView?.failed}<p class="quiet-note tip">Its usage is not readable now: {aiView.failed}</p>{/if}
  </section>
{/if}

<style>




  .quiet-note {
    margin: 0 0 12px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .quiet-note.tip {
    margin: 10px 0 0;
  }
  .txt {
    flex: 1 1 140px;
    min-width: 0;
  }
  .txt small {
    display: block;
    font-size: 12px;
    color: var(--color-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  /* A port: its number on the cell's address, where it leads, how it stands. */
  .port {
    display: grid;
    grid-template-columns: minmax(150px, auto) minmax(0, 1fr) auto;
    align-items: center;
    gap: 6px 18px;
    padding: 12px 18px 12px 15px;
    border-left: 3px solid transparent;
  }
  .plug {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--color-muted);
  }
  .where {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    justify-self: end;
  }
  .raw {
    grid-column: 2 / -1;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .raw summary {
    cursor: pointer;
    width: max-content;
  }
  .raw dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 2px 12px;
    margin: 6px 0 0;
  }
  .raw dd {
    margin: 0;
    font-family: var(--font-mono);
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .muted {
    color: var(--color-muted);
  }
  summary {
    font-size: 13px;
    color: var(--color-text);
    cursor: pointer;
  }
  details[open] summary {
    margin-bottom: 12px;
  }
  /* What the app reaches: an icon, the name a person gave it, its address. */
  .port.reach {
    grid-template-columns: 32px minmax(0, 1fr) auto;
  }
  /* A model the app calls: what answers its name and what it used. */
  .ai .use {
    font-size: 12.5px;
    color: var(--color-muted);
    font-variant-numeric: tabular-nums;
  }
  .ai .txt small {
    white-space: normal;
  }
  .ai .asked {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    margin-top: 4px;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .ai .swap {
    grid-column: 2 / -1;
    gap: 8px;
    max-width: 520px;
  }
  .swap .pick small {
    font-size: 12px;
    color: var(--color-muted);
  }
  .swap .row {
    display: inline-flex;
    gap: 8px;
  }
  @media (max-width: 640px) {
    .ai .where {
      grid-column: 2 / -1;
      justify-self: start;
      flex-wrap: wrap;
    }
  }
  .reach .plug {
    display: inline-grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
  }
  @media (max-width: 640px) {
    .port.reach {
      grid-template-columns: 32px minmax(0, 1fr) auto;
    }
    .port.reach .raw {
      grid-column: 2 / -1;
    }
    .port.reach .txt {
      grid-row: auto;
      grid-column: 2;
    }
    .port.reach .where {
      grid-row: auto;
      grid-column: 2 / -1;
    }
    .port {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .port .txt {
      grid-row: 2;
      grid-column: 1 / -1;
    }
    .port .where {
      grid-row: 3;
      grid-column: 1 / -1;
      justify-self: start;
    }
  }
  .hint {
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .form {
    display: grid;
    gap: 14px;
    justify-items: start;
  }
  .form .field {
    justify-self: stretch;
  }
  .picks {
    display: grid;
    justify-self: stretch;
    margin: 0;
    padding: 0;
    border: 0;
  }
  .pick {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 12px;
    border-radius: var(--radius-control);
    cursor: pointer;
  }
  .pick span {
    flex: 1;
  }
  .pick.on {
    background: var(--color-agent-wash);
  }
  .pick input {
    margin: 0;
    accent-color: var(--color-agent);
  }
</style>
