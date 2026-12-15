<script lang="ts">
  // A person's own apps (E-500): what waits for their answer first, as
  // to-dos, then each app with what it reaches past its walls and a way to
  // remove it. This page is where they decide, signed in themselves: the
  // office and their assistant start an own app for them and send them
  // here, as neither may say what it reaches or take its data.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { newest, STALE } from "../../lib/newest";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Asks from "../deploy/Asks.svelte";
  import Todo from "../deploy/Todo.svelte";
  import type { PageProps } from "../page";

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
  async function load() {
    try {
      const v = await guard(api.GET("/v0/me/own-apps"));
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
  $effect(() => {
    load();
    const t = setInterval(load, 10000);
    return () => clearInterval(t);
  });

  async function act(f: () => Promise<void>) {
    busy = true;
    actFailed = null;
    try {
      await f();
      await load();
    } catch (e) {
      actFailed = e;
      retry = f;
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
    });
  const at = (deploy: string) => ({ params: { path: { name: deploy } } });
  const cancel = (st: Start) => act(async () => void must(await api.POST("/v0/deploys/{name}/cancel", at(st.deploy))));
  const again = (st: Start) => act(async () => void must(await api.POST("/v0/deploys/{name}/again", { ...at(st.deploy), body: {} })));
  // Values only the person knows: sent once, never shown again.
  let values = $state<Record<string, Record<string, string>>>({});
  const enter = (e: SubmitEvent, st: Start) => {
    e.preventDefault();
    const sent = Object.fromEntries(Object.entries(values[st.deploy] ?? {}).filter(([, v]) => v));
    if (!Object.keys(sent).length) return;
    act(async () => {
      must(await api.PUT("/v0/deploys/{name}/credentials", { ...at(st.deploy), body: { values: sent } }));
      values[st.deploy] = {};
    });
  };
  // Where a start stands, in the person's words, and who acts next.
  const where = (st: Start) =>
    st.held
      ? { now: st.summary, next: "An admin decides what happens with it and tells you. You can cancel it." }
      : st.question
        ? { now: st.question, next: "An admin answers this on its deploy page. You can cancel it." }
        : { now: st.summary || "Starting.", next: "It shows under Running for you once it runs, within a few minutes." };
  const runs = (a: OwnApp) => (a.phase === "Ready" ? "Runs" : a.phase === "Failed" ? "Does not run" : a.phase ? a.phase : "Starting");
  const tile = (a: OwnApp) => mark(logoKeys({ name: a.name }));
  const waits = $derived(view ? (ask ? 1 : 0) + view.starting.filter((s) => s.credentials?.length).length : 0);
  const head = $derived.by(() => {
    if (!view) return null;
    if (waits) return { title: waits === 1 ? "One thing waits for you." : `${waits} things wait for you.`, sub: "Your own apps run only once you answer.", dot: "bad" as const };
    if (view.failed.length) return { title: view.failed.length === 1 ? `${view.failed[0]!.app} did not start.` : `${view.failed.length} apps did not start.`, sub: "Below is why, and how to start again.", dot: "bad" as const };
    if (view.starting.length) return { title: view.starting.length === 1 ? `${view.starting[0]!.app} is on its way.` : `${view.starting.length} apps are on their way.`, sub: "I set them up in a sandbox of their own, only for you.", acting: true };
    if (view.apps.length) return { title: view.apps.length === 1 ? `${view.apps[0]!.title} runs for you.` : `${plural(view.apps.length, "app")} run for you.`, sub: "Each in a sandbox of its own, open only for you.", dot: "" as const };
    return { title: "Nothing runs for you yet.", sub: "Tools you start for yourself, such as through your assistant, show here.", dot: "" as const };
  });
</script>

{#if !view && failed}
  <Head title="Your own apps did not open." />
  <div class="dwrap dtop"><Failure error={failed} doing="reading your own apps" onretry={load} /></div>
{:else if !view || !head}
  <Head title="Looking at your own apps …" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={head.dot} about="my own apps" />

  {#if failed || actFailed || ask || view.failed.length || view.starting.some((s) => s.credentials?.length)}
    <div class="dwrap dtop stack">
      {#if failed}<Failure error={failed} doing="reading your own apps again" onretry={load} />{/if}
      {#if actFailed}<Failure error={actFailed} doing="that step" onretry={retry && !busy ? () => act(retry!) : undefined} />{/if}
      {#if ask}
        {#key ask.deploy}<Asks asks={ask.asks} title={ask.app} {busy} later="" ondecide={(allow, refuse) => decide(ask.deploy, allow, refuse)} />{/key}
      {/if}
      {#each view.starting.filter((s) => s.credentials?.length) as st (st.deploy)}
        <Todo when={ago(st.at)} icon="key" question="{st.app} needs {st.credentials!.length === 1 ? 'a value' : 'values'} only you know" sub={st.credentials!.length === 1 ? "The cell keeps it, and nobody sees it again, not even you." : "The cell keeps them, and nobody sees them again, not even you."}>
          <form id="cr-{st.deploy}" class="creds" onsubmit={(e) => enter(e, st)}>
            {#each st.credentials! as c (c.name)}
              <label class="cr">
                <span class="cn"><b>{c.description || c.name}</b>{#if c.description}<small>{c.name}</small>{/if}</span>
                <input type="password" autocomplete="off" aria-label={c.name} bind:value={() => values[st.deploy]?.[c.name] ?? "", (v) => (values[st.deploy] = { ...values[st.deploy], [c.name]: v })} />
              </label>
            {/each}
          </form>
          {#snippet buttons()}
            <button class="b p" type="submit" form="cr-{st.deploy}" disabled={busy || !Object.values(values[st.deploy] ?? {}).some(Boolean)}>Save</button>
            <button class="b" disabled={busy} onclick={() => cancel(st)}>Cancel start</button>
          {/snippet}
        </Todo>
      {/each}
      {#each view.failed as f (f.deploy)}
        <Todo bad label="It did not start" when={ago(f.at)} mood="sorry" question="{f.app} did not start." sub={f.summary || "The start failed."}>
          {#snippet buttons()}
            {#if f.again}<button class="b p" disabled={busy} onclick={() => again(f)}>Start it again</button>
            {:else}<span class="note">Start it again the way you started it, with its files.</span>{/if}
          {/snippet}
        </Todo>
      {/each}
    </div>
  {/if}

  <div class="dgrid">
    <Section icon="user" title="Running for you" statement="{view.apps.length} of {view.perPerson}" caption="Each runs in a sandbox of its own, opens only for you, and reaches nothing past its walls until you allow it." wide>
      {#snippet link()}<a class="lk" href="/guide/personal-apps">In the guide ›</a>{/snippet}
      {#each view.apps as a (a.name)}
        {@const going = gone.includes(a.name)}
        <Row title={a.title} note="{going ? 'Being removed' : runs(a)} · since {ago(a.since)} · {a.reaches.length ? a.reaches.join(' · ') : 'reaches nothing past its own walls'}" off={going}>
          {#snippet lead()}<AppIcon title={a.title} mark={tile(a)} state={a.phase === "Failed" ? "need" : ""} size={32} />{/snippet}
          {#snippet trail()}
            {#if going}<span class="note">Goes within a minute, with its data</span>
            {:else if removing === a.name}
              <span class="note sure">Its data goes with it: own apps have no backup.</span>
              <button class="b warn" disabled={busy} onclick={() => remove(a)}>Remove with its data</button>
              <button class="b" disabled={busy} onclick={() => (removing = "")}>Keep it</button>
            {:else}
              {#if a.url && a.phase === "Ready"}<a class="b p" href={a.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" /></a>{/if}
              <button class="b" onclick={() => (removing = a.name)}>Remove</button>
            {/if}
          {/snippet}
        </Row>
      {:else}
        <Row icon="apps" title="Nothing yet" note="Ask your assistant to put a tool on the cell for you." />
      {/each}
      {#each view.starting.filter((s) => !s.credentials?.length) as st (st.deploy)}
        {@const w = where(st)}
        <Row title={st.app} note="{w.now} {w.next}">
          {#snippet lead()}<AppIcon title={st.app} mark={mark(logoKeys({ name: st.app }))} state={st.held || st.question ? "need" : "new"} size={32} />{/snippet}
          {#snippet trail()}<button class="b" disabled={busy} onclick={() => cancel(st)}>Cancel start</button>{/snippet}
        </Row>
      {/each}
      <Row icon={view.may ? "spark" : "eye"} title={view.may ? "Want another?" : "No new one for now"} note={view.may ? "Ask your assistant to put a tool on the cell. Questions about what it may reach come here." : (view.why ?? "")} />
    </Section>
  </div>
{/if}

<style>
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s3);
  }
  .creds {
    display: grid;
    gap: 8px;
  }
  .cr {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 8px 12px;
    align-items: center;
  }
  .cn b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .cn small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .cr input {
    width: 100%;
    min-width: 0;
    height: 36px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl);
    font-size: var(--t-sm);
    outline: 0;
  }
  .cr input:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .note {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .note.sure {
    color: var(--bad);
    max-width: 22ch;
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
  @media (max-width: 720px) {
    .cr {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
