<script lang="ts">
  // A person's own apps (E-500): what waits for their answer first, then
  // each app with its address, what it reaches past its walls and a way to
  // remove it. This page is where they decide, signed in themselves: the
  // office and their assistant start an own app for them and send them
  // here, as neither may say what it reaches or take its data.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { newest, STALE } from "../lib/newest";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Failure from "../lib/ui/Failure.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import DeployAsks from "./DeployAsks.svelte";

  type View = components["schemas"]["MyOwnApps"];
  type OwnApp = View["apps"][number];
  type Start = components["schemas"]["OwnStart"];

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
    st.credentials?.length
      ? { now: `Waits for ${st.credentials.length === 1 ? "a value" : "values"} only you know.`, next: "Enter them here: the cell keeps them, and nobody sees them again, not even you." }
      : st.held
        ? { now: st.summary, next: "An admin decides what happens with it and tells you. You can cancel it." }
        : st.question
          ? { now: st.question, next: "An admin answers this on its deploy page. You can cancel it." }
          : { now: st.summary || "Starting.", next: "It shows under Running for you once it runs, within a few minutes." };
  const runs = (a: OwnApp) => (a.phase === "Ready" ? "runs" : a.phase === "Failed" ? "does not run" : a.phase ? a.phase.toLowerCase() : "starting");
</script>

<header class="page-head">
  <div>
    <h1>Your own apps</h1>
    <p>Tools you started for yourself, such as through your assistant. Each runs in a sandbox of its own, opens only for you, and reaches nothing past its walls until you allow it here.</p>
  </div>
  <a class="guide" href="/guide/personal-apps"><Icon name="book" size={15} />In the guide</a>
</header>

{#if failed}<Failure error={failed} onretry={load} />{/if}
{#if actFailed}<Failure error={actFailed} onretry={retry && !busy ? () => act(retry!) : undefined} />{/if}

{#if view}
  {#if ask}
    {#key ask.deploy}
      <DeployAsks asks={ask.asks} title={ask.app} {busy} later="" ondecide={(allow, refuse) => decide(ask.deploy, allow, refuse)} />
    {/key}
  {/if}
  {#each view.failed as f (f.deploy)}
    <div class="ended">
      <p><strong>{f.app}</strong> did not start, {ago(f.at)}.{#if !f.again} Start it again the way you started it, with its files.{/if}</p>
      <Failure error={f.summary || "The start failed."} doing={`the start of own app ${f.app}`} onretry={f.again && !busy ? () => again(f) : undefined} />
    </div>
  {/each}

  {#if view.starting.length}
    <section class="sec" aria-labelledby="h-way">
      <div class="sec-head"><h2 id="h-way">On their way</h2></div>
      <ul>
        {#each view.starting as st (st.deploy)}
          {@const w = where(st)}
          <li class="way">
            <span class="app">
              {#if st.credentials?.length || st.held || st.question}<span class="wait" aria-hidden="true"><Icon name={st.credentials?.length ? "key" : "clock"} size={16} /></span>{:else}<span class="spinner" aria-hidden="true"></span>{/if}
              <span class="title">
                <strong>{st.app}</strong>
                <small>{w.now}</small>
              </span>
            </span>
            <span class="what">
              {#if st.credentials?.length}
                <form onsubmit={(e) => enter(e, st)}>
                  {#each st.credentials as c (c.name)}
                    <label>
                      <span class="key"><code>{c.name}</code>{#if c.description}<small>{c.description}</small>{/if}</span>
                      <input type="password" autocomplete="off" bind:value={() => values[st.deploy]?.[c.name] ?? "", (v) => (values[st.deploy] = { ...values[st.deploy], [c.name]: v })} />
                    </label>
                  {/each}
                  <div><Button type="submit" size="sm" disabled={busy || !Object.values(values[st.deploy] ?? {}).some(Boolean)}>Save</Button></div>
                </form>
              {/if}
              <small>{w.next}</small>
            </span>
            <span class="do"><Button kind="plain" size="sm" disabled={busy} onclick={() => cancel(st)}>Cancel start</Button></span>
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <section class="sec" aria-labelledby="h-apps">
    <div class="sec-head">
      <h2 id="h-apps">Running for you</h2>
      <span>{view.apps.length} of {view.perPerson}</span>
    </div>
    {#if view.apps.length}
      <ul>
        {#each view.apps as a (a.name)}
          {@const going = gone.includes(a.name)}
          <li class:going>
            <span class="app">
              <Logo app={a} title={a.title} size={32} />
              <span class="title">
                <strong>{a.title}</strong>
                <small><span class="state" class:bad={a.phase === "Failed"}>{going ? "being removed" : runs(a)}</span>, since {ago(a.since)}</small>
              </span>
            </span>
            <span class="reach">
              {#each a.reaches as r (r)}<span class="r"><span class="dot" aria-hidden="true"></span>{r}</span>{:else}<span class="r none">Reaches nothing past its own walls</span>{/each}
            </span>
            <span class="do" class:asking={removing === a.name && !going}>
              {#if going}
                <small>It goes within a minute, with its data.</small>
              {:else if removing === a.name}
                <small class="sure">Its data goes with it: own apps have no backup. Save what you need first.</small>
                <Button kind="warn" size="sm" disabled={busy} onclick={() => remove(a)}>Remove {a.title} and its data</Button>
                <Button kind="plain" size="sm" disabled={busy} onclick={() => (removing = "")}>Keep it</Button>
              {:else}
                {#if a.url && a.phase === "Ready"}<a class="open" href={a.url} target="_blank" rel="noopener noreferrer">Open<Icon name="external" size={13} /></a>{/if}
                <Button kind="plain" size="sm" onclick={() => (removing = a.name)}>Remove</Button>
              {/if}
            </span>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="empty">Nothing yet.</p>
    {/if}
    <p class="start">
      {#if view.may}
        <Icon name="spark" size={14} />Ask your assistant to put a tool on the cell. Questions about what it may reach come here.
      {:else}
        <Icon name="eye" size={14} />{view.why}
      {/if}
    </p>
  </section>
{/if}

<style>
  .page-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 20px;
  }
  .page-head p {
    max-width: 62ch;
  }
  .guide {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex: none;
    margin-top: 10px;
    font-size: 13px;
    color: var(--color-muted);
    text-decoration: none;
  }
  .guide:hover {
    color: var(--color-ink);
  }
  .ended {
    margin-top: 16px;
  }
  .ended p {
    margin: 0;
    color: var(--color-text);
  }
  .ended strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .wait {
    display: grid;
    place-items: center;
    flex: none;
    width: 32px;
    height: 32px;
    color: var(--color-warn-ink);
  }
  .what {
    display: grid;
    gap: 8px;
    min-width: 0;
  }
  form {
    display: grid;
    gap: 8px;
  }
  label {
    display: grid;
    gap: 4px;
    font-size: 13px;
  }
  .key {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 8px;
  }
  input {
    width: 100%;
    max-width: 360px;
  }
  .sec {
    margin-top: 28px;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-card);
    overflow: hidden;
  }
  li {
    display: grid;
    grid-template-columns: minmax(180px, 1fr) minmax(0, 1.6fr) auto;
    align-items: center;
    gap: 16px;
    padding: 14px 20px;
  }
  li + li {
    border-top: 1px solid var(--color-line);
  }
  li.going {
    opacity: 0.55;
  }
  .app {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .title {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .title strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  small {
    font-size: 12px;
    color: var(--color-muted);
  }
  .state.bad {
    color: var(--color-warn-ink);
  }
  .reach {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .r {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .r .dot {
    flex: none;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--color-warn);
    transform: translateY(-1px);
  }
  .r.none {
    color: var(--color-muted);
  }
  .do {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: 8px;
  }
  .do.asking {
    grid-column: 1 / -1;
  }
  .open {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 4px 10px;
    font-size: 13px;
    color: var(--color-ink);
    text-decoration: none;
    border: 1px solid var(--color-line);
    border-radius: 8px;
  }
  .open:hover {
    border-color: var(--color-ink);
  }
  .sure {
    margin-right: 4px;
  }
  .empty {
    margin: 0;
    padding: 18px 20px;
    border: 1px dashed var(--color-line);
    border-radius: var(--radius-card);
    color: var(--color-muted);
  }
  .start {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 14px 0 0;
    font-size: 13px;
    color: var(--color-muted);
  }
  @media (max-width: 720px) {
    li {
      grid-template-columns: 1fr;
      gap: 10px;
    }
    .do {
      justify-content: flex-start;
    }
  }
</style>
