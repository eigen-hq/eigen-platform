<script lang="ts">
  // One change (E-552, E-577): what it turns into what, the steps as a
  // path, why and who, the proof that it held, and taking it back. What
  // waits is decided right here; the exact change is one click deeper.
  import { byWhom, personName } from "../../lib/who";
  import type { Snippet } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { itemPath } from "../../lib/route";
  import { checkLine, checkState, ended, exactly, headline, onFail, open, people, pinOf, reading, rollbackLine, rollingBack, roomOnly, safety, tally, type Change } from "../../lib/change";
  import { logoKeys, mark } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import { oops, sentence, stop, undoable } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import { quoted } from "../backups/backups";
  import { named } from "../start";
  import Decide from "./Decide.svelte";
  import { turn } from "./turn";
  import Turn from "./Turn.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  type S = components["schemas"];
  let {
    change: c,
    changes,
    tasks,
    app,
    title,
    admin,
    busy,
    tried,
    up,
    onundo,
    ondecided,
  }: { change: Change; changes: Change[]; tasks: S["Task"][]; app?: S["App"]; title: (app: string) => string; admin: boolean; busy: boolean; tried?: { error: unknown; again: () => void }; up: Snippet; onundo: () => void; ondecided: () => void } = $props();

  const name = $derived(title(c.app));
  // An install that waits for room can be called off (E-791), and a step that waits its turn (E-1289).
  let letting = $state(false);
  let notLet = $state<unknown>(null);
  async function letGo() {
    letting = true;
    notLet = null;
    try {
      must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } } }));
      ondecided();
    } catch (e) {
      notLet = e;
    } finally {
      letting = false;
    }
  }
  const e = $derived(ended(c));
  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  const mistake = $derived(oops(c, changes, tasks, name));
  const raw = $derived(c.replace ?? c.patch);
  const bad = $derived(c.phase === "Failed" || c.phase === "RolledBack");
  // What an install or update brings along stands with the decision while it waits.
  const turned = $derived.by(() => {
    const t = turn(c, changes, app, full);
    return c.phase === "WaitingForApproval" && (c.action === "install" || c.action === "update") ? { ...t, gets: [] } : t;
  });
  const when = $derived(c.finishedAt ? `${bad ? "ended" : "done"} ${ago(c.finishedAt)}` : c.startedAt ? `started ${ago(c.startedAt)}` : `asked ${ago(c.createdAt)}`);
  const stands = $derived(
    c.phase === "Succeeded" ? "It held" : c.phase === "RolledBack" ? "It did not hold, so it went back" : c.phase === "Failed" ? "It did not get there" : c.phase === "Rejected" ? (c.approval.by === "policy:settled" ? "It is not needed any more" : "It was not wanted") : rollingBack(c) ? "It is going back" : c.phase === "Running" ? "It is on its way" : c.phase === "WaitingForApproval" ? "What a yes does" : c.waitsFor === "no-room" ? "It starts once there is room" : c.after ? "It starts after the step before it" : "It starts in a moment",
  );

  // The proof: what was watched, each figure against its limit.
  const proof = $derived(c.checks.length ? (c.checks.some((k) => k.state) ? tally(c.checks).replace(/^./, (x) => x.toUpperCase()) : c.phase === "Running" ? "I am looking" : "Nothing was measured yet") : "");
  const share = (k: Change["checks"][number], v: number | null) => (k.max && v !== null ? Math.min(100, (100 * v) / k.max) : null);

  const canUndo = $derived(admin && undoable(c));
  const undoSays = $derived(
    c.action === "install" && c.phase !== "Rejected"
      ? "You can remove it again"
      : c.phase === "RolledBack"
      ? "It went back by itself"
      : undoable(c)
        ? admin
          ? "One press takes it back"
          : "An admin can take it back"
        : c.phase === "Succeeded" && roomOnly(c)
          ? "The room stays"
        : c.phase === "Succeeded" || c.phase === "Failed"
          ? "Nothing to take back"
          : c.phase === "Rejected"
            ? "Nothing changed"
            : rollbackLine(c)
              ? "It goes back by itself if it fails"
              : "It leaves nothing to take back",
  );
  // What going back costs, short where it is decided; the whole rule one click deeper.
  const rule = $derived(open(c) ? [rollbackLine(c), onFail(c)].filter(Boolean).join(". ") : "");
  const undoCap = $derived(
    undoable(c) ? "" : c.phase === "Succeeded" && roomOnly(c) ? "A volume never gets smaller again. It does no harm: the app works as before." : rule && c.rollback && c.rollback.kind !== "none" ? (c.rollback.kind !== "restore" ? "Nothing written is lost." : "What people write until then is lost.") : open(c) || c.phase === "Succeeded" ? `${safety(c)}.` : "",
  );
  // The way back as a picture: open to take, taken, or taken by itself if it fails.
  const way = $derived(c.action === "install" ? "" : undoable(c) ? "open" : c.phase === "RolledBack" ? "taken" : open(c) && rollbackLine(c) ? "self" : "");
</script>

<Head title={named(c, name)} sub="{people(c).replace(/^./, (x) => x.toUpperCase())}, {stop(ago(c.createdAt))}" dot={e.tone === "bad" ? "bad" : e.tone === "wait" ? "warn" : ""} acting={c.phase === "Running"}>{@render up()}</Head>

{#if mistake}
  <div class="dwrap dtop">
    <div class="dsec oops">
      <Mascot mood="sorry" size={40} />
      <div><b>{mistake.says}.</b><span>{mistake.note}</span>{#if mistake.follow}<a class="lk" href="/changes/{encodeURIComponent(mistake.follow.name)}">See what I proposed ›</a>{/if}</div>
    </div>
  </div>
{/if}
{#if c.phase === "WaitingForApproval"}
  <Need title={c.mayDecide ? "Waits for you" : "Waits for an admin"}>
    {#key c.name}<Decide change={c} title={name} {admin} {ondecided} />{/key}
  </Need>
{/if}

{#if c.after && c.phase === "Pending"}
  <Need title="Waits its turn">
    <div class="prow"><span class="mt neu"><Icon name="clock" /></span><span class="nm">It starts right after the step before it<small>If that one does not work, this one does not start either.</small></span></div>
    <div class="pact"><a class="b p" href={itemPath("/changes", c.after)}>See the step before</a>{#if admin}<button type="button" class="b" disabled={letting} onclick={letGo}>Do not do it</button>{/if}</div>
    {#if notLet}<Failure error={notLet} doing="calling off a change of {name}" onretry={letGo} />{/if}
  </Need>
{/if}
{#if c.waitsFor === "no-room" && c.phase === "Pending"}
  <Need title="Waits for room">
    <div class="prow"><span class="mt neu"><Icon name="server" /></span><span class="nm">{name} installs by itself once there is room<small>{(c.message ?? "").replace(/^Waits for room\. /, "").replace(/ It starts by itself.*$/, "")} More room comes with one more machine, or when you pause an app nobody needs right now.</small></span></div>
    {#if admin}
      <div class="pact"><a class="b p" href="/machines">See what makes room</a><button type="button" class="b" disabled={letting} onclick={letGo}>Do not install it</button></div>
    {/if}
    {#if notLet}<Failure error={notLet} doing="calling off the install of {name}" onretry={letGo} />{/if}
  </Need>
{/if}

<div class="dgrid top">
  <section class="dsec wide"><Fence>
    <div class="ch"><span class="ct"><Icon name="log" /><h2>{open(c) ? "What changes" : "What changed"}</h2></span><span class="pc">{when}</span></div>
    <div class="ds-b"><b>{stands}</b>{#if open(c)}<span>{safety(c)}.</span>{/if}</div>
    <Turn change={c} turn={turned} title={name} {app} />
    {#if bad && c.message}
      {#if !mistake}<p class="why">{sentence(c.message)}</p>{/if}
      <Failure error={quoted(`${named(c, name)}: this change did not work out.`, c.message)} doing="the {c.action} of {name}, change {c.name}" />
    {/if}
  </Fence></section>

  <AskBand title="Questions about this change?" placeholder="What do you want to know?" about={named(c, name)} suggest={["Why did this change run?", roomOnly(c) ? "How long will the room last now?" : "What happens if I take it back?"]} />

  <Section icon="info" title="Why" statement={c.phase === "WaitingForApproval" ? "How it came about" : c.reason ? sentence(c.reason).replace(/^./, (x) => x.toUpperCase()) : "No reason given"} caption={c.approval.reason ? `${c.approval.by === "policy:settled" ? "The problem is gone" : "Declined because"}: ${c.approval.reason}` : c.message && !mistake && !bad ? sentence(c.message) : ""}>
    {#if c.askedFor}<blockquote>{c.askedFor}<small>{c.requester.kind === "Human" ? `What ${personName(c.requester.name)} wrote to an agent` : `What a person wrote to ${byWhom(c.requester.name, c.requester.kind)}`}</small></blockquote>{/if}
    {#if c.task && admin}<p class="small"><a class="lk" href="/agents/{encodeURIComponent(c.task)}">How the agent got there ›</a></p>{/if}
    <Tech
      cells={[
        ["State", e.label],
        ["Risk", `${c.risk} risk`],
        ["Asked", full(c.createdAt)],
        ...(c.finishedAt ? [["Ended", full(c.finishedAt)] as [string, string]] : []),
        ...(c.backup ? [["Backup before", c.backup === "none" ? "none was made" : c.backup] as [string, string]] : []),
        ...(c.restore ? [["Restore", c.restore] as [string, string]] : []),
        ...(c.action === "restore" ? [["Brings back", c.restores || "the newest backup"] as [string, string]] : []),
        ...(c.path ? [["File", c.path] as [string, string]] : []),
        ...(pinOf(c) ? [["Image", pinOf(c)] as [string, string]] : []),
        ...(exactly(c) ? [["Exactly", exactly(c)] as [string, string]] : []),
        ["Reference", c.name],
      ]}
    />
    {#if raw && Object.keys(raw).length}<details class="raw"><summary>Show the exact change</summary><pre>{JSON.stringify(raw, null, 2)}</pre></details>{/if}
    {#if c.output}<details class="raw"><summary>Show what the command printed</summary><pre>{c.output}</pre></details>{/if}
  </Section>

  <Section icon="undo" title="If it goes wrong" statement={undoSays} caption={undoCap}>
    {#if way}
      <div class="wy {way}" role="img" aria-label="{undoSays}{way === 'open' ? ', with a backup first' : ''}">
        <span class="wb"><AppIcon title={name} mark={app ? mark(logoKeys(app)) : undefined} size={32} /><small>before</small></span>
        {#snippet line()}<Thread state={way === "taken" ? "works" : "rest"} back dashed={way === "self"} />{/snippet}
        <span class="wl">{@render line()}<i><Icon name="undo" size={14} /></i>{@render line()}<small>{way === "open" ? "backed up first" : "by itself"}</small></span>
        <span class="wb"><AppIcon title={name} mark={app ? mark(logoKeys(app)) : undefined} size={32} /><small>{open(c) ? "with it" : "now"}</small></span>
      </div>
    {/if}
    {#if canUndo}
      <div class="pact"><button class="b p" disabled={busy} onclick={onundo}><Icon name="undo" size={14} />Undo this change</button></div>
    {/if}
    {#if tried}<Failure error={tried.error} onretry={tried.again} />{/if}
    {#if rule}<details class="raw"><summary>How it goes back</summary><p>{rule}.</p></details>{/if}
  </Section>

  {#if c.checks.length}
    <Section wide icon="check" title="The proof" statement={proof}>
      <ul class="pf">
        {#each c.checks as k, i (i)}
          {@const s = checkState(c, k)}
          {@const seen = share(k, k.observed)}
          {@const was = share(k, k.before)}
          <li>
            <span class="pl"><b>{checkLine(k)}</b><span class="st {s.tone}">{s.label}</span></span>
            {#if k.max}<Bar pct={seen ?? 0} bad={s.tone === "bad"} mark={was ?? undefined} label="{checkLine(k)}: {reading(k) || s.label}" />{/if}
            {#if reading(k) || k.message}<small>{[reading(k), k.message].filter(Boolean).join(" · ")}</small>{/if}
          </li>
        {/each}
      </ul>
    </Section>
  {/if}
</div>

<style>
  .top {
    margin-top: var(--s8);
  }
  .pc {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .why {
    margin: var(--s4) 0 var(--s2);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .oops {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    gap: var(--s4);
    align-items: start;
  }
  .oops b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.3;
  }
  .oops span {
    display: block;
    margin-top: 4px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .oops .lk {
    display: inline-block;
    margin-top: var(--s2);
    font-size: var(--t-sm);
  }
  blockquote {
    margin: var(--s3) 0;
    padding: var(--s3) var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    overflow-wrap: anywhere;
  }
  blockquote small {
    display: block;
    margin-top: 4px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .pact .b {
    gap: 6px;
  }
  .raw {
    margin-top: var(--s3);
    font-size: var(--t-sm);
  }
  .raw p {
    margin: var(--s2) 0 0;
    color: var(--t2);
    line-height: 1.45;
  }
  /* The way back: from how it is to how it was. */
  .wy {
    display: grid;
    grid-template-columns: auto minmax(60px, 1fr) auto;
    align-items: center;
    margin: var(--s4) 0;
    max-width: 360px;
  }
  .wb {
    display: grid;
    justify-items: center;
    gap: 6px;
    min-width: 72px;
    padding: 14px 10px 10px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .wy small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .taken .wb:first-child,
  .open .wb:last-child {
    box-shadow:
      inset 0 0 0 1px color-mix(in oklch, var(--ink) 35%, transparent),
      0 0 18px color-mix(in oklch, var(--ink) 9%, transparent);
  }
  .taken .wb:last-child {
    opacity: 0.5;
  }
  .wl {
    position: relative;
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 0 6px;
  }
  .wl i {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    flex: none;
    border-radius: 50%;
    background: var(--bg-page);
  }
  .wl small {
    position: absolute;
    top: calc(50% + 18px);
    left: 50%;
    translate: -50% 0;
    white-space: nowrap;
  }
  .raw summary {
    cursor: pointer;
    color: var(--link);
  }
  .raw pre {
    margin: var(--s2) 0 0;
    padding: var(--s3);
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    overflow: auto;
    max-height: 360px;
  }
  .pf {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
    gap: var(--s4) var(--s6);
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  .pf li {
    display: grid;
    gap: 8px;
    align-content: start;
  }
  .pl {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-size: var(--t-sm);
  }
  .pl b {
    font-weight: 600;
  }
  .pf small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .st {
    font-size: var(--t-cap);
    font-weight: 500;
    white-space: nowrap;
    color: var(--mute);
  }
  .st.ok {
    color: var(--ok);
  }
  .st.wait {
    color: var(--warn-ink);
  }
  .st.bad {
    color: var(--bad);
  }
</style>
