<script lang="ts">
  // The first hour with a new cell (E-680, before it E-652): one screen, one
  // conversation, and beside it the cell itself, which grows with every
  // answer. A sentence about the company becomes the apps that fit it; while
  // they are set up, the cell asks for the few logins only a person has, and
  // for the people. What it can find out or decide by itself is never asked.
  import { onMount, untrack } from "svelte";
  import { alive, moves } from "../../ds/alive";
  import Icon from "../../ds/Icon.svelte";
  import Mark from "../../ds/Mark.svelte";
  import type { Mood } from "../../ds/mascot";
  import LivingCell, { type CellApp, type CellPerson } from "../../ds/viz/LivingCell.svelte";
  import { api, must, type Caller } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { goesOn, isKey, KEYS, missing, sceneOf, SCENES, TITLES, type Guest, type Key, type Scene } from "../../lib/onboard";
  import { logoKeys, mark } from "../../lib/logos";
  import { isStep, type StepId } from "../../lib/setup";
  import { firstName } from "../../lib/team";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Aurora from "../../shell/Aurora.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Dock from "../../shell/Dock.svelte";
  import { setup } from "../../shell/setup.svelte";
  import MoveSheet from "../backups/MoveSheet.svelte";
  import TargetSheet from "../backups/TargetSheet.svelte";
  import Hello from "./Hello.svelte";
  import Keys from "./Keys.svelte";
  import { Onboard } from "./onboard.svelte";
  import People from "./People.svelte";
  import Plan from "./Plan.svelte";
  import Ready from "./Ready.svelte";

  type S = components["schemas"];
  let { me, onnavigate }: { me: Caller; onnavigate: (href: string) => void } = $props();
  const on = new Onboard();

  let scene = $state<Scene | "">("");
  let key = $state<Key>();
  let said = $state("");
  let failed = $state<unknown>(null);
  let busy = $state(false);
  let title = $state<HTMLElement>();
  let pic = $state<LivingCell>();
  // The logins that were missing when they came: a cell a host prepared has none, and never shows that stop.
  let keys = $state<Key[]>([]);
  let been = $state<Scene[]>([]);
  const thinks = $derived(on.steps.find((s) => s.id === "models")?.state === "done");

  async function load() {
    try {
      await on.load();
      keys = KEYS.filter((k) => on.steps.some((s) => s.id === k && s.state !== "done"));
      const hash = decodeURIComponent(location.hash.slice(1));
      if (!scene) {
        const to = sceneOf(hash) ?? goesOn(on.steps, !!setup.view?.startedAt || !setup.view?.fresh);
        go(to, "", isKey(hash) ? hash : undefined);
      }
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  onMount(() => {
    void load();
    ask.can = true;
    // What is on its way comes up while they go on; the setup itself changes elsewhere too.
    const near = setInterval(() => document.hidden || (on.coming.length > on.up.length && on.readApps().catch(() => {})), 3000);
    const far = setInterval(() => document.hidden || setup.load().catch(() => {}), 10_000);
    return () => (clearInterval(near), clearInterval(far));
  });

  function go(to: Scene, receipt = "", k?: Key) {
    const show = () => {
      scene = to;
      said = receipt;
      if (to === "keys") key = k ?? missing(on.steps)[0] ?? keys[0];
      if (!been.includes(to)) been = [...been, to];
    };
    const first = !scene;
    show();
    history.replaceState(null, "", to === "keys" && key ? `#${key}` : to === "people" || to === "move" ? `#${to}` : location.pathname);
    if (to === "ready") pic?.beat(3.4);
    if (first) return;
    scrollTo({ top: 0 });
    // The new question is read out, and Tab goes on from it.
    requestAnimationFrame(() => document.activeElement?.matches("input, textarea") || title?.focus({ preventScroll: true }));
  }
  async function run(what: () => Promise<unknown>) {
    if (busy) return;
    busy = true;
    try {
      await what();
      failed = null;
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  const show = () => run(async () => (await on.read(), go("plan")));
  const yes = () => run(async () => {
    await on.begin();
    pic?.beat(2.8);
    go(missing(on.steps).length ? "keys" : on.steps.find((s) => s.id === "people")?.state === "open" ? "people" : "ready");
  });
  const afterKeys = () => go(on.steps.find((s) => s.id === "people")?.state === "open" ? "people" : "ready", said);
  const finish = () => run(async () => (await on.keep({ finished: true }), sessionStorage.removeItem("cell.setup.said"), onnavigate("/")));
  function look() {
    setup.putAside(true);
    onnavigate("/");
  }
  const toStep = (id: StepId) => go(sceneOf(id) ?? "hello", "", isKey(id) ? id : undefined);
  // A link to one step, followed while the setup stands open.
  function hashed() {
    const h = decodeURIComponent(location.hash.slice(1));
    if (isStep(h) || h === "move") go(sceneOf(h)!, "", isKey(h) ? h : undefined);
  }

  // A cell that moves in brings all of this itself.
  let move = $state.raw<S["MoveIn"]>();
  let target = $state.raw<S["BackupTarget"]>();
  $effect(() => {
    if (scene !== "move") return;
    const read = async () => {
      try {
        [move, target] = await Promise.all([api.GET("/v0/move-in").then(must), api.GET("/v0/backup-target").then(must)]);
        if (move?.run) await Promise.all([on.readApps(), on.readPeople(), setup.load()]);
      } catch (e) {
        failed = e;
      }
    };
    void read();
    const t = setInterval(() => document.hidden || read(), 3000);
    return () => clearInterval(t);
  });
  const moving = $derived(move?.run?.phase === "Running");

  // What the picture shows.
  let door = $state.raw<Guest[]>([]);
  let inside = $state<string[]>([]);
  const logo = (name: string, spec?: unknown) => mark(logoKeys({ name, spec: spec ?? on.entry(name)?.manifest }));
  const apps = $derived.by((): CellApp[] => {
    const out: CellApp[] = on.here.map((a) => ({ id: a.name, name: a.usedFor || a.title || a.name, title: a.title || a.name, mark: logo(a.name, a.spec), phase: a.phase === "Ready" ? "ready" : "work" }));
    const add = (id: string, phase: CellApp["phase"], failed = false) => void (out.some((a) => a.id === id) || out.push({ id, name: on.titleOf(id), title: on.entry(id)?.title ?? id, mark: logo(id), phase, failed }));
    for (const n of on.asked) add(n, on.refused[n] ? "in" : "work", !!on.refused[n]);
    if (scene === "hello" || scene === "plan") for (const a of on.chosen) if (!on.plan?.guess || scene === "plan") add(a.name, "in");
    return out;
  });
  const people = $derived<CellPerson[]>([
    ...on.users.filter((u) => u.active && !u.machine && u.username !== "admin" && (scene === "people" || scene === "ready" || scene === "move")).map((u) => ({ id: u.username, name: u.name, in: true })),
    ...(scene === "people" ? door.filter((g) => !on.users.some((u) => u.username === g.username)).map((g) => ({ id: g.username, name: g.name, in: inside.includes(g.username) })) : []),
  ]);
  const has = (id: StepId) => on.steps.find((s) => s.id === id)?.state === "done";
  const mood = $derived<Mood>(on.reading ? "think" : scene === "ready" ? "happy" : scene === "keys" ? "ask" : scene === "hello" ? (on.about ? "listen" : "hello") : scene === "plan" ? "happy" : "neutral");
  // Each app that comes up is felt; the picture says it, and so does the line under it.
  let was = 0;
  $effect(() => {
    const n = on.up.length;
    untrack(() => n > was && pic?.beat(1.2));
    was = n;
  });
  const line = $derived(
    on.coming.length && on.up.length < on.coming.length ? `${on.up.length} of ${on.coming.length} ready`
      : on.coming.length ? (on.coming.length === 1 ? "Your app is ready" : "All your apps are ready") : "",
  );
  const label = $derived(`Your cell${apps.length ? ` with ${apps.map((a) => a.name).join(", ")}` : ", still empty"}. ${line}`);

  const mine = $derived(on.users.find((u) => u.username === me.username));
  const first = $derived(me.username === "admin" || !mine?.name ? "" : firstName(mine));
  const ONE: Record<Key, string> = { models: "Your AI", backups: "Your backups", mail: "Your mail" };
  const stops = $derived(SCENES.filter((s) => s !== "keys" || keys.length));
  const reached = (s: Scene) => been.includes(s) || (s !== "plan" && !!setup.view?.startedAt && s !== "ready");
</script>

<svelte:window onhashchange={hashed} />

<div class="ob" class:live={moves()} data-scene={scene}>
  <Aurora mood="ok" />
  <header>
    <span class="brand"><Mark size={24} />Eigen</span>
    {#if scene && scene !== "move"}
      <nav aria-label="The way through the setup">
        <ol>
          {#each stops as s (s)}
            {@const now = s === scene}
            <li class:now class:past={stops.indexOf(s) < stops.indexOf(scene as (typeof SCENES)[number])}>
              <button type="button" disabled={!now && !reached(s) || (s === "plan" && !on.plan)} aria-current={now ? "step" : undefined} onclick={() => now || go(s)}><i></i><span>{s === "keys" && keys.length === 1 ? ONE[keys[0]!] : TITLES[s]}</span></button>
            </li>
          {/each}
        </ol>
      </nav>
    {/if}
  </header>

  <aside>
    <div class="pic"><LivingCell bind:this={pic} {apps} {people} {mood} awake={thinks} copy={has("backups")} {line} {label} /></div>
  </aside>

  <main use:alive>
    {#if !scene}
      {#if failed}<Failure error={failed} doing="reading the setup" onretry={load} />{:else}<h1 class="agentv" aria-busy="true">Waking up your cell</h1>{/if}
    {:else}
      {#key scene}
        <section class="scene">
          {#if scene === "hello"}
            <Hello {on} bind:title {first} busy={busy || on.reading} onshow={show} onmove={() => go("move")} onlook={look} />
          {:else if scene === "plan" && on.plan}
            <Plan {on} bind:title {busy} onyes={yes} onback={() => go("hello")} />
          {:else if scene === "keys"}
            <Keys {on} bind:title bind:at={key} bind:said address={mine?.email ?? ""} onnext={afterKeys} />
          {:else if scene === "people"}
            <People {on} bind:title me={me.username} bind:door bind:inside {said} onnext={() => go("ready")} />
          {:else if scene === "ready"}
            <Ready {on} bind:title {busy} ondone={finish} onstep={toStep} />
          {:else if scene === "move"}
            <h1 bind:this={title} tabindex="-1">{move?.run ? (moving ? "Your old cell is moving in." : "Your old cell is here.") : target?.configured ? "Which cell should come here?" : "Where does your old cell keep its copies?"}</h1>
            <p class="why">{move?.run ? "You can go on; the move does not need you." : target?.configured ? "I bring its apps, people, mail and knowledge. You see what comes before anything changes." : "Name the same place here, and I find the old cell in it. From then on this cell keeps its own copies there too."}</p>
            <div class="dsec sheet">
              {#if target?.configured || move?.run}<MoveSheet bring />{:else if target}<TargetSheet {target} admin asks onchanged={async () => {}} />{/if}
            </div>
            <div class="act">
              {#if move?.run}<button class="b p" onclick={() => go(goesOn(on.steps, true))}>Go on</button>{:else}<button class="b" onclick={() => go("hello")}><Icon name="back" size={14} />Start fresh instead</button>{/if}
            </div>
            {#if move?.run}<p class="note">Started {ago(move.run.started)} by {move.run.by}.</p>{/if}
          {/if}
          {#if failed}<Failure error={failed} doing="the first setup" onretry={scene === "hello" ? show : scene === "plan" ? yes : undefined} />{/if}
        </section>
      {/key}
    {/if}
  </main>
</div>
{#if thinks}<Dock admin />{/if}

<style>
  .ob {
    position: relative;
    isolation: isolate;
    display: grid;
    grid-template: auto 1fr / minmax(0, 1.08fr) minmax(0, 1fr);
    min-height: 100dvh;
    background: var(--bg-page);
    overflow-x: clip;
  }
  header {
    grid-column: 1 / -1;
    display: flex;
    align-items: center;
    gap: var(--s8);
    padding: var(--s5) var(--pad);
  }
  .ob > :global(.aur) {
    border-radius: 0;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: var(--t-lead);
    font-weight: 700;
    letter-spacing: var(--tr-t);
  }
  nav {
    flex: 1;
    max-width: 640px;
  }
  ol {
    display: flex;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    flex: 1;
  }
  li button {
    width: 100%;
    display: grid;
    gap: 8px;
    padding: 8px 0;
    border: 0;
    background: none;
    color: var(--mute);
    font-size: var(--t-cap);
    text-align: left;
  }
  li button:disabled {
    opacity: 1;
  }
  li button:not(:disabled):hover {
    color: var(--ink);
  }
  li i {
    height: 3px;
    border-radius: 2px;
    background: linear-gradient(var(--ink), var(--ink)) 0 0 / 0% 100% no-repeat var(--tint2);
    transition: background-size 0.7s var(--ease);
  }
  .past i {
    background-size: 100% 100%;
  }
  .now i {
    background-image: var(--grad);
    background-size: 100% 100%;
  }
  .now button {
    color: var(--ink);
    font-weight: 600;
  }
  main {
    grid-area: 2 / 1;
    container: sheet / inline-size;
    align-self: center;
    justify-self: end;
    width: 100%;
    max-width: 660px;
    padding: var(--s4) var(--pad) calc(var(--s8) * 2);
  }
  aside {
    grid-area: 2 / 2;
    position: sticky;
    top: 0;
    align-self: start;
    display: grid;
    height: calc(100dvh - 90px);
    padding: 0 var(--pad) var(--s5) 0;
  }
  .pic {
    min-height: 0;
  }

  /* What every scene is made of. */
  .live .scene > :global(*) {
    animation: rise 0.55s var(--ease) both;
  }
  .live .scene > :global(:nth-child(2)) {
    animation-delay: 60ms;
  }
  .live .scene > :global(:nth-child(3)) {
    animation-delay: 120ms;
  }
  .live .scene > :global(:nth-child(n + 4)) {
    animation-delay: 180ms;
  }
  .ob :global(h1) {
    margin: 0;
    font-size: clamp(30px, 3.5vw, 48px);
    font-weight: 700;
    line-height: 1.06;
    letter-spacing: var(--tr-d);
    text-wrap: balance;
    outline: 0;
  }
  .ob :global(.over) {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0 0 10px;
    font-size: var(--t-lead);
    font-weight: 500;
    line-height: 1.4;
    color: var(--mute);
  }
  .ob :global(.why) {
    margin: var(--s3) 0 0;
    max-width: 56ch;
    font-size: var(--t-lead);
    line-height: 1.5;
    color: var(--t2);
    text-wrap: pretty;
  }
  .ob :global(.act) {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    margin-top: var(--s5);
  }
  .ob :global(.act .lk) {
    font-size: var(--t-sm);
  }
  .ob :global(.b:not(.p)) {
    background: var(--surface);
  }
  .ob :global(.big) {
    height: 44px;
    padding: 0 22px;
    font-size: var(--t-body);
  }
  .ob :global(.note) {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
    text-wrap: pretty;
  }
  .sheet {
    margin-top: var(--s5);
  }

  @media (max-width: 980px) {
    .ob {
      grid-template: auto auto 1fr / minmax(0, 1fr);
    }
    header {
      padding: var(--s4);
      gap: var(--s5);
    }
    /* No room for the words; the lines keep their names for who hears them. */
    li span {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
      white-space: nowrap;
    }
    li button {
      padding: 14px 0;
    }
    aside {
      grid-area: 2 / 1;
      position: relative;
      height: 250px;
      padding: 0 var(--s4);
    }
    main {
      grid-area: 3 / 1;
      align-self: start;
      justify-self: center;
      padding: var(--s4) var(--s4) calc(var(--s8) * 2 + 40px);
    }
  }
</style>
