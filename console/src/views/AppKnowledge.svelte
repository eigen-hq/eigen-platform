<script lang="ts">
  // How what people write in this app reaches Knowledge (E-479): the way as
  // a picture, how much is there and since when, and when it stopped why
  // and what to do. An admin keeps the app out of it, or lets it in again.
  import type { components } from "../lib/api/schema";
  import { obj, open, type Change } from "../lib/change";
  import { itemPath } from "../lib/route";
  import { plural } from "../lib/text";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  type App = components["schemas"]["App"];
  let {
    app,
    up,
    changes,
    task,
    onswitch,
    onrestart,
    ondiagnose,
  }: {
    app: App;
    // Whether the app runs: while it starts or is down, nothing is wrong here.
    up: boolean;
    changes: Change[];
    // What Ops was just asked to look at on this page.
    task: string | undefined;
    onswitch: (on: boolean) => Promise<void>;
    onrestart: () => Promise<void>;
    ondiagnose: () => Promise<void>;
  } = $props();

  const title = $derived(app.title || app.name);
  const k = $derived(app.knowledge);
  const asked = $derived(changes.some((c) => open(c) && c.action === "update" && "connector" in obj(c.patch)));
  const n = (x: number) => x.toLocaleString("en");
  const reading = $derived(!!k && !k.problem && !!k.total && k.entries < k.total);

  let confirming = $state("");
  let busy = $state(false);
  async function run(what: () => Promise<void>) {
    busy = true;
    await what();
    [busy, confirming] = [false, ""];
  }

  type Trouble = { says: string; why: string; next?: "restart" | "ask" };
  const trouble = $derived.by((): Trouble | null => {
    if (!k?.problem || k.off) return null;
    if (!up) return { says: `Waits for ${title}`, why: `It goes on by itself once ${title} runs.` };
    switch (k.problem) {
      case "away":
        return { says: `${title} does not answer`, why: `Changes wait, and nobody finds its entries meanwhile: only ${title} says who may read them. It goes on by itself once ${title} answers.`, next: "ask" };
      case "refused":
        return { says: `${title} does not let Knowledge in`, why: `The account Knowledge reads with was changed or deleted in ${title}. A restart of ${title} sets it up again.`, next: "restart" };
      case "failed":
        return { says: "Some of it did not arrive", why: "It tries again every minute. If this stays, let Ops look at it.", next: "ask" };
      default:
        return { says: "It stopped looking for changes", why: `What is there stays, what changes in ${title} does not arrive. Let Ops find out why.`, next: "ask" };
    }
  });
</script>

{#if k}
  <section class="sec" aria-labelledby="h-knowledge">
    <div class="sec-head">
      <h2 id="h-knowledge">Knowledge</h2>
      <span>{k.off ? `What people write in ${title} stays in ${title}` : `What people write in ${title} is found in Knowledge, by those who may read it in ${title}`}</span>
      {#if !k.off && k.entries}<a class="end" href="/knowledge#{app.name}">See its entries</a>{/if}
    </div>

    <div class="panel">
      <ol class="way" class:off={k.off} class:cut={!!trouble} aria-label="How it gets there">
        <li><Logo {app} {title} size={34} /><span class="name">{title}<small>{k.total ? `${n(k.total)} to find` : "where people write"}</small></span></li>
        <li class="to"><small>{k.off ? "nothing goes" : k.connector ? "looked at every 5 minutes" : `sent by ${title}`}</small></li>
        <li class="hub"><Icon name="draft" size={18} stroke={1.8} /><span class="name">Knowledge<small>{plural(k.entries, "entry", "entries")}</small></span></li>
        <li class="to"><small>{k.off ? "nothing found" : "each by their rights"}</small></li>
        <li><Icon name="users" size={18} stroke={1.8} /><span class="name">People<small>and their assistants</small></span></li>
      </ol>

      <div class="state" role={trouble && up ? "alert" : undefined}>
        {#if k.off}
          <p><Tag>Off</Tag><strong>Kept out of Knowledge</strong></p>
          <p class="why">{k.entries ? "Its entries leave within a minute. " : ""}Nobody finds {title}'s content there or through their assistant. In {title} itself nothing changed.</p>
        {:else if trouble}
          <p><Tag tone={up ? "warn" : "neutral"}>{!up ? "Waiting" : k.problem === "failed" ? "Incomplete" : "Stopped"}</Tag><strong>{trouble.says}</strong>{#if up && k.problemSince}<span class="when">{ago(k.problemSince)}</span>{/if}</p>
          <p class="why">{trouble.why}</p>
          {#if k.detail && up}
            <details><summary>The error</summary><code>{k.detail}</code></details>
          {/if}
          {#if trouble.next === "ask"}
            <div class="next">{#if task}<span class="when">Ops is looking into it.</span><a href={itemPath("/agents", task)}>Follow Ops</a>{:else}<Button kind="outline" size="sm" disabled={busy} onclick={() => run(ondiagnose)}>Let Ops find out</Button>{/if}</div>
          {:else if trouble.next === "restart"}
            <div class="next">
              {#if confirming === "restart"}
                <Button size="sm" disabled={busy} onclick={() => run(onrestart)}>Yes, restart</Button>
                <Button kind="plain" size="sm" disabled={busy} onclick={() => (confirming = "")}>Cancel</Button>
                <span class="when">{title} is away for a minute or two.</span>
              {:else}
                <Button kind="outline" size="sm" onclick={() => (confirming = "restart")}>Restart {title}</Button>
              {/if}
            </div>
          {/if}
        {:else if !k.at}
          <p><Tag>Starting</Tag><strong>{up ? "The first entries arrive in a few minutes" : `Starts once ${title} runs`}</strong></p>
        {:else if reading}
          <p><Tag tone="ok">Reading</Tag><strong>{n(k.entries)} of {n(k.total ?? 0)} are there</strong><span class="when">the newest first</span></p>
          <span class="track" role="progressbar" aria-label="Read so far" aria-valuemin="0" aria-valuemax={k.total} aria-valuenow={k.entries}><span style:width="{Math.max(2, (100 * k.entries) / (k.total ?? 1))}%"></span></span>
          <p class="why">It reads slowly on purpose, so {title} stays quick for people. After this, only what changed.</p>
        {:else}
          <p><Tag tone="ok">{k.connector ? "Up to date" : "On"}</Tag><strong>{k.entries ? `${plural(k.entries, "entry", "entries")} in Knowledge` : `Nothing written in ${title} yet`}</strong><span class="when">{k.connector ? "looked at" : "last heard"} {ago(k.at)}, here since {ago(k.since)}</span></p>
          {#if k.connector}<p class="why">{title} decides at each search who finds what. A page it hides or deletes is gone here too.</p>{/if}
        {/if}
      </div>

      {#if k.connector}
        <div class="switch">
          {#if asked}
            <span class="when"><Icon name="clock" size={13} />This is being changed.</span>
          {:else if k.off}
            <Button size="sm" disabled={busy} onclick={() => run(() => onswitch(true))}>Bring it into Knowledge</Button>
          {:else if confirming === "off"}
            <span class="when">Its {plural(k.entries, "entry leaves", "entries leave")} Knowledge, for everyone. In {title} nothing changes.</span>
            <Button kind="warn" size="sm" disabled={busy} onclick={() => run(() => onswitch(false))}>Yes, keep it out</Button>
            <Button kind="plain" size="sm" disabled={busy} onclick={() => (confirming = "")}>Cancel</Button>
          {:else}
            <Button kind="plain" size="sm" onclick={() => (confirming = "off")}>Keep it out of Knowledge</Button>
          {/if}
        </div>
      {/if}
    </div>
  </section>
{/if}

<style>
  .panel {
    border: 1px solid var(--color-line);
    border-radius: var(--radius-panel);
    background: var(--color-surface);
  }
  .way {
    display: grid;
    grid-template-columns: auto minmax(90px, 1fr) auto minmax(90px, 1fr) auto;
    align-items: center;
    gap: 0 12px;
    margin: 0;
    padding: 18px 20px;
    list-style: none;
    border-bottom: 1px solid var(--color-line);
  }
  .way li {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    color: var(--color-ink);
  }
  .way .hub {
    padding: 8px 14px;
    border: 1px solid var(--color-line-strong);
    border-radius: var(--radius-control);
  }
  .name {
    display: grid;
    font-size: 13.5px;
    font-weight: 600;
  }
  small {
    font-size: 12px;
    font-weight: 400;
    color: var(--color-muted);
  }
  /* The line between two ends: whole while it flows, broken where it stops. */
  .way .to {
    display: grid;
    justify-items: center;
    padding-bottom: 6px;
    border-bottom: 2px solid var(--color-ok);
    margin-bottom: 22px;
    text-align: center;
  }
  .way.cut .to:nth-child(2) {
    border-bottom: 2px dashed var(--color-warn-edge);
  }
  .way.off .to {
    border-bottom: 2px dashed var(--color-line-strong);
  }
  .way.off .hub,
  .way.off li:last-child {
    color: var(--color-muted);
  }
  .state,
  .switch {
    padding: 14px 20px;
  }
  .state {
    display: grid;
    gap: 8px;
  }
  .state p {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
    margin: 0;
    font-size: 14px;
  }
  .state .why {
    max-width: 72ch;
    font-size: 13.5px;
    line-height: 1.5;
    color: var(--color-text);
  }
  strong {
    font-weight: 600;
    color: var(--color-ink);
  }
  .when {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .next,
  .switch {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .switch {
    justify-content: flex-end;
    padding-block: 10px;
    border-top: 1px solid var(--color-line);
  }
  .next a {
    font-size: 12.5px;
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .track {
    display: block;
    height: 6px;
    max-width: 420px;
    border-radius: 3px;
    background: var(--color-line);
    overflow: hidden;
  }
  .track span {
    display: block;
    height: 100%;
    border-radius: 3px;
    background: var(--color-ok);
  }
  details summary {
    width: fit-content;
    font-size: 12.5px;
    color: var(--color-muted);
    cursor: pointer;
  }
  details code {
    display: block;
    margin-top: 6px;
    font-family: var(--font-mono);
    font-size: 12px;
    overflow-wrap: anywhere;
    color: var(--color-text);
  }
  /* Narrow: the way runs down, each line beside the next step. */
  @media (max-width: 760px) {
    .way {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
    }
    .way .to {
      justify-items: start;
      margin: 0 0 0 16px;
      padding: 8px 0 8px 16px;
      border-bottom: 0;
      border-left: 2px solid var(--color-ok);
    }
    .way.cut .to:nth-child(2) {
      border-bottom: 0;
      border-left: 2px dashed var(--color-warn-edge);
    }
    .way.off .to {
      border-bottom: 0;
      border-left: 2px dashed var(--color-line-strong);
    }
    .switch {
      justify-content: flex-start;
    }
  }
</style>
