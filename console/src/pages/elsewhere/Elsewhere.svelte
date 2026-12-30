<script lang="ts">
  // One thing to do at another company's site (E-1870), for whoever never did
  // it and wherever it is: what it is for, as the question others ask about
  // it; at which of their companies; the names it goes by there; what to
  // enter, or to bring back; and what the internet sees of it now. It looks
  // by itself, so nobody has to come back and say that it is done.
  import { api, must } from "../../lib/api/client";
  import { forAI, forOther, type Entry, type Step, type StepName } from "../../lib/elsewhere";
  import { LANG } from "../../lib/languages";
  import { upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import At from "../../ds/page/Step.svelte";
  import Copy from "../guide/Copy.svelte";

  let { step, name = "", onstate }: { step: StepName; /** The domain it is about, where it is not the platform's own. */ name?: string; onstate?: (s: Step) => void } = $props();

  let s = $state<Step>();
  let failed = $state<unknown>();
  const page = upToDate(
    async (from = api) => {
      try {
        s = must(await from.GET("/v0/steps-elsewhere/{step}", { params: { path: { step }, query: name ? { name } : {} } }));
        failed = undefined;
        onstate?.(s);
      } catch (e) {
        // What stands there stays right; the next look may get through.
        if (!s) failed = e;
      }
    },
    // The mail port is tried at a stranger's server, so not as often.
    { every: () => (!s?.state || s.state === "done" ? 0 : step === "mail-port" ? 60_000 : 15_000) },
  );

  const done = $derived(s?.state === "done");
  let shown = $state(false);
  let sheet = $state<"" | "other" | "ai">("");
  const now = $derived(s?.asks?.now ?? []);
  const wide = (e: Entry) => e.fields.some((f) => f.value.length > 60);
</script>

{#if failed}<Failure error={failed} onretry={page.run} />
{:else if s}
  <div class="els">
    <p class="why">{s.why}</p>

    {#if s.asks}
      <div class="talk" class:done>
        <div class="q"><span class="cap2">{s.asks.who}</span><p>{s.asks.question}</p></div>
        {#if !done}<div class="a bad"><span class="cap2">Answer now</span><p>{now.length ? now.join(", ") : "Nobody knows"}</p></div>{/if}
        <div class="a good"><span class="cap2">{done ? "Answer now" : "It should be"}</span><p>{s.asks.should}{#if done}<Icon name="check" size={14} />{/if}</p></div>
      </div>
    {/if}

    {#if done}
      <Notice>{s.says}</Notice>
      {#if !shown}<button type="button" class="lk" onclick={() => (shown = true)}>Show the steps</button>{/if}
    {/if}

    {#if !done || shown}
      <ol class="steps">
        <At n={1} title="Open the right company's site" state="now">
          <p class="tx">{s.where}</p>
          {#if s.keeper}<p class="hint">The name servers belong to <b>{s.keeper}</b>. That is mostly the company, or one it works with.</p>{/if}
        </At>
        <At n={2} title="Look for one of these" state="now">
          <ul class="called">{#each s.called as c}<li>{c}</li>{/each}</ul>
          <p class="tx">{s.look}</p>
        </At>
        {#if s.entries?.length}
          <At n={3} title="Enter this" state="now">
            <div class="ents">
              {#each s.entries as e}
                <section class:set={e.state === "done"}>
                  {#if e.for}<h4>{#if e.state === "done"}<Icon name="check" size={14} />{/if}{e.for}</h4>{/if}
                  {#if e.state !== "done" || s.entries.length === 1}
                    <div class="fs" class:wide={wide(e)}>
                      {#each e.fields as f}
                        <div class="f" class:long={f.value.length > 24}>
                          <Copy box label={f.label} value={f.value} />
                          {#if f.whole}<small>The form does not add the domain by itself? Then <Copy value={f.whole} /></small>{/if}
                        </div>
                      {/each}
                    </div>
                    {#if e.now?.length && !s.asks}<p class="hint">There now: <code>{e.now.join(", ")}</code></p>{/if}
                    {#if e.note}<p class="hint">{e.note}</p>{/if}
                  {/if}
                </section>
              {/each}
            </div>
          </At>
        {:else if s.bring}
          <At n={3} title="Bring this back" state="now">
            <dl class="bring">{#each s.bring as b}<div><dt>{b.label}</dt><dd>{b.like}</dd></div>{/each}</dl>
          </At>
        {/if}
      </ol>
      {#if s.state && !done}
        <div class="look"><Notice kind="wait">{s.says} I keep looking and tell you here.{#if s.takes}{" "}{s.takes}{/if}</Notice></div>
      {/if}

      <div class="help">
        {#if ask.can && ask.brain}<button type="button" class="b" onclick={() => ask.open(`Lead me through this one click at a time: ${s!.title}. Ask me first which company it is.`, s!.title, true)}><Icon name="chat" size={14} />Do it with me</button>{/if}
        <button type="button" class="b" aria-expanded={sheet === "ai"} onclick={() => (sheet = sheet === "ai" ? "" : "ai")}>Ask another AI</button>
        <button type="button" class="b" aria-expanded={sheet === "other"} onclick={() => (sheet = sheet === "other" ? "" : "other")}>Somebody else does this</button>
        {#if s.read}<a class="lk" href={LANG === "de" ? s.read.de : s.read.en} target="_blank" rel="noreferrer">Read more on Wikipedia ›</a>{/if}
      </div>
      {#if sheet}{#key sheet}<Copy box prose label={sheet === "ai" ? "Paste this into any AI" : "Send this on"} value={sheet === "ai" ? forAI(s) : forOther(s)} />{/key}{/if}
    {/if}
  </div>
{:else}<div class="wait" aria-busy="true"></div>{/if}

<style>
  .els {
    display: grid;
    gap: var(--s5);
    container: els / inline-size;
  }
  p {
    margin: 0;
  }
  .why {
    max-width: 62ch;
    color: var(--t2);
    line-height: 1.5;
    text-wrap: pretty;
  }
  .talk {
    display: grid;
    gap: 8px;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .talk > div {
    max-width: 88%;
    min-width: 0;
    padding: 10px 14px;
    border-radius: var(--r-lg);
    overflow-wrap: anywhere;
    animation: rise 0.35s var(--ease) both;
  }
  .talk .q {
    justify-self: start;
    border-bottom-left-radius: 4px;
    background: var(--surface);
  }
  .talk .a {
    justify-self: end;
    border-bottom-right-radius: 4px;
    animation-delay: 0.15s;
  }
  .talk .a + .a {
    animation-delay: 0.3s;
  }
  .talk .cap2 {
    display: block;
    margin-bottom: 2px;
  }
  .talk p {
    font-weight: 500;
  }
  .talk .bad {
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .talk .bad p {
    color: var(--mute);
    font-weight: 400;
    text-decoration: line-through;
    text-decoration-thickness: 1px;
  }
  .talk .good {
    background: var(--ink);
    color: var(--bg-page);
  }
  .talk .good .cap2 {
    color: inherit;
    opacity: 0.72;
  }
  .talk .good p :global(svg) {
    margin-left: 6px;
    vertical-align: -2px;
  }
  .steps {
    margin: 0;
    padding: 0;
  }
  .tx {
    max-width: 62ch;
    font-size: var(--t-sm);
    line-height: 1.5;
    color: var(--t2);
    text-wrap: pretty;
  }
  .hint {
    margin-top: 8px;
    font-size: var(--t-sm);
    line-height: 1.5;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .hint b {
    color: var(--ink);
    font-weight: 600;
  }
  .called {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0 0 var(--s3);
    padding: 0;
    list-style: none;
  }
  .called li {
    padding: 4px 12px;
    border-radius: var(--r-pill);
    background: var(--tint2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .ents {
    display: grid;
    gap: var(--s5);
  }
  h4 {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0 0 8px;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .set h4 {
    margin: 0;
    color: var(--mute);
    font-weight: 500;
  }
  .set h4 :global(svg) {
    color: var(--ok);
  }
  .fs {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .long {
    grid-column: 1 / -1;
  }
  .f small {
    display: block;
    margin: 6px 4px 0;
    font-size: var(--t-cap);
    line-height: 1.6;
    color: var(--mute);
  }
  .bring {
    display: grid;
    gap: 8px;
    margin: 0;
    font-size: var(--t-sm);
  }
  .bring div {
    display: grid;
    grid-template-columns: 11em minmax(0, 1fr);
    gap: 2px 12px;
  }
  dt {
    font-weight: 600;
  }
  dd {
    margin: 0;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .look :global(.ntc) {
    margin: 0;
  }
  .help {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .help .lk {
    margin-left: 4px;
    font-size: var(--t-sm);
  }
  .els > .lk {
    justify-self: start;
    font-size: var(--t-sm);
  }
  .wait {
    min-height: 240px;
  }
  @container els (max-width: 420px) {
    .fs,
    .bring div {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .talk > div {
      animation: none;
    }
  }
</style>
