<script lang="ts">
  // Moving the whole cell to a new server under the same address (E-1862).
  // Before: one step at a time, what to rent, the page to keep, the mail to
  // everyone, the one button; the others are their names, which open them.
  // Then how far it is, with the way to call it off. This console goes away with the old
  // server, so whoever watches is told in time where to go on: on the page
  // they saved. What stands here stays when the cell no longer answers.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import type { Mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import Shift from "./Shift.svelte";
  import { provider } from "../../shell/provider.svelte";
  import { takeSheet } from "../../lib/emergency";
  import { clock24, fieldTime, whenAt } from "../../lib/time";
  import { personName } from "../../lib/who";
  import CopyValue from "../../lib/ui/CopyValue.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Step from "../../ds/page/Step.svelte";

  type S = components["schemas"];
  type Plan = S["MoveOutPlan"];
  let { plan, apps, away = false, onplan, ontarget, onhand }: { plan: Plan; apps: { title: string; mark?: Mark }[]; /** The cell no longer answers. */ away?: boolean; onplan: (p: Plan) => void; ontarget?: () => void; onhand: () => void } = $props();

  let tried = $state<{ at: string; error: unknown; doing: string; again: () => void } | null>(null);
  let busy = $state("");
  async function act(at: string, doing: string, run: () => Promise<unknown>) {
    busy = at;
    tried = null;
    try {
      await run();
    } catch (error) {
      tried = { at, error, doing, again: () => act(at, doing, run) };
    } finally {
      busy = "";
    }
  }
  let sure = $state(false);
  let saved = $state(false);
  let address = $state("");
  const isAddress = $derived(/^(\d{1,3}\.){3}\d{1,3}$/.test(address.trim()));
  const read = async () => onplan(must(await api.GET("/v0/move-out", { params: { query: { for: "move" } } })));
  const getSheet = () => act("sheet", "creating the page", async () => (await takeSheet("move"), (saved = true), (picked = "sheet"), await read()));
  const start = () => act("go", "starting the move", async () => (onplan(must(await api.POST("/v0/move-out", { body: { domain: plan.domain, ...(address.trim() ? { address: address.trim() } : {}) } }))), (sure = false)));
  const stop = () => act("run", "calling off the move", async () => onplan(must(await api.DELETE("/v0/move-out"))));

  // An evening, a full day from now: enough to finish what one is at.
  const evening = new Date();
  evening.setDate(evening.getDate() + (evening.getHours() < 17 ? 1 : 2));
  evening.setHours(18, 0, 0, 0);
  let when = $state(evening.getTime());
  let again = $state(false);
  const tell = () => act("tell", "telling your people", async () => ((picked = "tell"), onplan(must(await api.POST("/v0/move-out/announcement", { body: { at: new Date(when).toISOString() } }))), (again = false)));
  const untell = () => act("tell", "taking back the announcement", async () => onplan(must(await api.DELETE("/v0/move-out/announcement"))));

  const run = $derived(plan.run?.at ? plan.run : undefined);
  const ways = ["apps", "doors", "rest", "platform", "stops"] as const;
  const at = $derived(away ? ways.length : ways.indexOf(run?.step ?? "apps"));
  const parts = $derived([
    { id: "apps", title: "Backing up every app", note: "Everyone goes on working." },
    { id: "doors", title: "Closing the apps", note: "Whoever opens one reads that it is moving." },
    { id: "rest", title: "Saving what changed since", note: "" },
    { id: "platform", title: "Saving accounts and settings", note: "" },
    { id: "stops", title: "Stopping this server", note: "Its data stays on it." },
  ]);
  const own = $derived((plan.entries ?? []).filter((e) => e.zone));
  const yours = $derived((plan.entries ?? []).filter((e) => !e.zone).map((e) => `${e.type} ${e.name}`).join(", "));
  const step = (id: string) => plan.steps.find((s) => s.id === id);
  const install = $derived(step("install"));
  // Whether the server is there only the person knows.
  let have = $state(false);
  let alone = $state(false);
  let picked = $state("");
  const isDone = (s: Plan["steps"][number]) => s.state === "done" || (s.id === "server" && have);
  const open = $derived(picked || plan.steps.find((s) => !isDone(s) && !(s.id === "tell" && alone))?.id);
  const hours = (m: number) => (m < 60 ? `${m} min` : `${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} min` : ""}`);
  // The browser keeps what the person needs when the cell stops answering.
  let began = $state(false);
  $effect(() => {
    if (run) untrack(() => (began = true));
  });
</script>

{#snippet records()}
  <div class="tbl">
    <table>
      <thead><tr><th>Type</th><th>Name</th><th>Now</th></tr></thead>
      <tbody>{#each plan.entries ?? [] as e, i (i)}<tr><td>{e.type}</td><td class="mono">{e.name}</td><td class="mono">{e.now}</td></tr>{/each}</tbody>
    </table>
  </div>
{/snippet}

{#snippet picture(part?: number)}<Shift {apps} says={plural(plan.takes.apps, "app")} note={plural(plan.takes.people, "person", "people")} {part} />{/snippet}

{#if run || (away && began)}
  {@render picture(away || at > 2 ? 1 : at > 0 ? 0.85 : (0.8 * (run?.done ?? 0)) / (run?.of || 1))}
  <h3 class="ask">{away || run?.step === "stops" ? "Now go on with the page you saved" : run?.stopping ? "Calling off the move" : "Moving to a new server"}</h3>
  {#if away}<p class="sh-p">This server has stopped. The page has your next steps, with the command and the code for the new server.</p>
  {:else if run?.step === "stops"}<p class="sh-p">Everything is saved. This server stops within minutes, and this console with it.</p>
  {:else if run?.quiet}<p class="sh-p">Nobody gets into the apps since {clock24(run.quiet)}.</p>
  {:else if run?.by}<p class="sh-p">{personName(run.by)} started it.</p>{/if}
  <ol class="steps" aria-label="How far the move is">
    {#each parts as p, i (p.id)}
      <Step n={i + 1} title={p.title} note={i === at && run?.of ? `${run.done} of ${run.of}` : p.note} state={i < at ? "done" : i === at ? "now" : "later"} />
    {/each}
  </ol>
  {#if away}<Notice>To stay on the old server after all, run the command from the page there. It comes back as it was.</Notice>
  {:else if run?.step !== "stops"}<div class="acts"><button class="b" disabled={!!busy || run?.stopping} onclick={stop}>{run?.stopping ? "One moment …" : "Stay here after all"}</button></div>{/if}
  {#if tried?.at === "run"}<div class="tf"><Failure error={tried.error} doing={tried.doing} onretry={tried.again} /></div>{/if}
{:else}
  {#if plan.run?.failed}<div class="tf"><Failure error={`${plan.run.failed}${plan.run.raw ? ` Details: ${plan.run.raw}` : ""}`} doing="moving to a new server" /></div>{/if}

  {@render picture()}
  {#if plan.notice[0]}<p class="lead">{plan.notice[0]}</p>{/if}

  <ol class="steps" aria-label="Steps">
    {#each plan.steps as s, i (s.id)}
      <Step n={i + 1} title={s.title} note={s.says} state={isDone(s) ? "done" : s.id === open ? "now" : "later"} always onopen={s.id === open ? undefined : () => (picked = s.id)}>
        {#if s.id === "target" && ontarget}<div class="acts"><button class="b p" onclick={ontarget}>Choose a place</button></div>
        {:else if s.id === "server"}
          {#if s.reverseDns}
            <div class="acts adrs">
              <input class="in" bind:value={address} inputmode="decimal" autocomplete="off" spellcheck="false" aria-label="The new server's address" placeholder="Its address" />
              <button class="b" disabled={!isAddress} onclick={() => provider.open("reverse-dns", undefined, address.trim())}>Set reverse DNS</button>
              <button class="b" disabled={!isAddress} onclick={() => provider.open("mail-port", undefined, address.trim())}>Open port 25</button>
            </div>
          {/if}
          <div class="acts"><button class="b p" onclick={() => ((have = true), (picked = ""))}>The server is there</button><button class="b" onclick={() => provider.open("ports")}>Which ports?</button></div>
        {:else if s.id === "sheet"}
          <div class="acts"><button class="b" class:p={s.state === "next"} disabled={!!busy} onclick={getSheet}>{busy === "sheet" ? "One moment …" : s.state === "done" ? "Download again" : "Download the page"}</button></div>
          {#if saved}<Notice>Saved. Open it once, to know where it is.</Notice><div class="acts told"><button class="b p" onclick={() => (picked = "")}>Next</button></div>{/if}
        {:else if s.id === "tell"}
          {#if plan.told && !again}
            <Notice>{plan.told.people} people know: {whenAt(plan.told.at)}</Notice>
            <div class="acts told"><button class="b p" onclick={() => (picked = "")}>Next</button><button class="b" disabled={!!busy} onclick={() => ((when = Date.parse(plan.told!.at)), (again = true))}>Another time</button><button class="b" disabled={!!busy} onclick={untell}>{busy === "tell" ? "One moment …" : "Tell them it is off"}</button></div>
          {:else}
            <div class="acts">
              <input class="in" type="datetime-local" value={fieldTime(untrack(() => when))} min={fieldTime(Date.now())} disabled={!!busy} aria-label="When the move begins" oninput={(e) => (when = Date.parse(e.currentTarget.value))} />
              <button class="b p" disabled={!!busy || !when} onclick={tell}>{busy === "tell" ? "One moment …" : again ? "Send the new time" : "Send the mail"}</button>
              {#if again}<button class="b" onclick={() => (again = false)}>Not now</button>{:else}<button class="b" onclick={() => ((alone = true), (picked = ""))}>Skip</button>{/if}
            </div>
          {/if}
        {:else if s.id === "go"}
          {#if sure}
            {#if own.length}
              <label class="adr">The new server's address<input class="in" bind:value={address} inputmode="decimal" autocomplete="off" spellcheck="false" placeholder="203.0.113.10" /><small>{#if yours.length}Then I change your DNS entries in {own[0]?.zone} myself, except {yours}: those are yours to change.{:else}Then I change your DNS entries in {own[0]?.zone} myself.{/if}</small></label>
            {/if}
            <p class="sh-p">Is the new server there, and the page saved?</p>
            <div class="acts"><button class="b p" disabled={!!busy} onclick={start}>{busy === "go" ? "One moment …" : "Start the move now"}</button><button class="b" onclick={() => (sure = false)}>Not yet</button></div>
          {:else}
            <div class="acts"><button class="b" class:p={s.state === "next"} disabled={s.state !== "next"} onclick={() => (sure = true)}>Start the move</button></div>
          {/if}
        {:else if s.id === "address" && plan.entries?.length}{@render records()}
        {:else if s.id === "end" && s.command}<CopyValue value={s.command} box label="the command that deletes the old server" />{/if}
        {#if s.id === "install" && install?.minutes}<p class="dim">About {hours(install.minutes)}</p>{/if}
        {#if tried?.at === s.id}<div class="tf"><Failure error={tried.error} doing={tried.doing} onretry={tried.again} /></div>{/if}
      </Step>
    {/each}
  </ol>

  <details class="care">
    <summary>Details</summary>
    <ul>{#each [...plan.notice.slice(1), ...plan.risks] as r, i (i)}<li>{r}</li>{/each}{#each plan.left as l, i (i)}<li>{l.what}: {l.todo}.</li>{/each}</ul>
  </details>
  <p class="dim">A new address, or a host that brings its own? <button type="button" class="lk" onclick={onhand}>Move with an export</button></p>
{/if}

<style>
  .ask {
    margin: 0 0 6px;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .steps {
    margin: var(--s5) 0;
    padding: 0;
  }
  .lead {
    margin: 0;
    text-align: center;
    font-size: var(--t-sm);
    color: var(--mute);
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
    color: var(--mute);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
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
  .told {
    margin-top: var(--s3);
  }
  .tbl {
    overflow-x: auto;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--t-cap);
  }
  th,
  td {
    padding: 8px 12px;
    text-align: left;
    vertical-align: top;
    overflow-wrap: anywhere;
  }
  th:first-child,
  td:first-child {
    overflow-wrap: normal;
  }
  td:nth-child(2) {
    min-width: 9.5rem;
  }
  th {
    font-weight: 400;
    color: var(--mute);
  }
  tbody tr {
    border-top: 1px solid var(--line);
  }
  .adr {
    display: grid;
    gap: 6px;
    max-width: 22rem;
    margin-bottom: var(--s3);
    font-size: var(--t-sm);
  }
  .adrs {
    margin-bottom: var(--s2);
  }
  .adrs .in {
    width: 10.5rem;
  }
  .adr small,
  .dim {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .dim {
    margin: 0;
  }
  .tf {
    margin: var(--s3) 0;
  }
</style>
