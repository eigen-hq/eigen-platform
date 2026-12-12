<script lang="ts">
  // Everyone's assistants, for admins (E-506): who has one, its state and
  // what it cost this month; the cell's switch, the limit of each and the
  // default quiet hours. Never what an assistant holds (E-63).
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { money } from "../lib/deploy";
  import { plural } from "../lib/text";
  import { ago } from "../lib/time";
  import Avatar from "../lib/ui/Avatar.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Meter from "../lib/ui/Meter.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  type All = components["schemas"]["AssistantsOverview"];
  type Settings = components["schemas"]["AssistantSettings"];
  let all = $state<All | null>(null);
  let note = $state("");
  let busy = $state(false);
  const fail = (what: string, e: unknown) => (note = `${what} did not work: ${e instanceof Error ? e.message : String(e)}. Try again.`);

  async function load() {
    try {
      all = must(await api.GET("/v0/assistants"));
    } catch (e) {
      fail("Reading everyone's assistants", e);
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
    try {
      all = must(await api.PUT("/v0/assistants/settings", { body: s }));
      form = null;
      confirmOff = false;
      note = s.off ? "Assistants are off. Each stops within a minute; its memory stays." : "Saved. It applies to every assistant within a minute.";
    } catch (e) {
      fail("Saving", e);
    } finally {
      busy = false;
    }
  }

  const fmt = (n: number) => money(n, all?.currency || "USD");
  const label: Record<All["people"][number]["state"], [string, "ok" | "warn" | "neutral" | "agent"]> = {
    starting: ["Starting", "agent"],
    running: ["Running", "ok"],
    paused: ["Paused", "neutral"],
    stopped: ["Stopped", "neutral"],
    failed: ["Does not start", "warn"],
    removing: ["Being removed", "agent"],
  };
  const spent = $derived(all?.people.reduce((s, p) => s + p.spent, 0) ?? 0);
</script>

<section class="sec" aria-labelledby="h-all">
  <div class="top">
    <div>
      <h2 id="h-all">Everyone's assistants</h2>
      <p>Who switched theirs on, and what each cost this month. You never see what one holds: its mail, its memory and its conversations stay with its person.</p>
    </div>
    {#if all}
      <div class="sum">
        <strong>{plural(all.people.length, "assistant")}</strong>
        <span>{fmt(spent)} this month</span>
      </div>
    {/if}
  </div>

  {#if all === null}
    <p class="hint">Reading</p>
  {:else}
    <div class="settings" class:off={all.settings.off}>
      {#if form}
        <form onsubmit={(e) => (e.preventDefault(), form!.off && !all!.settings.off && running ? (confirmOff = true) : save(form!))}>
          <fieldset>
            <legend>Assistants in this cell</legend>
            <label class="pick"><input type="radio" name="off" value={false} checked={!form.off} onchange={() => (form!.off = false)} />On: everyone may switch theirs on</label>
            <label class="pick"><input type="radio" name="off" value={true} checked={form.off} onchange={() => (form!.off = true)} />Off: every assistant stops</label>
          </fieldset>
          <label>
            <span>Each may spend at most a month</span>
            <span class="money"><input type="number" min="0" step="0.5" bind:value={form.limit} required /> {all.currency}</span>
          </label>
          <label>
            <span>Quiet from</span>
            <input type="time" bind:value={form.quietFrom} required />
          </label>
          <label>
            <span>to</span>
            <input type="time" bind:value={form.quietTo} required />
          </label>
          {#if confirmOff}
            <div class="confirm" role="alertdialog" aria-labelledby="h-off">
              <strong id="h-off">Stop {plural(running, "assistant")}?</strong>
              <p>Each stops within a minute and answers no mail until you switch them on again. Their memory stays.</p>
              <div class="row">
                <Button kind="warn" disabled={busy} type="button" onclick={() => save(form!)}>Yes, switch them off</Button>
                <Button kind="plain" type="button" onclick={() => (confirmOff = false)}>Cancel</Button>
              </div>
            </div>
          {:else}
            <div class="row">
              <Button type="submit" disabled={busy}>{busy ? "Saving" : "Save"}</Button>
              <Button kind="plain" type="button" onclick={() => (form = null)}>Cancel</Button>
            </div>
          {/if}
        </form>
      {:else}
        <div class="now">
          <span><Icon name={all.settings.off ? "lock" : "check"} size={15} stroke={2} />{all.settings.off ? "Off: nobody can switch one on" : "On for everyone"}</span>
          <span><Icon name="bolt" size={15} />Up to {fmt(all.settings.limit)} a month each</span>
          <span><Icon name="moon" size={15} />Quiet {all.settings.quietFrom} to {all.settings.quietTo}, {all.timeZone}</span>
          <Button kind="outline" size="sm" onclick={() => (form = { ...all!.settings })}><Icon name="wrench" size={14} />Change</Button>
        </div>
        {#if all.unavailable && !all.settings.off}<p class="blocked" role="note"><Icon name="alert" size={15} />{all.unavailable}</p>{/if}
      {/if}
    </div>

    {#if all.people.length}
      <ul class="people">
        {#each all.people as p (p.app)}
          {@const [text, tone] = label[p.state]}
          <li>
            <Avatar name={p.name || p.person} size={32} />
            <div class="who">
              <strong>{p.name || p.person}</strong>
              <span>{#if p.since}On since {ago(p.since)}{/if}</span>
            </div>
            <Tag {tone}>{text}</Tag>
            <div class="spend">
              <Meter label="This month" used={p.spent} limit={p.limit} format={fmt} hot={p.reached} />
              {#if p.unpriced}<small>Its model has no price, so the limit stops it.</small>{/if}
            </div>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="hint">Nobody has switched theirs on yet. Each person does that on this page.</p>
    {/if}
  {/if}
  {#if note}<p class="note" role="status">{note}</p>{/if}
</section>

<style>
  .sec {
    margin-bottom: 40px;
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: 12px 24px;
  }
  .top h2 {
    margin: 0 0 6px;
    font-size: 17px;
  }
  .top p {
    margin: 0;
    max-width: 64ch;
  }
  .sum {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
  }
  .sum strong {
    color: var(--color-ink);
    font-size: 15px;
  }
  .sum span,
  .hint,
  small {
    color: var(--color-muted);
  }
  small {
    font-size: 12px;
  }
  .settings {
    margin-top: 16px;
    padding: 14px 16px;
    border-radius: 14px;
    background: var(--color-surface-2);
  }
  .now {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 22px;
  }
  .now span {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .now :global(a),
  .now :global(button) {
    margin-left: auto;
  }
  .blocked {
    display: flex;
    gap: 8px;
    margin: 12px 0 0;
    color: var(--color-text);
  }
  form {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 14px 22px;
  }
  fieldset {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend,
  form > label {
    font-size: 13px;
    font-weight: 550;
  }
  legend {
    margin-bottom: 6px;
  }
  form > label {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .pick {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 14px;
  }
  .money {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 400;
  }
  input[type="number"],
  input[type="time"] {
    padding: 7px 10px;
    border: 0;
    border-radius: 9px;
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
    color: var(--color-ink);
    font: inherit;
    font-size: 14px;
  }
  input[type="number"] {
    width: 96px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }
  form > .row,
  .confirm {
    flex-basis: 100%;
  }
  .confirm {
    padding: 14px 16px;
    border-radius: 12px;
    background: var(--color-warn-bg);
  }
  .confirm p {
    margin: 6px 0 12px;
  }
  .people {
    margin: 14px 0 0;
    padding: 0;
    list-style: none;
    border-radius: 14px;
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .people li {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto minmax(180px, 260px);
    align-items: center;
    gap: 14px;
    padding: 12px 14px;
  }
  .people li + li {
    border-top: 1px solid var(--color-line);
  }
  .who {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .who strong {
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .who span {
    font-size: 13px;
    color: var(--color-muted);
  }
  .note {
    margin: 12px 0 0;
    font-size: 13px;
  }
  @media (max-width: 640px) {
    .sum {
      align-items: flex-start;
    }
    .people li {
      grid-template-columns: 32px minmax(0, 1fr) auto;
    }
    .spend {
      grid-column: 1 / -1;
    }
    .now :global(a),
    .now :global(button) {
      margin-left: 0;
    }
  }
</style>
