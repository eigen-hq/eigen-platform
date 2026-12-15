<script lang="ts">
  // The AI of an app (E-447): the models it calls under names of its own
  // and the cell's speech. An admin points a name at another model: a
  // change of the app that restarts nothing, since the app sends the same
  // name. Model IDs, templates and token counts are one click deeper.
  import { distinct } from "./tech";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { answeredBy, answering, fastModel, modelLogo, sum, target, usageLine, usageOf, type AppModel as AiModel, type ModelUsage } from "../../../lib/aimodels";
  import { obj, open, type Change } from "../../../lib/change";
  import { money } from "../../../lib/deploy";
  import { mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Bar from "../../../ds/viz/Bar.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

  type App = components["schemas"]["App"];
  // act runs an action and puts what became of it on the page; outcome says
  // what the API made of a change. asking is the page's one request at a time.
  type Act = (what: () => Promise<{ text: string; task?: string }>) => Promise<void>;
  let {
    app,
    admin,
    me,
    changes,
    act,
    outcome,
    asking = $bindable(),
  }: { app: App; admin: boolean; me: string; changes: Change[]; act: Act; outcome: (c: Change) => { text: string }; asking: boolean } = $props();
  const title = $derived(app.title || app.name);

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

  // What the owner's apps together may spend on the models (E-492).
  let tries = $state(0);
  let aiLimit = $state<components["schemas"]["MyModels"]>();
  let limitFailed = $state<unknown>(null);
  $effect(() => {
    void tries;
    if (app.owner !== me || !aiModels.length) return;
    let gone = false;
    (async () => {
      try {
        const l = must(await api.GET("/v0/me/models"));
        if (!gone) [aiLimit, limitFailed] = [l, null];
      } catch (e) {
        if (!gone) limitFailed = e;
      }
    })();
    return () => (gone = true);
  });

  let aiView = $state<{ models: components["schemas"]["Models"] | null; cell: components["schemas"]["CellModel"][]; usage: ModelUsage[]; failed?: unknown } | null>(null);
  $effect(() => {
    void tries;
    if (!admin || (!aiModels.length && !speaks)) return;
    const account = `app-${app.name}`;
    let gone = false;
    async function read() {
      try {
        const [m, c, u] = await Promise.all([api.GET("/v0/models"), api.GET("/v0/models/cell"), api.GET("/v0/models/usage")]);
        const v = { models: must(m), cell: must(c), usage: must(u).accounts.find((a) => a.account === account)?.models ?? [] };
        if (!gone) aiView = v;
      } catch (e) {
        if (!gone) aiView = { models: null, cell: [], usage: [], failed: e };
      }
    }
    read();
    const t = setInterval(read, 60000);
    return () => {
      gone = true;
      clearInterval(t);
    };
  });
  const known = $derived(aiView?.models ?? null);
  const heard = $derived(aiView?.usage.filter((u) => u.operation === "transcription") ?? []);
  const spoken = $derived(aiView?.usage.filter((u) => u.operation === "speech") ?? []);

  // Who answers a name, in words: the model's own ID is one click deeper.
  function who(t: string): string {
    if (t === "default") return "The cell's usual model";
    if (t === "fast") return "The cell's fast model";
    if (t.startsWith("cell-")) return "A model the cell runs itself";
    const slash = t.indexOf("/");
    if (slash > 0) return `A model from ${t.slice(0, slash)}`;
    const hosted = known?.providers.find((p) => p.provider !== "cell");
    return hosted ? `A model from ${hosted.name}` : "Another model";
  }
  const logo = (t: string) => mark(modelLogo(answering(t, known)));

  // The models an admin may pick: the cell's usual and fast one (E-485),
  // each provider's own, and the models the cell runs; any other model of a
  // provider by its name.
  const aiChoices = $derived([
    { value: "default", model: "The cell's usual model", by: `Thinks things through${known?.model ? `, now ${known.model}` : ""}` },
    { value: "fast", model: "The cell's fast model", by: `Short, simple work${known?.model ? `, now ${fastModel(known)}` : ""}` },
    ...(known?.providers.filter((p) => p.provider !== "cell").map((p) => ({ value: `${p.name}/${p.model}`, model: p.model, by: `From ${p.name}` })) ?? []),
    ...(aiView?.cell.filter((m) => !m.embeddings).map((m) => ({ value: m.model, model: m.model, by: "Runs in the cell" })) ?? []),
  ]);
  let aiEditing = $state<{ name: string; pick: string; other: string } | null>(null);
  const pick = (v: string) => aiEditing && (aiEditing.pick = v);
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
      const c = must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: app.name } }, body: { patch: { needs: { models: list } }, reason: `Its ${d.name} model is now ${model}, from the console` } }));
      aiEditing = null;
      return outcome(c);
    });
    asking = false;
  }

  const counted = $derived(!!aiView && !aiView.failed);
  const techCells = $derived([
    ...aiModels.flatMap((m, i) => {
      const t = target(m);
      const used = sum(usageOf(answering(t, known), aiView?.usage ?? []));
      return [
        [`${m.name}: name it sends`, `${app.name}/${m.name}${i === 0 && aiModels.length > 1 ? ", and any name it does not declare" : ""}`],
        [`${m.name}: template`, `{{ .models.names.${m.name} }}`],
        [`${m.name}: answered by`, answeredBy(t, known)],
        ...(counted ? [[`${m.name}: used`, used.requests ? usageLine(used) : "No calls since the gateway started"]] : []),
      ] as [string, string][];
    }),
    ...(speaks
      ? ([
          ["Transcription", `POST {{ .speech.url }}/audio/transcriptions, model {{ .speech.transcriptionModel }}`],
          ["Voice", `POST {{ .speech.url }}/audio/speech, model {{ .speech.speechModel }}, WAV`],
        ] as [string, string][])
      : []),
  ]);
</script>

{#if aiModels.length || speaks}
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">It calls them under names of its own, with a key of its own.</span>
      <span class="ap-z">
        {#if aiAsked}<a class="zs wait" href={itemPath("/changes", aiAsked.name)}><i></i>A change of its models is on its way</a>
        {:else}<span class="zs ok"><i></i>{[aiModels.length ? plural(aiModels.length, "model") : "", speaks ? "speech" : ""].filter(Boolean).join(" and ")}</span>{/if}
      </span>
    </div>
  </div>

  {#if aiLimit}
    {@const full = !!aiLimit.closed || aiLimit.reached}
    <div class="ax-pic lim">
      <span class="ln"><b>Your AI limit</b><span>{money(aiLimit.spent, aiLimit.currency)} of {money(aiLimit.limit, aiLimit.currency)} this month</span></span>
      <Bar pct={aiLimit.limit ? (aiLimit.spent / aiLimit.limit) * 100 : 100} bad={full} label="{money(aiLimit.spent, aiLimit.currency)} of {money(aiLimit.limit, aiLimit.currency)} used this month" />
      <p class="ax-note" class:bad={full}>{aiLimit.closed ?? (aiLimit.reached ? "Used up: it gets no answer until next month, or until an admin raises it." : "All your own apps count toward it together.")}</p>
    </div>
  {:else if limitFailed}<Failure error={limitFailed} doing="reading your AI limit" onretry={() => tries++} />{/if}

  <div class="ax-card">
    {#each aiModels as m (m.name)}
      {@const t = target(m)}
      {@const used = sum(usageOf(answering(t, known), aiView?.usage ?? []))}
      {@const asked = aiAsked && aiAskedFor.has(m.name) && aiAskedFor.get(m.name) !== t ? aiAskedFor.get(m.name) : undefined}
      <Row title={m.name} note={[asked ? `Asked for: ${who(asked).toLowerCase()}` : who(t), counted ? (used.requests ? plural(used.requests, "call") : "no calls yet") : ""].filter(Boolean).join(" · ")}>
        {#snippet lead()}<AppIcon title={answering(t, known) || m.name} mark={logo(t)} size={32} />{/snippet}
        {#snippet trail()}
          {#if aiAsked && asked}<a class="lk" href={itemPath("/changes", aiAsked.name)}>Asked for ›</a>
          {:else if admin && !aiAsked}
            {#if aiEditing?.name === m.name}<button class="lk" onclick={() => (aiEditing = null)}>Cancel</button>
            {:else}<button class="lk" onclick={() => editModel(m)}>Change model ›</button>{/if}
          {/if}
        {/snippet}
      </Row>
    {/each}
    {#if speaks}
      <Row icon="mic" title="Dictation and reading aloud" note={counted ? (heard.length || spoken.length ? [...heard, ...spoken].map(usageLine).join(", ") : "Inside the cell · nothing yet") : "Writes down what is said and reads text aloud, inside the cell"} />
    {/if}
  </div>

  {#if aiEditing}
    <h3 class="ax-h">Who answers {aiEditing.name}</h3>
    <form class="ax-form" onsubmit={saveModel}>
      <div class="ax-card">
        {#each aiChoices as c (c.value)}
          <Row title={c.model} note={c.by}>
            {#snippet lead()}<AppIcon title={c.model} mark={logo(c.value)} size={32} />{/snippet}
            {#snippet trail()}{#if aiEditing?.pick === c.value}<span class="okm">Picked</span>{:else}<button type="button" class="lk" aria-label="Pick {c.model}" onclick={() => pick(c.value)}>Pick ›</button>{/if}{/snippet}
          </Row>
        {/each}
        <Row icon="ai" title="Another model of a provider" note="By its name, such as anthropic/claude-haiku-4-5">
          {#snippet trail()}{#if aiEditing?.pick === "other"}<span class="okm">Picked</span>{:else}<button type="button" class="lk" aria-label="Pick another model" onclick={() => pick("other")}>Pick ›</button>{/if}{/snippet}
        </Row>
      </div>
      {#if aiEditing.pick === "other"}
        <label class="ax-fl">Provider and model<input class="ax-mono" bind:value={aiEditing.other} required maxlength="128" placeholder="anthropic/claude-haiku-4-5" autocomplete="off" spellcheck="false" /></label>
      {/if}
      <p class="ax-note">{title} keeps sending the name {aiEditing.name}, so it switches without a restart.</p>
      <div class="ax-acts">
        <button class="b p" type="submit" disabled={asking}>Switch</button>
        <button class="b" type="button" onclick={() => (aiEditing = null)}>Cancel</button>
      </div>
    </form>
  {/if}

  {#if aiView?.failed}<div class="gap"><Failure error={aiView.failed} doing="reading what {title} used of the models" onretry={() => tries++} /></div>{/if}
  <Tech cells={distinct(techCells)} />
{/if}

<style>
  .gap {
    margin-top: var(--s3);
  }
  .lim {
    display: grid;
    gap: 8px;
    margin-bottom: 8px;
  }
  .lim .ln {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    font-size: var(--t-sm);
  }
  .lim .ln span {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .lim .ax-note {
    margin: 0;
  }
</style>
