<script lang="ts">
  // How what people write in this app reaches Knowledge (E-479): the way as
  // a picture, how much is there and since when, and when it stopped why
  // and what to do. An admin keeps the app out of it, or lets it in again.
  import type { components } from "../../../lib/api/schema";
  import { obj, open, type Change } from "../../../lib/change";
  import { logoKeys, mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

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
    try {
      await what();
    } finally {
      [busy, confirming] = [false, ""];
    }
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
  // How it stands, in a word with its dot.
  const word = $derived.by((): [string, string] => {
    if (!k) return ["", "none"];
    if (k.off) return ["Off", "none"];
    if (trouble) return !up ? ["Waiting", "wait"] : [k.problem === "failed" ? "Incomplete" : "Stopped", "warn"];
    if (!k.at) return ["Starting", "wait"];
    if (reading) return ["Reading", "ok"];
    return [k.connector ? "Up to date" : "On", "ok"];
  });
</script>

{#if k}
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{k.off ? `What people write in ${title} stays in ${title}` : `Found in Knowledge by those who may read it in ${title}`}</span>
      <span class="ap-z"><span class="zs {word[1]}"><i></i>{word[0]}</span>{#if trouble && up && k.problemSince}<span>{ago(k.problemSince)}</span>{:else if k.at && !k.off}<span>{k.connector ? "looked at" : "last heard"} {ago(k.at)}</span>{/if}</span>
    </div>
    {#if !k.off && k.entries}<span class="ap-a"><a class="b" href="/knowledge#{app.name}">See its entries</a></span>{/if}
  </div>

  <div class="ax-pic">
    <div class="kw" class:off={k.off} role="img" aria-label="How it gets to Knowledge: {k.off ? 'nothing goes' : trouble ? 'stopped' : 'flowing'}">
      <span class="n"><AppIcon {title} mark={mark(logoKeys(app))} size={32} /><b>{title}</b><small>{k.total ? `${n(k.total)} to find` : "where people write"}</small></span>
      <span class="l" class:cut={!!trouble || k.off}><small>{k.off ? "nothing goes" : k.connector ? "every 5 minutes" : `sent by ${title}`}</small></span>
      <span class="n hub"><span class="mt neu"><Icon name="know" /></span><b>Knowledge</b><small>{plural(k.entries, "entry", "entries")}</small></span>
      <span class="l" class:cut={k.off}><small>{k.off ? "nothing found" : "each by their rights"}</small></span>
      <span class="n"><span class="mt neu"><Icon name="team" /></span><b>People</b><small>and their assistants</small></span>
    </div>
  </div>

  <div class="ax-card" role={trouble && up ? "alert" : undefined}>
    {#if k.off}
      <Row icon="eye" title="Kept out of Knowledge" note="{k.entries ? 'Its entries leave within a minute. ' : ''}Nobody finds its content there or through their assistant. In {title} itself nothing changed.">
        {#snippet trail()}{#if k!.connector && !asked}<button class="b p" disabled={busy} onclick={() => run(() => onswitch(true))}>Bring it into Knowledge</button>{/if}{/snippet}
      </Row>
    {:else if trouble}
      <Row icon="warn" title={trouble.says} note={trouble.why}>
        {#snippet trail()}
          {#if trouble!.next === "ask"}
            {#if task}<a class="lk" href={itemPath("/agents", task)}>Follow Ops ›</a>{:else}<button class="b" disabled={busy} onclick={() => run(ondiagnose)}>Let Ops find out</button>{/if}
          {:else if trouble!.next === "restart" && confirming !== "restart"}
            <button class="b" onclick={() => (confirming = "restart")}>Restart {title}</button>
          {/if}
        {/snippet}
      </Row>
      {#if trouble.next === "ask" && task}<p class="ax-open ax-note">Ops is looking into it.</p>{/if}
      {#if confirming === "restart"}
        <div class="ax-open ax-acts">
          <button class="b p" disabled={busy} onclick={() => run(onrestart)}>Yes, restart</button>
          <button class="b" disabled={busy} onclick={() => (confirming = "")}>Cancel</button>
          <span class="ax-note">{title} is away for a minute or two.</span>
        </div>
      {/if}
    {:else if !k.at}
      <Row icon="spark" title={up ? "The first entries arrive in a few minutes" : `Starts once ${title} runs`} />
    {:else if reading}
      <Row icon="know" title="{n(k.entries)} of {n(k.total ?? 0)} are there" note="The newest first. It reads slowly on purpose, so {title} stays quick for people; after this, only what changed." />
      <span class="track" role="progressbar" aria-label="Read so far" aria-valuemin="0" aria-valuemax={k.total} aria-valuenow={k.entries}><span style:width="{Math.max(2, (100 * k.entries) / (k.total ?? 1))}%"></span></span>
    {:else}
      <Row icon="know" title={k.entries ? `${plural(k.entries, "entry", "entries")} in Knowledge` : `Nothing written in ${title} yet`} note={[k.since ? `Here since ${ago(k.since)}` : "", k.connector ? `${title} decides at each search who finds what` : ""].filter(Boolean).join("; ")} />
    {/if}

    {#if k.connector && !k.off}
      <Row icon="eye" title="Its content in Knowledge" note={asked ? "This is being changed." : confirming === "off" ? `Its ${plural(k.entries, "entry leaves", "entries leave")} Knowledge, for everyone. In ${title} nothing changes.` : "An admin can keep it out; in the app nothing changes"}>
        {#snippet trail()}
          {#if !asked}
            {#if confirming === "off"}
              <button class="b p" disabled={busy} onclick={() => run(() => onswitch(false))}>Yes, keep it out</button>
              <button class="b" disabled={busy} onclick={() => (confirming = "")}>Cancel</button>
            {:else}
              <button class="b" onclick={() => (confirming = "off")}>Keep it out of Knowledge</button>
            {/if}
          {/if}
        {/snippet}
      </Row>
    {/if}
    {#if k.off && asked}<p class="ax-open ax-note">This is being changed.</p>{/if}
  </div>

  <Tech
    cells={[
      ["How it arrives", k.connector ? "The platform reads it every 5 minutes" : `${title} sends it by itself`],
      ["Entries", `${n(k.entries)}${k.total ? ` of ${n(k.total)}` : ""}`],
      ...(k.since ? [["Here since", new Date(k.since).toLocaleString()] as [string, string]] : []),
      ...(k.at ? [["Last looked at", new Date(k.at).toLocaleString()] as [string, string]] : []),
      ...(k.problem ? [["Problem", `${k.problem}${k.problemSince ? `, since ${new Date(k.problemSince).toLocaleString()}` : ""}`] as [string, string]] : []),
      ...(k.detail ? [["The error", k.detail] as [string, string]] : []),
    ]}
  />
{/if}

<style>
  /* The way: the app, Knowledge, the people; a dashed line where it stops. */
  .kw {
    display: grid;
    grid-template-columns: auto minmax(40px, 1fr) auto minmax(40px, 1fr) auto;
    align-items: center;
    gap: 8px;
  }
  .n {
    display: grid;
    justify-items: center;
    gap: 2px;
    text-align: center;
    font-size: var(--t-sm);
    min-width: 0;
  }
  .n .mt {
    width: 32px;
    height: 32px;
  }
  .n small,
  .l small {
    color: var(--mute);
    font-size: var(--t-cap);
    line-height: 1.3;
  }
  .hub {
    padding: 8px 12px;
    border-radius: var(--r-md);
    background: var(--surface);
  }
  .off .n:not(:first-child) {
    opacity: 0.5;
  }
  .l {
    position: relative;
    display: grid;
    place-items: center;
    height: 36px;
    text-align: center;
  }
  .l::before {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: 50%;
    border-top: 1.5px solid var(--viz);
  }
  .l.cut::before {
    border-top: 1.5px dashed var(--warn);
  }
  .off .l.cut::before {
    border-top-color: var(--line);
  }
  .l small {
    position: relative;
    padding: 0 6px;
    background: var(--bg-page);
    transform: translateY(-12px);
  }
  @container sheet (max-width: 520px) {
    .kw {
      grid-template-columns: minmax(0, 1fr);
    }
    .l {
      height: 28px;
    }
    .l::before {
      left: 50%;
      right: auto;
      top: 0;
      bottom: 0;
      border-top: 0;
      border-left: 1.5px solid var(--viz);
    }
    .l.cut::before,
    .off .l.cut::before {
      border-top: 0;
      border-left: 1.5px dashed var(--warn);
    }
    .off .l.cut::before {
      border-left-color: var(--line);
    }
    .l small {
      transform: translateX(60px);
    }
  }
  /* How much is read so far. */
  .track {
    display: block;
    height: 6px;
    margin: 0 0 12px 44px;
    border-radius: 3px;
    background: var(--surface);
    overflow: hidden;
  }
  .track span {
    display: block;
    height: 100%;
    border-radius: 3px;
    background: var(--ok);
  }
  .ax-acts .ax-note {
    margin: 0;
  }
  .ax-card > .ax-note {
    margin: 0;
  }
</style>
