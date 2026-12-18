<script lang="ts">
  // Everyone's assistants, for admins (E-506): who has one, its state and
  // what it cost this month; the cell's switch, the limit of each and the
  // default quiet hours. Never what an assistant holds (E-63).
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { money } from "../../lib/deploy";
  import { hh, Word } from "../../lib/soul";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Amount from "../ai/Amount.svelte";
  import Day from "./Day.svelte";

  type All = components["schemas"]["AssistantsOverview"];
  type Settings = components["schemas"]["AssistantSettings"];
  let all = $state<All | null>(null);
  let lost = $state<unknown>(null);
  let failed = $state<unknown>(null);
  let said = $state("");
  let busy = $state(false);

  async function load() {
    try {
      all = must(await api.GET("/v0/assistants"));
      lost = null;
    } catch (e) {
      lost = e;
    }
  }
  $effect(() => {
    load();
    const t = setInterval(load, 10_000);
    return () => clearInterval(t);
  });

  let form = $state<Settings | null>(null);
  let confirmOff = $state(false);
  const running = $derived(all?.people.filter((p) => p.state === "running" || p.state === "starting").length ?? 0);
  async function save(s: Settings) {
    busy = true;
    failed = null;
    try {
      all = must(await api.PUT("/v0/assistants/settings", { body: s }));
      form = null;
      confirmOff = false;
      said = s.off ? "Assistants are off. Each stops within a minute; its memory stays." : "Saved. It applies to every assistant within a minute.";
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!form || !all) return;
    if (form.off && !all.settings.off && running) confirmOff = true;
    else save(form);
  }

  const hour = (t: string) => +t.split(":")[0]! + +(t.split(":")[1] ?? 0) / 60;
  const sign = $derived(/^[A-Za-z]{3}$/.test(all?.currency ?? "") ? (new Intl.NumberFormat("en", { style: "currency", currency: all!.currency }).formatToParts(0).find((p) => p.type === "currency")?.value ?? "") : "");
  const fmt = (n: number) => money(n, all?.currency || "USD");
  const LABEL: Record<All["people"][number]["state"], string> = {
    starting: "Starting",
    running: "Running",
    paused: "Paused",
    stopped: "Stopped",
    failed: "Does not start",
    removing: "Being removed",
  };
  const spent = $derived(all?.people.reduce((s, p) => s + p.spent, 0) ?? 0);
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";
  const statement = $derived(!all ? "" : all.settings.off ? "Assistants are off" : all.people.length ? `${Word(all.people.length)} ${all.people.length === 1 ? "assistant" : "assistants"}, ${fmt(spent)} this month` : "Nobody has one yet");
</script>

<Section icon="team" title="Everyone's assistants" wide statement={all ? statement : lost ? "Everyone's assistants did not load" : "Reading …"} caption="You never see what one holds: its mail, its memory and its conversations stay with its person.">
  {#snippet link()}{#if all && !form}<button class="lk" onclick={() => ((form = { ...all!.settings }), (said = ""), (failed = null))}>Change ›</button>{/if}{/snippet}
  {#if lost && !all}<Failure error={lost} doing="reading everyone's assistants" onretry={load} />{/if}
  {#if all}
    {#if form}
      <form class="ed" onsubmit={submit}>
        <div class="pick"><span class="cap2">Assistants in this cell</span><Seg label="Assistants in this cell" options={[["on", "On for everyone"], ["off", "Off"]]} bind:value={() => (form!.off ? "off" : "on"), (v) => (form!.off = v === "off")} /></div>
        <div class="pick"><span class="cap2">Each may spend at most a month</span><Amount bind:value={() => form!.limit, (v) => (form!.limit = v ?? 0)} label="Each may spend at most a month" {sign} none="0" by={1} /></div>
        <div class="pick day"><span class="cap2">{form.quietFrom === form.quietTo ? "No quiet hours" : `Quiet from ${form.quietFrom} until ${form.quietTo}`}, where a person set nothing else</span><Day small step={0.5} bind:from={() => hour(form!.quietFrom), (v) => (form!.quietFrom = hh(v))} bind:until={() => hour(form!.quietTo), (v) => (form!.quietTo = hh(v))} />{#if form.quietFrom === form.quietTo}<button type="button" class="lk nights" onclick={() => ((form!.quietFrom = "20:00"), (form!.quietTo = "07:00"))}>Quiet nights, 20:00 until 07:00 ›</button>{/if}</div>
        {#if failed}<div class="full"><Failure error={failed} doing="saving the assistants' settings" /></div>{/if}
        {#if confirmOff}
          <div class="full warn" role="alertdialog" aria-labelledby="h-off">
            <b id="h-off">Stop {running === 1 ? "one assistant" : `${Word(running).toLowerCase()} assistants`}?</b>
            <p class="small">Each stops within a minute and answers no mail until you switch them on again. Their memory stays.</p>
            <div class="pact">
              <button type="button" class="b bad" disabled={busy} onclick={() => save(form!)}>Yes, switch them off</button>
              <button type="button" class="b" onclick={() => (confirmOff = false)}>Cancel</button>
            </div>
          </div>
        {:else}
          <div class="pact full">
            <button class="b p" disabled={busy}>{busy ? "Saving …" : "Save"}</button>
            <button type="button" class="b" onclick={() => (form = null)}>Cancel</button>
          </div>
        {/if}
      </form>
    {:else}
      <div class="chips">
        <span class:off={all.settings.off}>{all.settings.off ? "Off: nobody can switch one on" : "On for everyone"}</span>
        <span>Up to {fmt(all.settings.limit)} a month each</span>
        <span>Quiet {all.settings.quietFrom} to {all.settings.quietTo}, {all.timeZone}</span>
      </div>
      {#if all.unavailable && !all.settings.off}<p class="small bad">{all.unavailable}</p>{/if}
      {#if said}<p class="small" role="status">{said}</p>{/if}
    {/if}

    <div class="people">
      {#each all.people as p (p.app)}
        <Row title={p.name || p.person} note={`${LABEL[p.state]}${p.since ? `, on since ${ago(p.since)}` : ""}${p.unpriced ? ". Its model has no price, so the limit stops it" : ""}`} off={p.state === "paused" || p.state === "stopped"}>
          {#snippet lead()}<span class="fa">{initials(p.name || p.person)}</span>{/snippet}
          {#snippet trail()}
            <span class="spend">
              <Bar pct={p.limit ? (p.spent / p.limit) * 100 : 100} bad={p.reached} label="{fmt(p.spent)} of {fmt(p.limit)} this month" />
              <b class:bad={p.reached}>{fmt(p.spent)}<small>{" "}of {fmt(p.limit)}</small></b>
            </span>
          {/snippet}
        </Row>
      {:else}
        <p class="small">Nobody has switched theirs on yet. Each person does that on this page.</p>
      {/each}
    </div>
  {/if}
</Section>

<style>
  .small {
    margin: var(--s3) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .small.bad {
    color: var(--bad);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips span {
    display: inline-flex;
    align-items: center;
    height: 30px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .chips span.off {
    background: var(--ink);
    color: var(--bg-page);
  }
  .people {
    margin-top: var(--s4);
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .spend {
    display: grid;
    grid-template-columns: 120px auto;
    align-items: center;
    gap: 12px;
  }
  .spend b {
    min-width: 96px;
    text-align: right;
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .spend b.bad {
    color: var(--bad);
  }
  .spend small {
    font-weight: 400;
    color: var(--mute);
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
    box-shadow: none;
  }
  .ed {
    display: grid;
    grid-template-columns: auto auto minmax(0, 1fr);
    align-items: start;
    gap: 16px 28px;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .ed .full {
    grid-column: 1 / -1;
  }
  .ed .pact {
    margin-top: 0;
  }
  .pick {
    display: grid;
    gap: 6px;
    align-content: start;
    justify-items: start;
  }
  .pick .cap2 {
    font-size: var(--t-cap);
  }
  .day {
    justify-items: stretch;
  }
  .nights {
    justify-self: start;
    padding: 0;
    font-size: var(--t-sm);
  }
  .ed :global(.seg2) {
    background: var(--surface);
  }
  @container sec (max-width: 620px) {
    .ed {
      grid-template-columns: minmax(0, 1fr);
    }
    .spend {
      grid-template-columns: 72px auto;
    }
  }
</style>
