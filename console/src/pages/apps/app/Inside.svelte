<script lang="ts">
  // For technicians: what runs in an app, one click deeper. Each container
  // with its memory and its log, what happened lately, and the facts a
  // technician asks for. What one sets is a row further up (About).
  import { prefs } from "../../../lib/prefs.svelte";
  import { shortDigest } from "../../../lib/change";
  import { imageOf, mb, processor, status, tight } from "../../../lib/container";
  import { plural } from "../../../lib/text";
  import { clock24 } from "../../../lib/time";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Bar from "../../../ds/viz/Bar.svelte";
  import { plain } from "./Events.svelte";
  import type { AppPage } from "./page.svelte";
  import Fence from "../../../ds/page/Fence.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  let open = $state<boolean>();
  const shown = $derived(open ?? prefs.tech);
  // A backup's run or a step before the start that came to its end stays listed for a while, and runs no more.
  const all = $derived((s.pods ?? []).filter((p) => p.phase !== "Succeeded").flatMap((p) => p.containers.filter((c) => !(c.state === "terminated" && c.reason === "Completed")).map((c) => ({ p, c }))));
  const total = $derived(all.reduce((n, { c }) => n + (c.memoryUsed ?? 0), 0));
  const pinned = $derived(s.runs === app.version ? app.digest : undefined);
  const facts = $derived<[string, string][]>([
    ["Name in the cell", app.name],
    ["Version", pinned ? `${s.runs}, image ${shortDigest(pinned)}` : s.imageApp ? `${s.runs}, by its tag` : s.runs],
    ["Readiness", s.ready ? `${s.ready.status === "True" ? "Ready" : "Not ready"}${s.ready.reason ? `, ${s.ready.reason}` : ""}` : "Not checked yet"],
    ["Phase", app.phase || "Starting"],
    ["Namespace", `app-${app.name}`],
    ...(s.week?.limit ? [["Memory limit", `${mb(s.week.limit)}, most used this week ${mb(s.week.peak)}`] as [string, string]] : []),
    ...(s.machines.length ? [["Runs on", s.machines.join(", ")] as [string, string]] : []),
    ...(app.copyOf ? [["Copied from", `${app.copyOf.app}, backup ${app.copyOf.backup}`] as [string, string]] : []),
  ]);
  const line = $derived(!s.admin ? `Version ${s.runs}` : all.length ? [plural(all.length, "container"), ...(total ? [`${mb(total)} of memory`] : [])].join(", ") : s.paused ? "Nothing runs while it is paused" : "Nothing runs right now");
  const EFFECT = { read: "A command that only reads", add: "A command that only adds", change: "A command that changes data", delete: "A command that deletes data" } as const;
</script>

<section class="dsec wide" aria-label="For technicians"><Fence>
  <div class="top">
    <span class="ic"><Icon name="tools" size={18} /></span>
    <span class="w"><b>For technicians</b><small>{line}</small></span>
    <button type="button" class="b" aria-expanded={shown} onclick={() => (open = !shown)}>{shown ? "Hide technical detail" : "Show for technicians"}</button>
  </div>
  {#if shown}
    {#if s.admin && all.length}
      <h3>What runs</h3>
      <div class="cs">
        {#each all as { p, c } (p.name + c.name)}
          {@const st = status(c)}
          {@const hot = tight(c) || st.tone === "warn"}
          <button type="button" class="c" onclick={() => ((s.inspect = { pod: p, c }), s.show("container"))}>
            <span class="ch1"><b>{c.name}</b><span class="stt {st.tone}"><i></i>{plain(st.word)}</span></span>
            <span class="im">{imageOf(c)}</span>
            {#if c.memoryUsed !== undefined && c.memoryLimit}<Bar pct={(c.memoryUsed / c.memoryLimit) * 100} warn={hot} label="{mb(c.memoryUsed)} of the {mb(c.memoryLimit)} of memory it may use" />{/if}
            <span class="nums">
              {#if c.memoryUsed !== undefined}<span><small>Memory</small>{c.memoryLimit ? `${mb(c.memoryUsed)} of ${mb(c.memoryLimit)}` : mb(c.memoryUsed)}</span>{/if}
              {#if c.cpuUsed !== undefined}<span><small>Processor</small>{processor(c.cpuUsed)}</span>{/if}
              <span><small>Restarts</small>{c.restarts}</span>
            </span>
            <span class="lk">Log and command line ›</span>
          </button>
        {/each}
      </div>
    {/if}
    <div class="low" class:both={s.admin && !!s.events.length}>
      <div>
        <h3>Facts</h3>
        <div class="ap-t">{#each facts as [l, v] (l)}<div><span>{l}</span><b>{v}</b></div>{/each}</div>
      </div>
      {#if s.admin && s.events.length}
        <div>
          <h3>What happened last</h3>
          <ol class="ev">{#each s.events.slice(0, 6) as e}<li class:w={e.type === "Warning"}><time datetime={e.last}>{clock24(e.last)}</time><span>{e.message}</span></li>{/each}</ol>
        </div>
      {/if}
    </div>
    {#if app.commandRules.length}
      <h3>What agents do here without asking</h3>
      <div class="rules">
        {#each app.commandRules as r, i (i)}
          <Row icon={r.call ? "globe" : "tools"} title={r.call ? "A call as the person the task is for, backed up first" : EFFECT[r.effect]} note="{r.like}{r.user ? `, as ${r.user}` : ''}{!r.call && (r.effect === 'change' || r.effect === 'delete') ? '. Backed up first' : ''}{r.call ? '. Only <any> may differ; nothing that deletes or leaves the cell' : ''}">
            {#snippet trail()}{#if s.admin}<button class="b" onclick={() => s.takeBack(i + 1)}>Undo</button>{/if}{/snippet}
          </Row>
        {/each}
      </div>
    {/if}
  {/if}
</Fence></section>

<style>
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .ic {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: var(--tint-ink);
    color: var(--t2);
  }
  .w {
    flex: 1 1 200px;
    min-width: 0;
  }
  .w b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
  }
  .w small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  h3 {
    margin: var(--s6) 0 var(--s3);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .cs {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: var(--s3);
  }
  .c {
    display: grid;
    align-content: start;
    gap: 10px;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .c:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .ch1 {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
  }
  .ch1 b {
    font-size: var(--t-body);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .stt {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .stt i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--mute);
  }
  .stt.ok i {
    background: var(--ok);
  }
  .stt.warn i {
    background: var(--warn);
  }
  .im {
    margin-top: -8px;
    font-family: var(--mono, ui-monospace, monospace);
    font-size: var(--t-micro);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .nums {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 24px;
    font-size: var(--t-sm);
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  .nums small {
    display: block;
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  .c .lk {
    font-size: var(--t-sm);
  }
  .low {
    display: grid;
    gap: 0 var(--s5);
  }
  .low > div {
    min-width: 0;
  }
  .low .ap-t {
    margin-top: 0;
  }
  .ev {
    margin: 0;
    padding: var(--s2) var(--s4);
    list-style: none;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  .ev li {
    position: relative;
    display: grid;
    grid-template-columns: 3.2em minmax(0, 1fr);
    gap: 26px;
    padding: 8px 0;
    overflow-wrap: anywhere;
  }
  /* The line through the times, with a dot for each. */
  .ev li::before,
  .ev li::after {
    content: "";
    position: absolute;
    left: calc(3.2em + 9px);
  }
  .ev li::before {
    top: 0;
    bottom: 0;
    border-left: 1.5px solid var(--hl);
    translate: 3.25px 0;
  }
  .ev li:first-child::before {
    top: 16px;
  }
  .ev li:last-child::before {
    bottom: calc(100% - 16px);
  }
  .ev li::after {
    top: 14px;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--mute);
  }
  .ev .w::after {
    background: var(--warn);
  }
  .ev time {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .rules {
    padding: var(--s2) var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  @container sec (min-width: 860px) {
    .both {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
