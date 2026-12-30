<script lang="ts">
  // Moving the whole cell, or leaving for good (E-616): the plan first, in
  // the cell's own numbers, then the steps from the final export to the
  // proof that nothing of the cell is left (E-615). What the cell can do
  // it does here (the export); what happens outside it (a DNS record, the
  // new server, a command on each machine) the step names with what to type.
  import { backedUp } from "./backups";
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
  import Step from "../../ds/page/Step.svelte";
  import Along from "./Along.svelte";
  import NewServer from "./NewServer.svelte";

  type S = components["schemas"];
  type For = "move" | "leave";
  let { apps = [], what = "move", ontarget, onend }: { apps?: S["App"][]; what?: For; ontarget?: () => void; onend?: () => void } = $props();

  let plan = $state<S["MoveOutPlan"] | null>(null);
  let failed = $state<unknown>(null);
  let writing = $state(false);
  /** They move with an export, by hand: another address, or a host's way. */
  let byHand = $state(false);
  /** The cell was moving and no longer answers. */
  let away = $state(false);
  const moving = $derived(!!plan?.run?.at);
  async function load() {
    try {
      const [p, x] = await Promise.all([api.GET("/v0/move-out", { params: { query: { for: what === "move" && byHand ? "export" : what } } }), api.GET("/v0/exports")]);
      plan = must(p);
      away = false;
      writing = must(x).exports.some((e) => e.phase === "Pending" || e.phase === "Running");
      failed = null;
    } catch (e) {
      // While it moves, no answer is what one expects towards the end.
      if (moving && ["rest", "platform", "stops"].includes(plan?.run?.step ?? "")) away = true;
      else failed = e;
    }
  }
  // One step at a time: the first that is not done, or the one they opened.
  let picked = $state("");
  const open = $derived(picked || plan?.steps.find((s) => s.state !== "done")?.id);
  // A new plan each time the choice changes.
  $effect(() => {
    void what;
    void byHand;
    picked = "";
    load();
  });
  $effect(() => {
    const t = setInterval(load, writing || moving ? 3000 : 30000);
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
  const shown = $derived(apps.filter(backedUp).map((a) => ({ title: a.title || a.name, mark: mark(logoKeys(a)) })));
</script>

{#if failed}<Failure error={failed} doing="working out the plan" onretry={load} />{/if}

{#if plan?.for === "move"}
  <NewServer {plan} {away} apps={shown} {ontarget} onplan={(p) => (plan = p)} onhand={() => (byHand = true)} />
{:else if plan}
  {#if byHand && what === "move"}<p class="sh-p"><button type="button" class="lk" onclick={() => (byHand = false)}>Keep the address and everyone's passwords instead</button></p>{/if}
  {@const t = plan.takes}
  <Along
    apps={shown}
    says={t.bytes ? big(t.bytes) : plural(t.apps, "app")}
    note={[plural(t.people, "person", "people"), t.mailboxes ? plural(t.mailboxes, "mailbox", "mailboxes") : ""].filter(Boolean).join(", ")}
    ready={!!t.export}
    to={plan.for === "export" ? { icons: ["server"], label: "A new server" } : undefined}
  />

  {#if plan.notice[0]}<p class="lead">{plan.notice[0]}</p>{/if}

  <ol class="steps" aria-label="Steps">
    {#each plan.steps as s, i (s.id)}
      <Step n={i + 1} title={s.title} note={s.says} state={s.state === "done" ? "done" : s.id === open ? "now" : "later"} always onopen={s.id === open ? undefined : () => (picked = s.id)}>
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
        {#if s.id === "end" && plan.for === "leave" && onend}<div class="acts here"><button class="b" onclick={onend}>Or do it from here</button></div>{/if}
        {#if s.id === "plan" && plan.plan}<div class="acts"><a class="b" href={plan.plan.url} target="_blank" rel="noreferrer">Open {plan.plan.name} <Icon name="out" size={13} /></a></div>{/if}
      </Step>
    {/each}
  </ol>

  <details class="care">
    <summary>Details</summary>
    <ul>{#each [...plan.notice.slice(1), ...plan.risks] as r, i (i)}<li>{r}</li>{/each}{#each plan.left as l, i (i)}<li>{l.what}: {l.todo}.</li>{/each}</ul>
  </details>
{/if}

<style>
  .lead {
    margin: 0 0 var(--s5);
    text-align: center;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .care {
    margin-bottom: var(--s4);
  }
  .care summary {
    width: fit-content;
    margin-bottom: 8px;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .care ul {
    display: grid;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-sm);
    line-height: 1.45;
    text-wrap: pretty;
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
  .here {
    margin-top: 8px;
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
</style>
