<script lang="ts">
  // A person's own apps (E-500): what waits for their answer first, as one
  // question, then their rooms, one app in each: its walls, the lines it has
  // through them, and the rooms still free. This page is where they decide,
  // signed in themselves: the office and their assistant start an own app
  // for them and send them here, as neither may say what it reaches or take
  // its data.
  import { tick } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { newest, STALE } from "@cell/ui/newest";
  import { upToDate } from "../../lib/visit.svelte";
  import { appStatus } from "../../lib/phase";
  import { plural } from "../../lib/text";
  import { plain } from "../../lib/prose";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Prose from "../../lib/ui/Prose.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import { say } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Asks from "../deploy/Asks.svelte";
  import Creds from "../deploy/Creds.svelte";
  import Todo from "../deploy/Todo.svelte";
  import { titled } from "../deploy/words";
  import type { PageProps } from "../page";
  import Fence from "../../ds/page/Fence.svelte";

  type View = components["schemas"]["MyOwnApps"];
  type OwnApp = View["apps"][number];
  type Start = components["schemas"]["OwnStart"];

  let {}: PageProps = $props();
  let view = $state<View | null>(null);
  let failed = $state<unknown>(null);
  // A failed action keeps its error past the next read, and "Try again"
  // repeats that action, not the read.
  let actFailed = $state<unknown>(null);
  let retry = $state<(() => Promise<void>) | null>(null);
  let busy = $state(false);
  // The app whose removal waits for a second click, the ones going, and
  // the starts just answered.
  let removing = $state("");
  let gone = $state<string[]>([]);
  let answered = $state<string[]>([]);

  const guard = newest();
  async function load(from = api) {
    try {
      const v = await guard(from.GET("/v0/me/own-apps"));
      if (v === STALE) return;
      view = must(v);
      // An answered start leaves the list once the platform took the answer;
      // one that asks again later shows again.
      answered = answered.filter((d) => view!.waiting.some((w) => w.deploy === d));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  upToDate(load, { every: 10000 });

  async function act(f: () => Promise<void>): Promise<boolean> {
    busy = true;
    actFailed = null;
    try {
      await f();
      await load();
      return true;
    } catch (e) {
      actFailed = e;
      retry = f;
      return false;
    } finally {
      busy = false;
    }
  }
  // One question at a time: the next shows once this one is answered.
  const ask = $derived(view?.waiting.find((w) => !answered.includes(w.deploy)));
  const decide = (deploy: string, allow: string[], refuse: string[]) =>
    act(async () => {
      must(await api.POST("/v0/deploys/{name}/allow", { params: { path: { name: deploy } }, body: { allow, refuse } }));
      answered = [...answered, deploy];
    });
  const remove = (a: OwnApp) =>
    act(async () => {
      must(await api.DELETE("/v0/apps/{name}", { params: { path: { name: a.name }, query: { deleteData: true, reason: "removed by its owner on Your own apps" } } }));
      gone = [...gone, a.name];
      removing = "";
      say(`${a.title} is gone, and its data too.`);
      // The button they pressed went with it.
      await tick();
      running?.focus({ preventScroll: true });
    });
  let running = $state<HTMLElement>();
  const at = (deploy: string) => ({ params: { path: { name: deploy } } });
  const cancel = (st: Start) => act(async () => void must(await api.POST("/v0/deploys/{name}/cancel", at(st.deploy))));
  const again = (st: Start) => act(async () => void must(await api.POST("/v0/deploys/{name}/again", { ...at(st.deploy), body: {} })));
  // Values only the person knows: sent once, never shown again.
  const enter = (st: Start, values: Record<string, string>) => act(async () => void must(await api.PUT("/v0/deploys/{name}/credentials", { ...at(st.deploy), body: { values } })));
  // What goes through a wall, as its picture: the API says each in a sentence.
  const REACH: [RegExp, IconName, string][] = [[/\bAI\b|models/i, "spark", "AI models"], [/mail/i, "mail", "Mail"], [/network|\blan\b/i, "lan", "Your network"], [/\bport\b/i, "net", "Other servers"], [/./, "globe", "Internet"]];
  const way = (says: string) => REACH.find(([re]) => re.test(says)) ?? REACH.at(-1)!;
  const tile = (name: string) => mark(logoKeys({ name }));
  const values = $derived(view?.starting.filter((s) => s.credentials?.length) ?? []);
  const coming = $derived(view?.starting.filter((s) => !s.credentials?.length) ?? []);
  const waits = $derived((ask ? 1 : 0) + values.length);
  const free = $derived(view ? Math.max(0, view.perPerson - view.apps.length - view.starting.length - view.waiting.length) : 0);
  const head = $derived.by(() => {
    if (!view) return "";
    if (waits) return waits === 1 ? "One thing waits for you." : `${waits} things wait for you.`;
    if (view.failed.length) return view.failed.length === 1 ? `${titled(view.failed[0]!.app)} did not start.` : `${view.failed.length} apps did not start.`;
    if (view.starting.length) return view.starting.length === 1 ? `${titled(view.starting[0]!.app)} is on its way.` : `${view.starting.length} apps are on their way.`;
    if (view.apps.length) return view.apps.length === 1 ? `${view.apps[0]!.title} runs for you.` : `${plural(view.apps.length, "app")} run for you.`;
    return "Nothing runs for you yet.";
  });
</script>

{#if !view && failed}
  <Unread what="your own apps" error={failed} onretry={() => load()} />
{:else if !view}
  <Waiting title="Looking at your own apps" />
{:else}
  <Head title={head} />

  <div class="dwrap dtop stack">
    {#if failed}<Failure error={failed} doing="loading your own apps again" onretry={() => load()} />{/if}
    {#if actFailed}<Failure error={actFailed} doing="that step" onretry={retry && !busy ? () => void act(retry!) : undefined} />{/if}
    {#if ask}
      {#key ask.deploy}<Asks asks={ask.asks} title={titled(ask.app)} {busy} later="" ondecide={(allow, refuse) => decide(ask.deploy, allow, refuse)} />{/key}
    {/if}
    {#each values as st (st.deploy)}
      <Creds keys={st.credentials!} question="{titled(st.app)} needs {st.credentials!.length === 1 ? 'a value' : 'values'} only you know" {busy} when={ago(st.at)} onenter={(v) => enter(st, v)} oncancel={() => void cancel(st)} />
    {/each}
    {#each view.failed as f (f.deploy)}
      <Todo bad when={ago(f.at)} mood="sorry" question="{titled(f.app)} did not start.">
        <p class="why"><Prose inline text={f.summary || "The start failed."} /></p>
        {#snippet buttons()}
          {#if f.again}<button class="b p" disabled={busy} onclick={() => again(f)}>Start it again</button>
          {:else}<span class="note">Start it again the way you started it, with its files.</span>{/if}
        {/snippet}
      </Todo>
    {/each}

    <section class="dsec" aria-label="Running for you"><Fence>
      <div class="ch"><span class="ct"><Icon name="user" /><h2 tabindex="-1" bind:this={running}>Running for you</h2></span><a class="lk" href="/guide/personal-apps">In the guide ›</a></div>
      <ul class="rooms">
        {#each view.apps as a, i (a.name)}
          {@const going = gone.includes(a.name)}
          {@const down = a.phase === "NeedsAttention"}
          <li class:going class:down style:--i={i}>
            {#if removing === a.name && !going}
              <div class="sure" role="group" aria-label={a.title}>
                <AppIcon title={a.title} mark={tile(a.name)} size={44} />
                <b>Its data goes too.</b><small>Own apps have no backup.</small>
                <button class="b warn" disabled={busy} onclick={() => remove(a)}>Remove with its data</button>
                <button class="b" disabled={busy} onclick={() => (removing = "")}>Keep it</button>
              </div>
            {:else}
              <div class="room">
                <AppIcon title={a.title} mark={tile(a.name)} state={down ? "need" : ""} size={72} />
                <span class="out" role="img" aria-label={a.reaches.join("; ") || "Reaches nothing past its walls"}>{#each a.reaches as r}<i title={r}><Icon name={way(r)[1]} size={15} /></i>{/each}</span>
              </div>
              <b>{a.title}</b>
              <small class:bad={down}>{going ? "Goes within a minute" : down ? "Does not run" : a.phase === "Ready" ? a.reaches.map((r) => way(r)[2]).join(", ") || `since ${ago(a.since)}` : appStatus(a.phase as components["schemas"]["App"]["phase"]).label}</small>
              {#if !going}
                <span class="act" role="group" aria-label={a.title}>
                  {#if a.url && a.phase === "Ready"}<a class="b p" href={a.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" size={13} /></a>{/if}
                  <button class="b" onclick={() => (removing = a.name)}>Remove</button>
                </span>
              {/if}
            {/if}
          </li>
        {/each}
        {#each coming as st (st.deploy)}
          {@const stuck = st.held || !!st.question}
          <li class="new" class:stuck>
            <div class="room"><AppIcon title={titled(st.app)} mark={tile(st.app)} state={stuck ? "need" : "upd"} size={72} /></div>
            <b>{titled(st.app)}</b>
            <small title={plain(st.question || st.summary || "")}>{stuck ? "An admin looks at it" : "On its way"}</small>
            <span class="act"><button class="b" disabled={busy} onclick={() => cancel(st)}>Cancel start</button></span>
          </li>
        {/each}
        {#if view.may}
          {#each { length: free } as _, i (i)}
            <li class="free">
              {#if i === 0}<a class="room" href="/assistant" aria-label="Ask your assistant for a new app"><Icon name="plus" size={26} /></a><b>Want another?</b><small>Ask your assistant</small>{:else}<div class="room"></div>{/if}
            </li>
          {/each}
        {/if}
      </ul>
      {#if !view.may && view.why}<p class="why">{view.why}</p>{/if}
    </Fence></section>
  </div>
{/if}

<style>
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s3);
    /* Room under the last card for the agent in the corner. */
    padding-bottom: calc(var(--s8) + 72px);
  }
  .why {
    margin: 0;
    max-width: 68ch;
    font-size: var(--t-sm);
    line-height: 1.45;
    overflow-wrap: anywhere;
  }
  .rooms {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(156px, 1fr));
    gap: var(--s5) var(--s4);
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  .rooms li {
    display: grid;
    align-content: start;
    justify-items: center;
    gap: 2px;
    min-width: 0;
    text-align: center;
  }
  /* Its walls: closed but for the lines the person allowed. */
  .room {
    position: relative;
    display: grid;
    place-items: center;
    width: 100%;
    height: 136px;
    margin-bottom: 10px;
    border-radius: var(--r-lg);
    border: 2px solid var(--ink);
    background: var(--bg-page);
    color: inherit;
    text-decoration: none;
  }
  .out {
    position: absolute;
    right: -15px;
    top: 50%;
    display: grid;
    gap: 6px;
    translate: 0 -50%;
  }
  .out i {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 4px var(--surface);
  }
  .down .room {
    border-color: var(--bad);
  }
  .going {
    opacity: 0.4;
  }
  .new .room {
    border-color: transparent;
    background:
      linear-gradient(var(--bg-page), var(--bg-page)) padding-box,
      conic-gradient(from var(--ang) in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
  }
  .stuck .room {
    border: 2px dashed var(--bad);
    background: var(--bg-page);
  }
  .free .room {
    border: 2px dashed var(--line);
    background: none;
    color: var(--mute);
  }
  .free a.room:hover {
    border-color: var(--ink);
    color: var(--ink);
  }
  .rooms b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .rooms small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .rooms small.bad {
    color: var(--bad);
    font-weight: 600;
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px;
    margin-top: 10px;
  }
  .act .b {
    height: 32px;
    padding: 0 14px;
    gap: 4px;
  }
  .sure {
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 6px;
    width: 100%;
    min-height: 232px;
    padding: 14px;
    border-radius: var(--r-lg);
    background: color-mix(in oklch, var(--bad) 10%, transparent);
    box-shadow: inset 0 0 0 2px var(--bad);
  }
  .sure .b {
    width: 100%;
    height: 34px;
    padding: 0 10px;
    font-size: var(--t-cap);
  }
  .note {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .b {
    text-decoration: none;
  }
  .b.warn {
    background: var(--bad);
    color: #fff;
    box-shadow: none;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
  @media (prefers-reduced-motion: no-preference) {
    .rooms li {
      animation: pop 0.4s calc(var(--i, 0) * 60ms) var(--ease) backwards;
    }
    .new:not(.stuck) .room {
      animation: ang 2.6s linear infinite;
    }
  }
  @container sec (max-width: 420px) {
    .rooms {
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: var(--s5);
    }
    .room {
      height: 116px;
    }
  }
</style>
