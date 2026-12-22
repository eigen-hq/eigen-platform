<script lang="ts">
  // Audit evidence (E-607): what the platform can prove to an auditor about
  // a period, as a ring of its parts, covered, to fix or not yet, and
  // the package to hand over. Below it what is worth fixing first, of all
  // parts. A part opens with its numbers, the controls it supports and the
  // files that hold it.
  import { api, must } from "../../lib/api/client";
  import { downloadEvidence, headOf, ICONS, labelFor, lead, ownPeriod, periodWords, shortPrint, sinceDays, SPANS, stateWord, type Span, type Summary } from "../../lib/evidence";
  import { Word } from "../../lib/layers";
  import { newest, STALE } from "../../lib/newest";
  import { day } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "../../ds/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import ProofRing from "../../ds/viz/ProofRing.svelte";
  import type { PageProps } from "../page";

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
  let picked = $state("");
  const sel = $derived(got?.sections.find((x) => x.key === picked));
  const gaps = $derived((got?.sections ?? []).flatMap((x) => x.gaps.map((g) => ({ ...g, part: x }))));
  let all = $state(false);
  const FEW = 5;
  const words = $derived(got ? periodWords(got, day) : "");

  let making = $state(false);
  let made = $state<{ file: string; fingerprint: string } | null>(null);
  let makeFailed = $state<unknown>(null);
  async function make() {
    const p = period;
    if (!p) return;
    making = true;
    made = null;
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

{#if got || !failed}
  <div class="dwrap dtop">
    <section class="dsec proof" aria-busy={reading}>
      <div class="ch">
        <span class="ct"><Icon name="shield" /><span>What you can prove</span></span>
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
      {#if got}
        <div class="pic" class:dim={reading}>
          <ProofRing parts={got.sections.map((x) => ({ key: x.key, title: x.title, state: x.state, gaps: x.gaps.length }))} picked={sel?.key} />
          <ul class="parts" aria-label="The parts of the proof">
            {#each got.sections as x (x.key)}
              {@const f = lead(x)}
              <li>
                <button type="button" class="part {x.state}" onclick={() => (picked = x.key)}>
                  <Icon name={ICONS[x.key]} size={16} />
                  <b>{x.title}</b>
                  <span class="pill">{stateWord(x)}</span>
                  <small>{f?.count ? `${f.count} ${labelFor(f)}` : "nothing to show for this time yet"}</small>
                </button>
              </li>
            {/each}
          </ul>
        </div>
        <div class="hand">
          <button type="button" class="b p" disabled={making || !period} onclick={make}><Icon name="out" size={14} />{making ? "Making the package" : "Download the proof"}</button>
          <span>A summary to print, the data for the auditor's tools and a fingerprint, {words}.</span>
        </div>
        {#if made}
          <p class="said" role="status">
            <Icon name="check" size={14} /><span>Saved <b>{made.file}</b>. {#if made.fingerprint}Its fingerprint <code title={made.fingerprint}>{shortPrint(made.fingerprint)}</code> is in the <a class="lk" href="/audit">audit log</a>, so the cell can show it is unaltered.{/if}</span>
          </p>
        {/if}
        {#if makeFailed}<div class="fail"><Failure error={makeFailed} doing="making the package" onretry={make} /></div>{/if}
      {/if}
    </section>
  </div>
{/if}

<div class="dgrid">
  {#if gaps.length}
    <Section icon="tools" title="Before you hand it over" statement={gaps.length === 1 ? "One thing your auditor will ask about" : `${Word(gaps.length)} things your auditor will ask about`} wide>
      {#snippet link()}{#if ask.can}<button type="button" class="b p" onclick={() => ask.open(`Please fix ${gaps.length === 1 ? "this" : "these"} before I hand our audit evidence over:\n${gaps.map((g) => `- ${g.text}`).join("\n")}`, "Audit evidence", false)}>{gaps.length === 1 ? "Fix it with me" : "Fix them with me"}</button>{/if}{/snippet}
      {#each all ? gaps : gaps.slice(0, FEW) as g (g.part.key + g.text)}
        <Row icon={ICONS[g.part.key]} title={g.text} note={g.part.title}>
          {#snippet trail()}<a class="b" href={g.page}>Look at it</a>{/snippet}
        </Row>
      {/each}
      {#if gaps.length > FEW}<div class="pline0"><button type="button" class="lk" onclick={() => (all = !all)}>{all ? "Only the first" : `${gaps.length - FEW} more ›`}</button></div>{/if}
    </Section>
  {/if}
  <AskBand title="A question from your auditor?" placeholder="What does your auditor want to know?" about="Audit evidence" suggest={["Who approved the changes last month?", "When was each backup last restored?", "Who are our admins?"]} />
</div>

{#if sel}
  {#key sel.key}
    <Sheet title={sel.title} icon={ICONS[sel.key]} about="Audit evidence: {sel.title}" onclose={() => (picked = "")}>
      <p class="holds"><Icon name={sel.holds === "period" ? "log" : "eye"} size={14} />{sel.holds === "period" ? `Covers ${words}.` : "Shows how it stands now, with the changes of the period."}</p>
      <div class="facts">
        {#each sel.facts as f (f.label)}<div class:nil={!f.count}><strong>{f.count}</strong><small>{labelFor(f)}</small></div>{/each}
      </div>
      {#if sel.gaps.length}
        <div class="pcard">
          {#each sel.gaps as g (g.text)}<Row icon="warn" title={g.text}>{#snippet trail()}<a class="b" href={g.page}>Look at it</a>{/snippet}</Row>{/each}
        </div>
      {:else if sel.state === "missing"}
        <p class="sh-p">Nothing to fix here: the platform cannot record it yet. Tell your auditor how you cover it today.</p>
      {:else}<p class="sh-p">Nothing to fix here.</p>{/if}
      <Tech cells={[...(sel.controls.length ? [["Supports", sel.controls.join(", ")] as [string, string]] : []), ...(sel.files.length ? [["In the package", sel.files.join(", ")] as [string, string]] : [])]} />
    </Sheet>
  {/key}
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
    border: 1px solid var(--line);
    border-radius: var(--r-sm);
    padding: 4px 8px;
  }
  .bad {
    color: var(--bad);
  }
  .fail {
    margin-top: var(--s4);
  }
  .pic {
    display: grid;
    grid-template-columns: 200px minmax(0, 1fr);
    gap: var(--s6);
    align-items: center;
    margin-top: var(--s5);
    transition: opacity var(--d2) var(--ease);
  }
  .pic.dim {
    opacity: 0.6;
  }
  .parts {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 2px;
  }
  .part {
    width: 100%;
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr) auto;
    grid-template-areas: "i t p" ". s s";
    align-items: center;
    column-gap: 10px;
    text-align: left;
    font: inherit;
    color: var(--ink);
    background: none;
    border: 0;
    border-radius: var(--r-md);
    padding: 8px 10px;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .part:hover {
    background: var(--tint-ink);
  }
  .part:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 1px;
  }
  .part :global(svg) {
    grid-area: i;
    color: var(--t2);
  }
  .part b {
    grid-area: t;
    font-weight: 600;
    font-size: var(--t-body);
  }
  .part small {
    grid-area: s;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .pill {
    grid-area: p;
    font-size: var(--t-micro);
    font-weight: 600;
    border-radius: var(--r-pill);
    padding: 2px 9px;
    white-space: nowrap;
    color: var(--t2);
    background: var(--tint2);
  }
  .covered .pill {
    color: var(--ok-ink, var(--ink));
    background: color-mix(in oklab, var(--ok) 14%, var(--surface));
  }
  .gaps .pill {
    color: var(--warn-ink);
    background: color-mix(in oklab, var(--warn) 14%, var(--surface));
  }
  .holds {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .facts {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
    margin: var(--s4) 0;
  }
  .nil strong {
    color: var(--mute);
  }
  .facts div {
    background: var(--bg-page);
    border-radius: var(--r-md);
    padding: 8px 12px;
    min-width: 96px;
  }
  .facts strong {
    display: block;
    font-size: var(--t-title);
    font-variant-numeric: tabular-nums;
  }
  .facts small {
    color: var(--mute);
    font-size: var(--t-cap);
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
  .hand {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px var(--s4);
    margin-top: var(--s5);
  }
  .hand span {
    flex: 1 1 240px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .said {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    margin: 12px 0 0;
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  .said :global(svg) {
    flex: none;
    margin-top: 3px;
    color: var(--ok);
  }
  @container sec (max-width: 560px) {
    .pic {
      grid-template-columns: minmax(0, 1fr);
      justify-items: center;
      gap: var(--s4);
    }
    .parts {
      width: 100%;
    }
  }
</style>
