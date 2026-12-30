<script lang="ts">
  // The first hour with a new cell (E-680, before it E-652): one screen, one
  // conversation, and beside it the cell itself, which grows with every
  // answer. A sentence about the company becomes the apps that fit it; while
  // they are set up, the cell asks for the few logins only a person has, and
  // for the people. What it can find out or decide by itself is never asked.
  import { onMount, untrack } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { say } from "@cell/ui/keyboard";
  import type { Mood } from "@cell/ui/mascot";
  import LivingCell, { type CellApp, type CellPerson } from "../../ds/viz/LivingCell.svelte";
  import { api, must, type Caller } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { fetching } from "../../lib/fetching";
  import { nowhere } from "../../lib/fits";
  import { callOf, goesOn, isKey, KEYS, listed, missing, sceneOf, SCENES, TITLES, type Guest, type Key, type Scene } from "../../lib/onboard";
  import { logoKeys, mark } from "../../lib/logos";
  import { isStep, type StepId } from "../../lib/setup";
  import { firstName } from "../../lib/team";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Connecting from "../../shell/Connecting.svelte";
  import Dock from "../../shell/Dock.svelte";
  import { setup } from "../../shell/setup.svelte";
  import MoveSheet from "../backups/MoveSheet.svelte";
  import TargetSheet from "../backups/TargetSheet.svelte";
  import { Grow } from "../storage/grow.svelte";
  import GrowSheet from "../storage/GrowSheet.svelte";
  import Frame from "./Frame.svelte";
  import Hello from "./Hello.svelte";
  import Keys from "./Keys.svelte";
  import { Onboard } from "./onboard.svelte";
  import People from "./People.svelte";
  import Plan from "./Plan.svelte";
  import Ready from "./Ready.svelte";
  import { inbox } from "../../shell/inbox.svelte";
  import Waits, { ailing } from "./Waits.svelte";
  import { byWhom } from "../../lib/who";

  type S = components["schemas"];
  let { me, onnavigate }: { me: Caller; onnavigate: (href: string) => void } = $props();
  const on = new Onboard();
  // One more machine, once the plan needs it: what waited has room then.
  const grow = new Grow(() => void on.grown());

  let scene = $state<Scene | "">("");
  let key = $state<Key>();
  let said = $state("");
  let failed = $state<unknown>(null);
  let wrong = $state("");
  let busy = $state(false);
  let title = $state<HTMLElement>();
  let pic = $state<LivingCell>();
  // The logins that were missing when they came: a cell a host prepared has none, and never shows that stop.
  let keys = $state<Key[]>([]);
  let been = $state<Scene[]>([]);
  const thinks = $derived(on.steps.find((s) => s.id === "models")?.state === "done");

  // Asked before there is an AI, a question waits for it, and one connects it
  // right there (E-1870). A person's own assistant that comes by (E-893)
  // answers at its next visit.
  $effect(() => void (ask.duty = me.onDuty ?? ""));
  $effect(() => void ((ask.can = true), (ask.brain = thinks && !ask.duty)));

  async function load() {
    try {
      await on.load();
      keys = KEYS.filter((k) => on.steps.some((s) => s.id === k && s.state !== "done"));
      const hash = decodeURIComponent(location.hash.slice(1));
      if (!scene) {
        // The line over the question stands before the question does, else it pushes it down. It is not worth a long wait.
        await Promise.race([Promise.allSettled([inbox.load(), ailing().then((says) => (wrong = says))]), new Promise((r) => setTimeout(r, 1500))]);
        const went = goesOn(on.steps, !!setup.view?.startedAt || !setup.view?.fresh, on.named.length > 0);
        // An address left behind by a question that is answered now leads on to the next one.
        const over = !!setup.view?.startedAt && !setup.view.finishedAt && on.steps.some((s) => s.id === hash && s.state === "done");
        const to = over ? went : (sceneOf(hash) ?? went);
        // Back from the page of a provider: that question first, wherever they come in (E-1520).
        const back = to === "keys" && !isKey(hash) && fetching("hetzner") && missing(on.steps).includes("backups") ? "backups" : undefined;
        go(to, "", !over && isKey(hash) ? hash : back);
      }
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  onMount(() => {
    void load();
    // What is on its way comes up while they go on; the setup itself changes elsewhere too.
    const near = setInterval(() => document.hidden || ((on.coming.length > on.up.length || Object.keys(on.held).length) && on.readApps().catch(() => {})), 3000);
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
    if (!first) scrollTo({ top: 0 });
    // The new question is read out, and Tab goes on from it.
    requestAnimationFrame(() => document.activeElement?.matches("input, textarea") || title?.focus({ preventScroll: true }));
  }
  // The line above the question says what came of the last answer; whoever listens starts at the question and hears it after.
  let asked = "";
  $effect(() => {
    const now = scene === "keys" ? `keys/${key}` : scene;
    if (now && now !== asked) requestAnimationFrame(() => say(title?.previousElementSibling?.textContent?.trim() ?? ""));
    asked = now;
  });
  // The address follows the question, so a page loaded again stands where it stood.
  $effect(() => {
    if (scene === "keys" && key && location.hash !== `#${key}`) history.replaceState(null, "", `#${key}`);
  });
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
  const show = () => run(async () => (say("Loading …"), await on.read(), go("plan")));
  const yes = () => run(async () => {
    say("Starting …");
    // What no machine here can run was said to stay out.
    const waits = on.waiting.filter((a) => !nowhere(on.weighed?.wishes.find((w) => w.name === a.name))).map(callOf);
    const receipt = waits.length ? `${on.chosen.length ? "I am setting up the rest. " : ""}${listed(waits)} ${waits.length === 1 ? "starts by itself" : "start by themselves"} once there is room.` : "";
    await on.begin();
    pic?.beat(2.8);
    go(missing(on.steps).length ? "keys" : on.steps.find((s) => s.id === "people")?.state === "open" ? "people" : "ready", receipt);
  });
  const afterKeys = () => go(on.steps.find((s) => s.id === "people")?.state === "open" ? "people" : "ready", said);
  const finish = (to = "/") => run(async () => (await on.keep({ finished: true }), sessionStorage.removeItem("cell.setup.said"), onnavigate(to)));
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
  const halted = $derived(move?.run?.phase === "Failed");
  const gaps = $derived((move?.apps ?? []).some((a) => a.phase === "Failed"));
  const moves = $derived(!move?.run ? "" : moving ? "Your old cell is moving in." : halted ? "The move stopped halfway." : gaps ? "Your old cell is here, with gaps." : "Your old cell is here.");
  $effect(() => void (moves && say(moves)));

  // What the picture shows.
  let door = $state.raw<Guest[]>([]);
  let inside = $state<string[]>([]);
  const logo = (name: string, spec?: unknown) => mark(logoKeys({ name, title: on.entry(name)?.title, spec: spec ?? on.entry(name)?.manifest }));
  const apps = $derived.by((): CellApp[] => {
    const out: CellApp[] = on.here.map((a) => ({ id: a.name, name: a.usedFor || a.title || a.name, title: a.title || a.name, mark: logo(a.name, a.spec), phase: a.phase === "Ready" ? "ready" : "work" }));
    const add = (id: string, phase: CellApp["phase"], failed = false) => void (out.some((a) => a.id === id) || out.push({ id, name: on.titleOf(id), title: on.entry(id)?.title ?? id, mark: logo(id), phase, failed }));
    for (const n of on.asked) add(n, on.held[n] ? "out" : on.refused[n] ? "in" : "work", !!on.refused[n]);
    if (scene === "hello" || scene === "plan") for (const a of on.wanted) if (!on.plan?.guess || scene === "plan") add(a.name, on.chosen.includes(a) ? "in" : "out");
    return out;
  });
  const people = $derived<CellPerson[]>([
    ...on.users.filter((u) => u.active && !u.machine && u.username !== "admin" && (scene === "people" || scene === "ready" || scene === "move")).map((u) => ({ id: u.username, name: u.name, in: true })),
    ...(scene === "people" ? door.filter((g) => !on.users.some((u) => u.username === g.username)).map((g) => ({ id: g.username, name: g.name, in: inside.includes(g.username) })) : []),
  ]);
  const has = (id: StepId) => on.steps.find((s) => s.id === id)?.state === "done";
  const mood = $derived<Mood>(on.reading ? "think" : scene === "ready" ? "happy" : scene === "keys" ? "ask" : scene === "hello" ? (on.about ? "listen" : "hello") : scene === "plan" ? "happy" : "neutral");
  // Each app that comes up is felt; the line in the picture says it, and is said.
  let was = 0;
  $effect(() => {
    const n = on.up.length;
    untrack(() => {
      if (n <= was) return;
      pic?.beat(1.2);
      if (scene) say(line);
    });
    was = n;
  });
  const line = $derived(
    on.coming.length && on.up.length < on.coming.length ? `${on.up.length} of ${on.coming.length} ready`
      : on.coming.length ? (on.coming.length === 1 ? "Your app is ready" : "All your apps are ready") : "",
  );
  const label = $derived(`Your cell${apps.length ? ` with ${apps.map((a) => a.name).join(", ")}` : ", still empty"}. ${line}`);

  const mine = $derived(on.users.find((u) => u.username === me.username));
  const first = $derived(me.username === "admin" || !mine?.name ? "" : firstName(mine));
  const calls = (username: string) => {
    const u = on.users.find((x) => x.username === username);
    return u?.name ? firstName(u) : username;
  };
  const ONE: Record<Key, string> = { models: "Your AI", backups: "Your backups", mail: "Your mail" };
  const stops = $derived(SCENES.filter((s) => s !== "keys" || keys.length));
  const named = (s: (typeof SCENES)[number]) => (s === "keys" && keys.length === 1 ? ONE[keys[0]!] : TITLES[s]);
  const reached = (s: Scene) => been.includes(s) || (s !== "plan" && !!setup.view?.startedAt && s !== "ready");
</script>

<svelte:window onhashchange={hashed} />
<svelte:head><title>{scene === "move" ? "Your old cell · " : scene ? `${named(scene)} · ` : ""}Setup · Console</title></svelte:head>

{#snippet trouble()}{#if failed}<Failure error={failed} doing="the first setup" onretry={scene === "hello" ? show : scene === "plan" ? yes : undefined} />{/if}{/snippet}

<Frame {scene}>
  {#snippet way()}
    {#if scene && scene !== "move"}
      <nav aria-label="The way through the setup">
        <ol>
          {#each stops as s (s)}
            {@const now = s === scene}
            <li class:now class:past={stops.indexOf(s) < stops.indexOf(scene as (typeof SCENES)[number])}>
              <button type="button" disabled={!now && !reached(s) || (s === "plan" && !on.plan)} aria-current={now ? "step" : undefined} onclick={() => now || go(s)}><i></i><span>{named(s)}</span></button>
            </li>
          {/each}
        </ol>
      </nav>
    {/if}
  {/snippet}
  {#snippet picture()}<LivingCell bind:this={pic} {apps} {people} {mood} awake={thinks} copy={has("backups")} {line} {label} />{/snippet}
    {#if !scene}
      {#if failed}<Failure error={failed} doing="loading the setup" onretry={load} />{:else}<h1 class="agentv" aria-busy="true">Waking up your cell</h1>{/if}
    {:else}
      <Waits bind:wrong first={calls} onall={look} />
      {#key scene}
        <section class="scene">
          {#if scene === "hello"}
            <Hello {on} bind:title {first} busy={busy || on.reading} {trouble} onshow={show} onmove={() => go("move")} onlook={look} />
          {:else if scene === "plan" && on.plan}
            <Plan {on} bind:title {busy} {grow} onyes={yes} onback={() => go("hello")} />
          {:else if scene === "keys"}
            <Keys {on} bind:title bind:at={key} bind:said address={mine?.email ?? ""} {grow} onnext={afterKeys} />
          {:else if scene === "people"}
            <People {on} bind:title me={me.username} bind:door bind:inside {said} onnext={() => go("ready")} />
          {:else if scene === "ready"}
            <Ready {on} bind:title {busy} {grow} {said} ondone={finish} onstep={toStep} />
          {:else if scene === "move"}
            <p class="over">{move?.run ? (moving ? "You need not wait for it." : halted ? "Nothing is lost: the copy it comes from stays as it is." : gaps ? "Most of it came along." : "Everything came along.") : "You have a cell already."}</p>
            <h1 bind:this={title} tabindex="-1">{moves ? moves : target?.configured ? "Which cell should come here?" : "Where does your old cell keep its copies?"}</h1>
            <p class="why">{move?.run ? (halted ? "Below you see what stopped it, and start it again." : gaps && !moving ? "Below you see what is missing and why." : "Go on here; the move does not need you.") : target?.configured ? "I bring its apps, people, mail and knowledge. You see what comes before anything changes." : "Name the same place here, and I find the old cell in it. From then on this cell keeps its own copies there too."}</p>
            <div class="dsec">
              {#if target?.configured || move?.run}<MoveSheet bring />{:else if target}<TargetSheet {target} admin asks existing onchanged={async () => {}} />{/if}
            </div>
            <div class="act">
              {#if move?.run}<button class="b p big" onclick={() => go(goesOn(on.steps, true))}>Continue</button>{:else}<button class="b big" onclick={() => go("hello")}><Icon name="back" size={14} />Start fresh instead</button>{/if}
            </div>
            {#if move?.run}<p class="note">Started {ago(move.run.started)} by {on.users.find((u) => u.username === move!.run!.by)?.name || byWhom(move.run.by)}.</p>{/if}
          {/if}
          {#if scene !== "hello"}{@render trouble()}{/if}
        </section>
      {/key}
    {/if}
</Frame>
<div class="over-all"><GrowSheet {grow} /><Connecting /></div>
<Dock admin />

<style>
  /* No side bar here for a sheet to keep clear of. */
  .over-all {
    --nav-w: 0px;
    display: contents;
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
    background-image: linear-gradient(90deg, var(--g1), var(--g2));
    background-size: 100% 100%;
  }
  .now button {
    color: var(--ink);
    font-weight: 600;
  }
  @media (max-width: 980px) {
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
  }
</style>
