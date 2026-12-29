<script lang="ts">
  // Audit evidence (E-607, E-1793): what the platform can prove to an
  // auditor about a period, as the folder they get, a tab for each part. The
  // package to hand over and what is still open stand beside it.
  import { api, must } from "../../lib/api/client";
  import { downloadEvidence, headOf, ownPeriod, periodWords, sinceDays, SPANS, type Span, type Summary } from "../../lib/evidence";
  import { Word } from "../../lib/layers";
  import { newest, STALE } from "@cell/ui/newest";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Folder from "../../ds/viz/Folder.svelte";
  import type { PageProps } from "../page";
  import Fence from "../../ds/page/Fence.svelte";

  // Admins only (the router): nothing here differs by role.
  let {}: PageProps = $props();

  let span = $state<Span>("90");
  // The days a person picks under Other, as their own days.
  const today = new Date().toLocaleDateString("en-CA");
  let from = $state(new Date(Date.now() - 30 * 86_400_000).toLocaleDateString("en-CA"));
  let to = $state(today);
  const period = $derived(span === "own" ? ownPeriod(from, to) : { since: sinceDays(Number(span)), until: undefined });

  let got = $state<Summary>();
  let failed = $state<unknown>(null);
  let reading = $state(false);
  const guard = newest();
  async function load() {
    const p = period;
    if (!p) return;
    reading = true;
    failed = null;
    try {
      const answer = await guard(api.GET("/v0/evidence", { params: { query: { since: p.since, until: p.until } } }));
      if (answer === STALE) return;
      got = must(answer);
    } catch (e) {
      failed = e;
    } finally {
      reading = false;
    }
  }
  $effect(() => {
    void period;
    load();
  });

  const hd = $derived(got ? headOf(got) : null);
  // The first page with something open lies on top, else the first.
  let chosen = $state("");
  const first = $derived(got?.sections.find((x) => x.gaps.length)?.key ?? got?.sections[0]?.key ?? "");
  const gaps = $derived((got?.sections ?? []).flatMap((x) => x.gaps.map((g) => ({ ...g, part: x }))));
  const words = $derived(got ? periodWords(got) : "");

  let making = $state(false);
  let made = $state("");
  let makeFailed = $state<unknown>(null);
  async function make() {
    const p = period;
    if (!p) return;
    making = true;
    made = "";
    makeFailed = null;
    try {
      made = await downloadEvidence(p.since, p.until);
    } catch (e) {
      makeFailed = e;
    } finally {
      making = false;
    }
  }
</script>

{#if !got && failed}
  <Unread what="what the cell can prove" error={failed} doing="gathering the evidence" onretry={load} />
{:else if !hd}
  <Waiting title="Gathering what the cell can prove" />
{:else}
  <Head title={hd.title} sub={hd.sub} dot={hd.gaps ? "warn" : ""} about="Audit evidence" />
{/if}

{#if hd || failed}
  <Front>
    {#snippet side()}
      {#if got}
        <section class="dsec"><Fence>
          <div class="ch"><span class="ct"><Icon name="out" /><h2>For your auditor</h2></span></div>
          <p class="say">One file with a summary to print and the data for the auditor's tools, {words}.</p>
          <button type="button" class="b p" disabled={making || !period} onclick={make}>{making ? "Making the package" : "Download the proof"}</button>
          {#if made}<Notice>Saved as <b>{made}</b>.</Notice>{/if}
          {#if makeFailed}<div class="fail"><Failure error={makeFailed} doing="creating the package" onretry={make} /></div>{/if}
        </Fence></section>
        {#if gaps.length}
          <section class="dsec"><Fence>
            <div class="ch"><span class="ct"><Icon name="tools" /><h2>What the auditor may ask about</h2></span></div>
            <p class="big">{gaps.length === 1 ? "One thing is still open" : `${Word(gaps.length)} things are still open`}</p>
            {#if ask.can}<button type="button" class="b" onclick={() => ask.open(`Please fix ${gaps.length === 1 ? "this" : "these"} before I hand our audit evidence over:\n${gaps.map((g) => `- ${g.text}`).join("\n")}`, "Audit evidence")}>Fix them with me</button>{/if}
          </Fence></section>
        {/if}
      {/if}
    {/snippet}
    {#snippet asks()}
      <AskBand title="A question from your auditor?" placeholder="What does your auditor want to know?" about="Audit evidence" suggest={["Who approved the changes last month?", "When was each backup last restored?", "Who are our admins?"]} />
    {/snippet}
    <section class="dsec proof" aria-busy={reading}><Fence>
      <div class="ch">
        <span class="ct"><Icon name="shield" /><h2>What you can prove</h2></span>
        <Seg bind:value={span} options={SPANS} label="Period" />
      </div>
      {#if span === "own"}
        <div class="own">
          <label>From <input type="date" bind:value={from} max={to} /></label>
          <label>To <input type="date" bind:value={to} min={from} max={today} /></label>
          {#if !period}<span class="bad">The end comes before the start.</span>{/if}
        </div>
      {/if}
      {#if failed}
        <div class="fail"><Failure error={failed} doing="gathering the evidence of {words || 'the period'}" onretry={load} /></div>
      {/if}
      {#if got?.sections.length}<Folder parts={got.sections} bind:picked={() => chosen || first, (k) => (chosen = k)} period={words} busy={reading} />{/if}
    </Fence></section>
  </Front>
{/if}

<style>
  .proof .own {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s3);
    margin-top: var(--s4);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .own input {
    margin-left: 6px;
    font: inherit;
    color: var(--ink);
    background: var(--bg-page);
    border: 1px solid var(--edge);
    border-radius: var(--r-sm);
    padding: 4px 8px;
  }
  .bad {
    color: var(--bad);
  }
  .fail {
    margin-top: var(--s4);
  }
  /* Five periods do not fit one line on the smallest phones. */
  .proof .ch {
    height: auto;
    flex-wrap: wrap;
    row-gap: 10px;
  }
  .proof .ch :global(.seg2) {
    flex-wrap: wrap;
  }
  .say {
    margin: var(--s3) 0 var(--s4);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .big {
    margin: var(--s3) 0 var(--s4);
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
</style>
