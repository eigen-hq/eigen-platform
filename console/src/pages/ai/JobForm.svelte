<script lang="ts">
  // Who does one job (E-1730). The platform picks by itself; whoever wants
  // names models, in turn or sharing the work by weight. Learned from the
  // routing of Vercel's AI Gateway and OpenRouter, without their fields.
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { perMillion } from "../../lib/prices";
  import { mark } from "../../lib/logos";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Kinds from "../../ds/page/Kinds.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { bare, host, type Provider } from "./askers";
  import JobIcon, { JOB, OWN, type Job } from "./JobIcon.svelte";
  import TryPicture from "./TryPicture.svelte";
  import TryVoice from "./TryVoice.svelte";
  import { ofCell, pretty } from "./words";

  type S = components["schemas"];
  let { job, providers, offers, cell, save, onclose, onadd }: { job: Job; providers: Provider[]; offers: S["OfferedModels"][]; cell: S["CellModel"][]; /** Throws why it was refused. */ save: (job: Job["job"], way: S["ModelWay"]) => Promise<void>; onclose: () => void; onadd: () => void } = $props();

  // svelte-ignore state_referenced_locally
  let how = $state<"auto" | "own">(job.automatic ? "auto" : "own");
  // svelte-ignore state_referenced_locally
  let share = $state<"turn" | "share">(job.share ? "share" : "turn");
  // svelte-ignore state_referenced_locally
  let models = $state(job.models.map((m) => ({ model: m.model, weight: m.weight || Math.round(100 / job.models.length), voice: m.voice ?? "" })));
  let looking = $state(false);
  let find = $state("");
  let saving = $state(false);
  let failed = $state<unknown>(null);

  const KIND: Record<Job["job"], string> = { think: "chat", quick: "chat", image: "image", video: "video", listen: "transcription", speak: "speech" };
  type Pick = { model: string; from: string; price: string; voices?: string[] };
  const all = $derived.by((): Pick[] => {
    const own = OWN[job.job];
    const out: Pick[] = own ? [{ model: own, from: "Free", price: "Stays in your cell" }] : [];
    for (const p of providers) {
      for (const m of offers.find((o) => o.name === p.name)?.models ?? []) {
        if (m.kind !== KIND[job.job] && m.kind) continue;
        out.push({ model: `${p.name}/${m.name}`, from: host(p), voices: m.voices, price: m.picture != null ? `about ${m.picture.toLocaleString("en", { style: "currency", currency: "USD", maximumFractionDigits: 3 })} a picture` : m.minute != null ? `about ${Math.max(m.minute, 0.001).toLocaleString("en", { style: "currency", currency: "USD", maximumFractionDigits: 3 })} a minute` : m.output != null ? perMillion(m) : "" });
      }
    }
    if (KIND[job.job] === "chat") for (const c of cell) if (!c.embeddings) out.push({ model: c.model, from: "Your own cell", price: "Free per question" });
    return out;
  });
  const of = (model: string) => all.find((x) => x.model === model);
  const from = (model: string) => of(model)?.from ?? (model.startsWith("cell-") ? "Your own cell" : host(providers.find((p) => model.startsWith(`${p.name}/`)) ?? ({ name: model, provider: "openai", model: "" } as Provider)));
  const found = $derived.by(() => {
    const words = find.toLowerCase().split(/\s+/).filter(Boolean);
    return all.filter((x) => !models.some((m) => m.model === x.model) && words.every((w) => `${x.model} ${pretty(x.model)} ${x.from}`.toLowerCase().includes(w)));
  });
  const sum = $derived(models.reduce((n, m) => n + m.weight, 0) || 1);
  const part = (w: number) => Math.round((w / sum) * 100);

  function add(x: Pick) {
    const m = { model: x.model, weight: Math.max(1, Math.round(sum / Math.max(1, models.length))), voice: "" };
    // The cell's own stands in for a provider, and not the other way round.
    const own = models.findIndex((y) => ofCell(y.model));
    models.splice(own < 0 ? models.length : own, 0, m);
    looking = false;
    find = "";
  }
  const move = (i: number, by: number) => models.splice(i + by, 0, ...models.splice(i, 1));
  /** One model's part is set; the others keep theirs among themselves. */
  function set(i: number, to: number) {
    const rest = models.reduce((n, m, k) => (k === i ? n : n + m.weight), 0) || 1;
    models.forEach((m, k) => (m.weight = k === i ? to : Math.max(1, Math.round((m.weight / rest) * (100 - to)))));
  }
  const way = $derived.by((): S["ModelWay"] => {
    if (how === "auto") return {};
    const shared = share === "share" && models.length > 1;
    return { share: shared, models: models.map((m) => ({ model: m.model, ...(m.voice && { voice: m.voice }), ...(shared && { weight: Math.max(1, Math.min(100, part(m.weight))) }) })) };
  });
  // Where what is said, or read, goes.
  const outside = $derived(OWN[job.job] && how === "own" ? [...new Set(models.filter((m) => !ofCell(m.model)).map((m) => from(m.model)))] : []);
  // What is tried is what is saved.
  // svelte-ignore state_referenced_locally
  const saved = JSON.stringify(way);
  async function submit() {
    if (saving) return;
    saving = true;
    failed = null;
    try {
      await save(job.job, way);
    } catch (e) {
      failed = e;
    } finally {
      saving = false;
    }
  }
</script>

{#snippet logo(model: string, size = 32)}
  {#if model.startsWith("cell-") || ofCell(model)}<span class="home" style:width="{size}px" style:height="{size}px"><Icon name="home" size={size / 2} /></span>{:else}<AppIcon title={pretty(model)} mark={mark(modelLogo(bare(model)))} {size} />{/if}
{/snippet}

{#snippet named(model: string)}<span class="n"><b>{pretty(model)}</b><small>{[from(model), of(model)?.price].filter(Boolean).join(" · ")}</small></span>{/snippet}

<form class="frm" onsubmit={(e) => (e.preventDefault(), void submit())}>
  <h3 class="top"><span class="sign"><JobIcon job={job.job} size={20} /></span>{JOB[job.job]}</h3>
  {#if !all.length && !models.length && !job.models.length}
    <!-- Nobody can do it: one way out, and what else there is stays away. -->
    <div class="empty">
      <b>{job.missing ?? "None of your AI providers lists a model for it."}</b>
      <p>{job.next ?? "Connect one that does."}</p>
      <div class="acts"><button type="button" class="b p" onclick={onadd}>Connect a provider</button><button type="button" class="b" onclick={onclose}>Back</button></div>
    </div>
  {:else}
    <fieldset disabled={saving}>
      <Kinds
        bind:value={how}
        label="Who does it?"
        options={[
          { v: "auto", title: "Automatic", note: "Recommended", icon: "spark" },
          { v: "own", title: "My choice", note: "One model, or several", icon: "sliders" },
        ]}
      />
    </fieldset>
    {#if how === "auto" && job.automatic}
      <ol>
        {#each job.models as m, i (m.model)}
          <li>{#if i}<small class="then">if it fails</small>{/if}<div class="m">{@render logo(m.model)}{@render named(m.model)}</div></li>
        {:else}<li class="off">{job.missing}</li>
        {/each}
      </ol>
    {:else if how === "own"}
      {#if models.length > 1}
        <span class="mode"><Seg bind:value={share} options={[["turn", "One after another"], ["share", "Share the work"]]} label="With several models" /></span>
      {/if}
      {#if share === "share" && models.length > 1}
        <div class="bar" role="img" aria-label={models.map((m) => `${pretty(m.model)} ${part(m.weight)}%`).join(", ")}>
          {#each models as m, i (m.model)}<span style:flex={m.weight} class="k{i % 4}">{part(m.weight)}%</span>{/each}
        </div>
      {/if}
      <ol>
        {#each models as m, i (m.model)}
          <li>
            {#if share === "turn" && i}<small class="then">if it fails</small>{/if}
            <div class="m">
              {@render logo(m.model)}
              {@render named(m.model)}
              <span class="a">
                {#if share === "turn" && models.length > 1}
                  <button type="button" class="b ic" disabled={saving || i === 0} onclick={() => move(i, -1)} aria-label="Move {pretty(m.model)} up"><Icon name="up" size={14} /></button>
                  <button type="button" class="b ic dn" disabled={saving || i === models.length - 1} onclick={() => move(i, 1)} aria-label="Move {pretty(m.model)} down"><Icon name="up" size={14} /></button>
                {/if}
                <button type="button" class="b ic" disabled={saving} onclick={() => models.splice(i, 1)} aria-label="Take out {pretty(m.model)}"><Icon name="x" size={14} /></button>
              </span>
              {#if share === "share" && models.length > 1}<input class="w" type="range" min="5" max="95" step="5" value={part(m.weight)} oninput={(e) => set(i, e.currentTarget.valueAsNumber)} disabled={saving} aria-label="Part of {pretty(m.model)}" aria-valuetext="{part(m.weight)}%" />{/if}
              {#if job.job === "speak" && !ofCell(m.model)}
                {@const voices = of(m.model)?.voices}
                <label class="v"
                  ><span>Voice</span>{#if voices?.length}<select bind:value={m.voice} disabled={saving}><option value="">{voices[0]}</option>{#each voices.slice(1) as v (v)}<option value={v}>{v}</option>{/each}{#if m.voice && !voices.includes(m.voice)}<option value={m.voice}>{m.voice}</option>{/if}</select>{:else}<input bind:value={m.voice} placeholder="alloy" maxlength="100" autocomplete="off" spellcheck="false" disabled={saving} />{/if}</label
                >
              {/if}
            </div>
          </li>
        {/each}
      </ol>
      {#if looking || !models.length}
        <div class="find">
          <!-- svelte-ignore a11y_autofocus -->
          <input type="search" bind:value={find} placeholder="Find a model" aria-label="Find a model" autocomplete="off" spellcheck="false" autofocus />
          <div class="found">
            {#each found.slice(0, 40) as x (x.model)}
              <button type="button" onclick={() => add(x)}>{@render logo(x.model, 28)}<span class="n"><b>{pretty(x.model)}</b><small>{[x.from, x.price].filter(Boolean).join(" · ")}</small></span></button>
            {:else}<p>No model of this name.</p>{/each}
          </div>
        </div>
      {:else if models.length < 8 && all.length > models.length}
        <button type="button" class="more" onclick={() => (looking = true)}><Icon name="plus" size={16} />Add another model</button>
      {:else if OWN[job.job] && all.length === 1}
        <button type="button" class="more" onclick={onadd}><Icon name="plus" size={16} />Connect a provider</button>
      {/if}
      {#if outside.length}<p class="to">{job.job === "listen" ? `What people say goes to ${outside.join(", ")}.` : `What is read aloud goes to ${outside.join(", ")}.`}</p>{/if}
    {/if}
    {#if failed}<Failure error={failed} doing="changing the models" />{/if}
    <div class="acts">
      <button class="b p" disabled={saving || (how === "own" && !models.length)}>{saving ? "Saving …" : "Save"}</button>
      <button type="button" class="b" onclick={onclose}>Cancel</button>
    </div>
    {#if job.job === "image" && job.models.length && JSON.stringify(way) === saved}<TryPicture />{/if}
    {#if job.job === "speak" && job.models.length && JSON.stringify(way) === saved}<TryVoice />{/if}
  {/if}
</form>

<style>
  .top {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 0 0 4px;
    font-size: var(--t-title);
    font-weight: 600;
  }
  .sign,
  .home {
    display: grid;
    flex: none;
    place-items: center;
    border-radius: 10px;
    background: var(--bg-page);
  }
  .sign {
    width: 40px;
    height: 40px;
  }
  .home {
    border-radius: 8px;
    background: var(--surface);
  }
  .empty {
    display: grid;
    gap: 6px;
    padding: 20px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .empty b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .empty p {
    margin: 0 0 6px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .empty .b:not(.p) {
    background: var(--surface);
  }
  .mode {
    justify-self: start;
  }
  .mode :global(.seg2) {
    background: var(--bg-page);
  }
  .mode :global(button) {
    padding: 4px 12px;
  }
  ol {
    display: grid;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .then {
    display: block;
    padding: 2px 0 6px 28px;
  }
  .m {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .n {
    display: grid;
    min-width: 0;
  }
  .n b {
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
  }
  .a {
    display: flex;
    gap: 4px;
  }
  .frm .b.ic {
    justify-content: center;
    width: 30px;
    height: 30px;
    padding: 0;
    background: var(--surface);
  }
  .b.dn :global(svg) {
    rotate: 180deg;
  }
  .k0 {
    --k: var(--ink);
    --on: var(--bg-page);
  }
  .k1 {
    --k: color-mix(in oklab, var(--ink) 68%, var(--bg-page));
    --on: var(--bg-page);
  }
  .k2 {
    --k: color-mix(in oklab, var(--ink) 38%, var(--bg-page));
    --on: var(--ink);
  }
  .k3 {
    --k: color-mix(in oklab, var(--ink) 18%, var(--bg-page));
    --on: var(--ink);
  }
  .bar {
    display: flex;
    gap: 3px;
    height: 36px;
  }
  .bar span {
    display: grid;
    place-items: center;
    min-width: 0;
    overflow: hidden;
    border-radius: 8px;
    background: var(--k);
    color: var(--on);
    font-size: var(--t-cap);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    transition: flex var(--d2) var(--ease);
  }
  .frm input.w {
    grid-column: 1 / -1;
    height: 20px;
    padding: 0;
    border: 0;
    background: none;
    accent-color: var(--ink);
  }
  .off,
  .to {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .v {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 12px;
  }
  .v span {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .find {
    display: grid;
    gap: 6px;
  }
  .found {
    display: grid;
    max-height: 300px;
    overflow-y: auto;
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: 4px;
  }
  .found button {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    padding: 8px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .found button:is(:hover, :focus-visible) {
    outline: 0;
    background: var(--tint-ink);
  }
  .found p {
    margin: 0;
    padding: 12px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .more {
    display: flex;
    align-items: center;
    justify-self: start;
    gap: 8px;
    padding: 4px 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    color: var(--link);
    cursor: pointer;
  }
</style>
