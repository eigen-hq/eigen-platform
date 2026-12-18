<script lang="ts">
  // A database back to a minute (E-534, E-577): a line of time one drags,
  // the moments people mean, the exact minute one click deeper, and what it
  // means before it starts. Keyed by the database, so each starts afresh.
  import { untrack } from "svelte";
  import { slide } from "svelte/transition";
  import { api, must } from "../../lib/api/client";
  import type { Change } from "../../lib/change";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import { moves } from "../../ds/alive";
  import Mascot from "../../ds/Mascot.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import TimeLine from "../../ds/viz/TimeLine.svelte";
  import { decided, waits } from "../backups/shared";
  import { moments, reaches, when, within, type Db } from "./databases";

  let { db, title, changes, ondone }: { db: Db; title: string; changes: Change[]; ondone: () => Promise<void> } = $props();

  const DAY = 864e5;
  const now = untrack(() => Math.floor(Date.now() / 6e4) * 6e4);
  const spans = $derived(reaches(db, now));
  const first = $derived(spans[0]!.from);
  const last = $derived(spans.at(-1)!.to);
  let range = $state<"1" | "7" | "0">("1");
  const from = $derived(range === "0" ? first : Math.max(first, last - Number(range) * DAY));
  let at = $state(untrack(() => Math.max(reaches(db, now).at(-1)!.from, reaches(db, now).at(-1)!.to - 36e5)));
  // A shorter line cannot show an older moment: it goes to its start.
  $effect(() => {
    if (at < from) at = from;
  });
  const quick = $derived(moments(db, changes, title, now));
  function pick(t: number) {
    if (t < last - 7 * DAY) range = "0";
    else if (t < last - DAY && range === "1") range = "7";
    at = t;
  }
  const ok = $derived(within(db, at, now));

  // The exact minute, as the browser's field writes it, in the person's own time.
  let exact = $state(false);
  const local = (t: number) => new Date(t - new Date(t).getTimezoneOffset() * 6e4).toISOString().slice(0, 16);

  let asking = $state(false);
  let doing = $state(false);
  let failed = $state<unknown>(null);
  let done = $state<{ text: string; href: string } | null>(null);
  const running = $derived(changes.find((c) => c.app === db.app && c.action === "restore" && !!c.at && c.phase === "Running"));
  async function restore() {
    doing = true;
    failed = null;
    try {
      const c = await decided(must(await api.POST("/v0/apps/{name}/database/restore", { params: { path: { name: db.app } }, body: { at: new Date(at).toISOString(), reason: `the database back to ${when(at)}, asked on the Databases page` } })));
      done = { text: waits(c) ? "Asked for. It waits for a yes under Changes." : `On its way back to ${when(at)}. What it holds now stays in a safety backup, so this can be undone.`, href: `/changes/${encodeURIComponent(c.name)}` };
      asking = false;
      if (!waits(c)) moment.show("happy", `${title} goes back to ${when(at)}.`);
      await ondone();
    } catch (e) {
      failed = e;
    } finally {
      doing = false;
    }
  }
</script>

{#if done || running}
  <p class="done" role="status">
    <Mascot mood={running ? "think" : "happy"} size={28} />
    <span>{done?.text ?? `Coming back to ${when(running!.at!)}. I check that the app starts.`}</span>
    <a class="lk" href={done?.href ?? `/changes/${encodeURIComponent(running!.name)}`}>Follow it ›</a>
    {#if done && !running}<button class="lk" onclick={() => (done = null)}>Pick another moment</button>{/if}
  </p>
{:else}
  <div class="bt">
    <div class="bh"><span class="cap2">Back to</span><Seg bind:value={range} options={[["1", "A day"], ["7", "A week"], ["0", "All"]]} label="How far the line goes back" /></div>
    <TimeLine bind:value={at} {from} to={last} {spans} format={when} label="The minute {title} goes back to" />
    <div class="sg">
      {#each quick as m (m.label)}<button type="button" class="b" class:on={m.at === at} aria-pressed={m.at === at} onclick={() => pick(m.at)}>{m.label}</button>{/each}
      {#if exact}
        <input class="in" type="datetime-local" value={local(at)} min={local(first)} max={local(last)} aria-label="The exact minute" onchange={(e) => e.currentTarget.value && pick(Date.parse(e.currentTarget.value))} />
      {:else}<button type="button" class="b" onclick={() => (exact = true)}>The exact minute</button>{/if}
    </div>
    {#if !ok}<p class="small">It reaches {spans.map((s) => `${when(s.from)} to ${s.to === now ? "now" : when(s.to)}`).join(", and ")}. Pick a minute in there.</p>{/if}
    {#if asking}
      <div class="ask" transition:slide={{ duration: moves() ? 200 : 0 }}>
        <p>{title} stops for a few minutes, and its database goes back to <b>{when(at)}</b>. What was written after that is set aside in a safety backup; the app's files stay as they are.</p>
        <span class="ac"><button class="b p" disabled={doing || !ok} onclick={restore}>{doing ? "Asking …" : "Bring it back"}</button><button class="b" disabled={doing} onclick={() => (asking = false)}>Cancel</button></span>
      </div>
    {:else}<span class="ac"><button class="b p" disabled={!ok} onclick={() => (asking = true)}>Bring it back</button></span>{/if}
    {#if failed}<Failure error={failed} doing="bringing the database back" onretry={restore} />{/if}
  </div>
{/if}

<style>
  .bt {
    display: grid;
    gap: var(--s3);
  }
  .bh {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .sg,
  .ac {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .sg .on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .in {
    height: 32px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
  .ask {
    display: grid;
    gap: var(--s3);
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .ask p,
  .done {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.5;
    color: var(--t2);
  }
  .ask b {
    font-weight: 600;
    color: var(--ink);
  }
  .ask .b:not(.p) {
    background: var(--surface);
  }
  .done {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
  }
  .done span {
    flex: 1 1 260px;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
</style>
