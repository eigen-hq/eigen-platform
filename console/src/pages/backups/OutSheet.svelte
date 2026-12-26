<script lang="ts">
  // Moving the whole cell, or leaving for good (E-616): the plan first, in
  // the cell's own numbers, then the steps from the final export to the
  // proof that nothing of the cell is left (E-615). What the cell can do
  // it does here (the export); what happens outside it (a DNS record, the
  // new server, a command on each machine) the step names with what to type.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { bytes as big } from "../../lib/change";
  import { download } from "../../lib/csv";
  import { logoKeys, mark } from "../../lib/logos";
  import { machineName, plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { toClipboard } from "../../lib/clipboard";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Step from "../../ds/page/Step.svelte";
  import Along from "./Along.svelte";

  type S = components["schemas"];
  type For = "move" | "leave";
  let { apps = [], what = $bindable("move"), ontarget, onend }: { apps?: S["App"][]; what?: For; ontarget?: () => void; onend?: () => void } = $props();

  let plan = $state<S["MoveOutPlan"] | null>(null);
  let failed = $state<unknown>(null);
  let writing = $state(false);
  async function load() {
    try {
      const [p, x] = await Promise.all([api.GET("/v0/move-out", { params: { query: { for: what } } }), api.GET("/v0/exports")]);
      plan = must(p);
      writing = must(x).exports.some((e) => e.phase === "Pending" || e.phase === "Running");
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  // A new plan each time the choice changes.
  $effect(() => {
    void what;
    load();
  });
  $effect(() => {
    const t = setInterval(load, writing ? 3000 : 30000);
    return () => clearInterval(t);
  });

  // at is the step the action belongs to, where its failure shows.
  let tried = $state<{ at: string; error: unknown; doing: string; again: () => void } | null>(null);
  let busy = $state(false);
  async function act(at: string, doing: string, run: () => Promise<unknown>) {
    busy = true;
    tried = null;
    try {
      await run();
    } catch (error) {
      tried = { at, error, doing, again: () => act(at, doing, run) };
    } finally {
      busy = false;
      await load();
    }
  }
  // The final export: from here on mail from outside waits at its senders (E-630).
  const exportNow = () => act("export", "starting the export", async () => must(await api.POST("/v0/exports", { body: { final: true } })));
  const takeAgain = () => act("export", "taking mail again", async () => must(await api.DELETE("/v0/mail/pause")));
  // The cell's name as the file the new server's install reads (E-651).
  const takeName = () => act("address", "getting the name", async () => download("names.env", must(await api.POST("/v0/move-out/name")).file, "text/plain"));
  let copied = $state("");
  async function copy(text: string) {
    try {
      await toClipboard(text);
      copied = text;
    } catch {
      copied = `failed:${text}`;
    }
    setTimeout(() => (copied = ""), 1600);
  }

  const hours = (m: number) => (m < 60 ? `${m} min` : `${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} min` : ""}`);
  const icons: Record<string, IconName> = { here: "out", dns: "globe", new: "server", machines: "server", host: "out" };
  const shown = $derived(apps.filter((a) => !a.owner && !a.copyOf).map((a) => ({ title: a.title || a.name, mark: mark(logoKeys(a)) })));
</script>

<div class="seg"><Seg bind:value={what} options={[["move", "To a new server"], ["leave", "Leave for good"]]} label="Where the cell goes" /></div>

{#if failed}<Failure error={failed} doing="working out the plan" onretry={load} />{/if}

{#if plan}
  {@const t = plan.takes}
  <Along
    apps={shown}
    says={t.bytes ? big(t.bytes) : plural(t.apps, "app")}
    note={plural(t.people, "person", "people")}
    ready={!!t.export}
    to={plan.for === "move" ? { icons: ["server"], label: "A new server" } : undefined}
  />

  <div class="facts">
    <div><small>Takes along</small><b>{plural(t.apps, "app")}</b><span>{[plural(t.people, "person", "people"), t.mailboxes ? plural(t.mailboxes, "mailbox", "mailboxes") : ""].filter(Boolean).join(", ")}</span></div>
    <div><small>{plan.for === "move" ? "People wait" : "The final export"}</small><b>{plan.quiet ? `about ${hours(plan.quiet)}` : "not measured"}</b><span>{plan.quiet ? (plan.for === "move" ? "export, install, bring in" : "then it ends") : "the export measures it"}</span></div>
    <div><small>Address</small><b class="dom">{plan.domain}</b><span>{plan.for === "leave" ? (plan.named ? "ends" : "yours to keep") : plan.named ? "moves with the name" : "stays; DNS changes"}</span></div>
  </div>

  <div class="two">
    <section><h3 class="cap2">People notice</h3>{#each plan.notice as n, i (i)}<p><Icon name="team" size={14} />{n}</p>{/each}</section>
    <section><h3 class="cap2">At risk</h3>{#each plan.risks as r, i (i)}<p><Icon name="warn" size={14} />{r}</p>{/each}</section>
  </div>

  <ol class="steps" aria-label="Steps">
    {#each plan.steps as s, i (s.id)}
      <Step n={i + 1} title={s.title} note={s.says} state={s.state === "next" ? "now" : s.state} always>
        <div class="who"><Icon name={icons[s.where] ?? "out"} size={13} />{s.where === "here" ? "This cell" : s.where === "dns" ? "Your DNS provider" : s.where === "new" ? "The new server" : s.where === "host" ? (plan.plan?.name ?? "Your host") : "Each machine"}{#if s.minutes}<span>· about {hours(s.minutes)}</span>{/if}</div>
        {#if s.id === "target" && ontarget}
          <div class="acts"><button class="b" class:p={s.state === "next"} onclick={ontarget}>Choose a place of your own</button></div>
        {/if}
        {#if s.id === "address" && plan.named}
          <div class="acts"><button class="b" class:p={s.state === "next"} disabled={busy} onclick={takeName}>Download names.env</button></div>
          <p class="proof"><Icon name="lock" size={13} />Whoever has this file decides where {plan.domain} leads. Give it only to whoever installs the new cell.</p>
        {/if}
        {#if s.id === "export"}
          <div class="acts">
            <button class="b" class:p={s.state === "next"} disabled={writing || busy} onclick={exportNow}>{writing ? "Exporting …" : s.state === "done" ? "Export again" : "Export now"}</button>
            {#if plan.mailPaused}<button class="b" disabled={busy} onclick={takeAgain}>Take mail again</button>{/if}
          </div>
        {/if}
        {#if tried?.at === s.id}<div class="tf"><Failure error={tried.error} doing={tried.doing} onretry={tried.again} /></div>{/if}
        {#if s.command}
          <div class="code"><code>{s.command}</code><button class="b" onclick={() => copy(s.command ?? "")}><Icon name={copied === s.command ? "check" : "copy"} />{copied === s.command ? "Copied" : copied === `failed:${s.command}` ? "Copy failed" : "Copy"}</button></div>
        {/if}
        {#if s.machines?.length && s.machines.length > 1}
          <ol class="order" aria-label="In this order">{#each s.machines as m, k (m)}<li><b>{k + 1}</b>{machineName(m)}</li>{/each}</ol>
        {/if}
        {#if s.id === "end"}
          {#if plan.for === "leave" && onend}<div class="acts"><button class="b" onclick={onend}>Or do it from here</button></div>{/if}
          <p class="proof"><Icon name="check" size={13} />It ends with its proof: what went, and that nothing is left.</p>
        {/if}
        {#if s.id === "plan" && plan.plan}<div class="acts"><a class="b" href={plan.plan.url} target="_blank" rel="noreferrer">Open {plan.plan.name} <Icon name="out" size={13} /></a></div>{/if}
      </Step>
    {/each}
  </ol>

  {#if plan.left.length}
    <details>
      <summary class="prow">
        <span class="mt neu"><Icon name="info" /></span>
        <span class="nm">What does not move<small>{plural(plan.left.length, "thing")}, each with what to do</small></span>
        <span class="tr"><span class="chev"><Icon name="caret" size={14} /></span></span>
      </summary>
      {#each plan.left as l, i (i)}<Row title={l.what} note={`${l.why[0]?.toUpperCase()}${l.why.slice(1)}. ${l.todo}.`} />{/each}
    </details>
  {/if}
{/if}

<style>
  .seg {
    display: flex;
    justify-content: center;
    margin-bottom: var(--s3);
  }
  .facts {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
    margin: var(--s4) 0;
  }
  .facts > div {
    display: grid;
    gap: 2px;
    padding: var(--s3) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    min-width: 0;
  }
  .facts small,
  .facts span {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .facts b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    font-variant-numeric: tabular-nums;
  }
  .facts .dom {
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  .two {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: var(--s4);
    margin-bottom: var(--s5);
  }
  .two h3 {
    margin: 0 0 10px;
  }
  .two p {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr);
    gap: 8px;
    margin: 0 0 8px;
    font-size: var(--t-sm);
    line-height: 1.45;
    text-wrap: pretty;
  }
  .two :global(svg) {
    margin-top: 3px;
    color: var(--mute);
  }
  .steps {
    margin: 0 0 var(--s5);
    padding: 0;
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-bottom: 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .code {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 8px;
    margin-top: 8px;
  }
  .code code {
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-family: var(--font-mono);
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
  .order {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 8px 0 0;
    padding: 0;
    list-style: none;
  }
  .order li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 10px 4px 4px;
    border-radius: 999px;
    background: var(--bg-page);
    font-size: var(--t-cap);
  }
  .order b {
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: 11px;
  }
  .proof {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 8px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tf {
    margin-top: var(--s3);
  }
  @container sec (max-width: 640px) {
    .facts,
    .two {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 640px) {
    .facts,
    .two {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
