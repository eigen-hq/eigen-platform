<script lang="ts">
  // A person's own apps (E-500, E-1828): each in its closed room, with light
  // through the glass only to what it may reach, and the rooms still free;
  // beside them what waits for their answer. This page is where they decide,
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
  import Diorama from "../../ds/viz/Diorama.svelte";
  import { groundOf } from "../../ds/viz/tile";
  import { seen } from "../../ds/viz/view";
  import { say } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Front from "../../ds/page/Front.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Asks from "../deploy/Asks.svelte";
  import Creds from "../deploy/Creds.svelte";
  import { titled } from "../deploy/words";
  import type { PageProps } from "../page";
  import { room } from "./roomplan";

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
      // One started anew that still does not run after a few minutes can be started again.
      anew = anew.filter((x) => Date.now() - x.at < 5 * 60e3 && view!.apps.some((a) => a.name === x.name && a.phase === "NeedsAttention"));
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
  // One question at a time: the others are a row each, and the next shows once this one is answered.
  let picked = $state("");
  const open = $derived(view?.waiting.filter((w) => !answered.includes(w.deploy)) ?? []);
  const ask = $derived(open.find((w) => w.deploy === picked) ?? open[0]);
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
  // One that does not run starts anew; what comes of it shows with the next read.
  let anew = $state<{ name: string; at: number }[]>([]);
  const restart = (a: OwnApp) =>
    act(async () => {
      must(await api.POST("/v0/apps/{name}/restart", { params: { path: { name: a.name } }, body: { reason: "restarted by its owner on Your own apps" } }));
      anew = [...anew, { name: a.name, at: Date.now() }];
    });
  let running = $state<HTMLElement>();
  const at = (deploy: string) => ({ params: { path: { name: deploy } } });
  const cancel = (st: Start) => act(async () => void must(await api.POST("/v0/deploys/{name}/cancel", at(st.deploy))));
  const again = (st: Start) => act(async () => void must(await api.POST("/v0/deploys/{name}/again", { ...at(st.deploy), body: {} })));
  // Values only the person knows: sent once, never shown again.
  const enter = (st: Start, values: Record<string, string>) => act(async () => void must(await api.PUT("/v0/deploys/{name}/credentials", { ...at(st.deploy), body: { values } })));
  // What goes through a wall, as its picture: the API says each in a sentence.
  const REACH: [RegExp, IconName, string][] = [[/\b(AI|KI)\b|model/i, "spark", "AI models"], [/mail/i, "mail", "Mail"], [/network|netzwerk|firmennetz|\blan\b/i, "lan", "Your network"], [/\bport\b/i, "net", "Other servers"], [/./, "globe", "Internet"]];
  const way = (says: string) => REACH.find(([re]) => re.test(says)) ?? REACH.at(-1)!;
  const tile = (name: string) => mark(logoKeys({ name }));
  const values = $derived(view?.starting.filter((s) => s.credentials?.length) ?? []);
  const coming = $derived(view?.starting.filter((s) => !s.credentials?.length) ?? []);
  const asking = $derived([...new Set([...open, ...values].map((x) => x.app))]);
  const waits = $derived(open.length + values.length);
  // As many beside each other as have room to be looked at.
  let wide = $state(0), hot = $state<Record<string, string>>({});
  const GAP = 24;
  const cols = $derived(Math.max(2, Math.min(3, Math.floor((wide + GAP) / (260 + GAP)))));
  const each = $derived((wide - GAP * (cols - 1)) / cols);
  const plan = $derived((reaches: string[]) => room(reaches.map((_, i) => String(i)), each - 20));
  const high = $derived.by(() => ((p) => Math.ceil(seen(p.a, p.b, 11 + p.glass.h).h) + 20)(plan([])));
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

  {#snippet solid(name: string, title: string, reaches: string[], rest: boolean, label: string)}
    {#if wide}
      {@const p = plan(reaches)}
      <Diorama {label} {high} data={{ room: p, tint: groundOf(title, tile(name)), rest }} kind="room" tops={[{ key: "app", size: Math.round(p.app), mark: tile(name), title }, ...reaches.map((r, i) => ({ key: String(i), size: Math.round(p.pad), icon: way(r)[1] }))]} bind:hot={() => hot[name] ?? "", (k) => (hot[name] = k)} lift={6} />
    {/if}
  {/snippet}
  <!-- One that waits stands on its ground, its walls still to come; a free place is a room with nobody in it. -->
  {#snippet other(label: string, name = "")}
    {#if wide}
      {@const p = plan([])}
      <Diorama {label} {high} data={{ room: p, tint: groundOf(titled(name), tile(name)), rest: true, lacks: name ? "walls" : "app" }} kind="room" tops={name ? [{ key: "app", size: Math.round(p.app), mark: tile(name), title: titled(name) }] : []} />
    {/if}
  {/snippet}

  <Front>
    {#snippet side()}{#if view}
      {#if failed}<Failure error={failed} doing="loading your own apps again" onretry={() => load()} />{/if}
      {#if actFailed}<Failure error={actFailed} doing="that step" onretry={retry && !busy ? () => void act(retry!) : undefined} />{/if}
      {#if ask}
        {#key ask.deploy}<Asks asks={ask.asks} title={titled(ask.app)} {busy} later="" ondecide={(allow, refuse) => decide(ask.deploy, allow, refuse)} />{/key}
      {/if}
      {#if open.length > 1}
        <Need title="Also waiting">
          {#each open.filter((w) => w !== ask) as w (w.deploy)}
            <Row title={titled(w.app)} note="Wants to reach out">
              {#snippet lead()}<AppIcon title={titled(w.app)} mark={tile(w.app)} size={32} />{/snippet}
              {#snippet trail()}<button class="b s" disabled={busy} onclick={() => (picked = w.deploy)}>Answer</button>{/snippet}
            </Row>
          {/each}
        </Need>
      {/if}
      {#each values as st (st.deploy)}
        <Creds keys={st.credentials!} question="{titled(st.app)} needs {st.credentials!.length === 1 ? 'a value' : 'values'} only you know" {busy} when={ago(st.at)} onenter={(v) => enter(st, v)} oncancel={() => void cancel(st)} />
      {/each}
      {#if view.failed.length}
        <Need title="Did not start"><div class="rs">
          {#each view.failed as f (f.deploy)}
            <Row title={titled(f.app)} note={plain(f.summary || "The start failed.")}>
              {#snippet lead()}<AppIcon title={titled(f.app)} mark={tile(f.app)} size={32} />{/snippet}
              {#snippet trail()}{#if f.again}<button class="b s" disabled={busy} onclick={() => again(f)}>Start it again</button>{:else}<span class="note">Start it again the way you started it, with its files.</span>{/if}{/snippet}
            </Row>
          {/each}
        </div></Need>
      {/if}
    {/if}{/snippet}
    <Section icon="user" title="Running for you" statement={[view.apps.length > 0 && plural(view.apps.length, "app"), asking.length > 0 && (view.apps.length ? `${asking.length} more waiting` : `${asking.length} waiting`)].filter(Boolean).join(", ") || "Nothing yet"} wide main>
      {#snippet link()}<a class="lk" href="/guide/personal-apps">In the guide ›</a>{/snippet}
      <ul class="rooms" tabindex="-1" bind:this={running} aria-label="Running for you" bind:clientWidth={wide} style:--n={cols} style:--gap="{GAP}px">
        {#each view.apps as a (a.name)}
          {@const going = gone.includes(a.name)}
          {@const down = a.phase === "NeedsAttention"}
          {@const again = anew.some((x) => x.name === a.name)}
          <li class:going>
            {@render solid(a.name, a.title, a.reaches, down || a.phase !== "Ready", `${a.title}: ${a.reaches.join("; ") || "reaches nothing outside"}`)}
            <div class="nm"><b>{a.title}</b>{#if down}{#if again}<small role="status">Starting again</small>{:else}<span class="cflag bad"><i></i>does not run</span>{/if}{:else if a.phase !== "Ready"}<small>{appStatus(a.phase as components["schemas"]["App"]["phase"]).label}</small>{/if}</div>
            <small>{going ? "Goes within a minute" : a.reaches.map((r) => way(r)[2]).join(", ") || "Closed off"}</small>
            {#if removing === a.name && !going}
              <p class="sure"><b>Its data goes too.</b> Own apps have no backup.</p>
              <span class="act" role="group" aria-label={a.title}>
                <button class="b s warn" disabled={busy} onclick={() => remove(a)}>Remove with its data</button>
                <button class="b s" disabled={busy} onclick={() => (removing = "")}>Keep it</button>
              </span>
            {:else if !going}
              <span class="act" role="group" aria-label={a.title}>
                {#if a.url && a.phase === "Ready"}<a class="b s" href={a.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" size={13} /></a>{/if}
                {#if down && !again}<button class="b s" disabled={busy} onclick={() => restart(a)}>Restart</button>{/if}
                <button class="b s" onclick={() => (removing = a.name)}>Remove</button>
              </span>
            {/if}
          </li>
        {/each}
        {#each coming as st (st.deploy)}
          {@const stuck = st.held || !!st.question}
          <li>
            {@render solid(st.app, titled(st.app), [], true, `${titled(st.app)}: ${stuck ? "an admin looks at it" : "on its way"}`)}
            <div class="nm"><b>{titled(st.app)}</b></div>
            <small title={plain(st.question || st.summary || "")}>{stuck ? "An admin looks at it" : "On its way"}</small>
            <span class="act"><button class="b s" disabled={busy} onclick={() => cancel(st)}>Cancel start</button></span>
          </li>
        {/each}
        {#each asking as app (app)}
          <li>
            {@render other(`${titled(app)}: waits for you`, app)}
            <div class="nm"><b>{titled(app)}</b></div>
            <small>Waits for you</small>
          </li>
        {/each}
        {#if view.may && free}
          <li>
            {@render other("A free room")}
            <div class="nm"><b>Want another?</b></div>
            <small>{free === 1 ? "Room for one more" : `Room for ${free} more`}</small>
            <span class="act"><a class="b s" href="/assistant">Ask your assistant</a></span>
          </li>
        {/if}
      </ul>
      {#if !view.may && view.why}<p class="why">{view.why}</p>{/if}
    </Section>
  </Front>
{/if}

<style>
  .why {
    margin: 0;
    max-width: 68ch;
    font-size: var(--t-sm);
    line-height: 1.45;
    overflow-wrap: anywhere;
  }
  .rooms {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: var(--s6) var(--gap);
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
    outline: 0;
  }
  .rooms li {
    display: grid;
    align-content: start;
    gap: 2px;
    min-width: 0;
  }
  .nm {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 2px 10px;
    margin-top: 6px;
  }
  .nm b {
    font-size: var(--t-body);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .going {
    opacity: 0.4;
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 10px;
  }
  .act .b {
    max-width: 100%;
    height: auto;
    min-height: 32px;
    white-space: normal;
    gap: 4px;
  }
  .sure {
    margin: 8px 0 0;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  /* Why it did not start is a whole sentence: its button stands under it. */
  .rs :global(.prow > .tr) {
    flex-basis: 100%;
  }
  .note {
    font-size: var(--t-cap);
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
</style>
