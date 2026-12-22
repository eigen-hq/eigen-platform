<script lang="ts">
  // The first setup of a new cell (E-652): one question at a time, each with
  // why it matters and what happens without it, answered right there. What
  // the installer, the host or a page did already is ticked and never asked.
  // It stands in Start's place while the cell is new, and at /setup later.
  import { api, applied, must, type Caller } from "../../lib/api/client";
  import { signOut } from "../../lib/api/auth";
  import type { components, paths } from "../../lib/api/schema";
  import { againOn, doneOf, isStep, nextStep, WORDS, type StepId } from "../../lib/setup";
  import { Word } from "../../lib/soul";
  import { newest, STALE } from "../../lib/newest";
  import { ago } from "../../lib/time";
  import { zoneTime } from "../../lib/zone";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { moment } from "../../shell/moment.svelte";
  import { setup } from "../../shell/setup.svelte";
  import RelayForm from "../addresses/mail/RelayForm.svelte";
  import ProviderForm from "../ai/ProviderForm.svelte";
  import MoveSheet from "../backups/MoveSheet.svelte";
  import TargetSheet from "../backups/TargetSheet.svelte";
  import { readTeam, type TeamData } from "../team/data";
  import Invite from "../team/Invite.svelte";
  import Pick from "./Pick.svelte";
  import Track from "./Track.svelte";

  type S = components["schemas"];
  type Kept = paths["/v0/setup"]["patch"]["requestBody"]["content"]["application/json"];
  let { me, onnavigate }: { me: Caller; onnavigate: (href: string) => void } = $props();

  // Where the person is: before the first question, at one, with a cell that
  // moves in, or through.
  type At = "hello" | StepId | "move" | "end";
  const hashed = () => decodeURIComponent(location.hash.slice(1));
  let at = $state<At | "">("");
  let failed = $state<unknown>(null);
  let said = $state("");
  const v = $derived(setup.view);
  const steps = $derived(v?.steps ?? []);
  const step = $derived(steps.find((s) => s.id === at));
  const words = $derived(isStep(at) ? WORDS[at] : undefined);
  const done = $derived(doneOf(steps));
  const thinks = $derived(steps.find((s) => s.id === "models")?.state === "done");

  // What the open step works with.
  let target = $state<S["BackupTarget"]>();
  let mail = $state<S["Mail"]>();
  let team = $state<TeamData>();
  let zone = $state("");
  let move = $state<S["MoveIn"]>();
  let checking = $state(false);
  // Something was done in the open step's card, and the card itself leads on.
  let acted = $state(false);
  let name = $state("");
  let named = false;

  const guard = newest();
  async function load() {
    try {
      const a = await guard(Promise.all([api.GET("/v0/setup"), api.GET("/v0/move-in")]));
      if (a === STALE) return;
      setup.set(must(a[0]));
      move = must(a[1]);
      if (!named) {
        name = steps.find((s) => s.id === "company")?.suggestion ?? "";
        named = true;
      }
      if (!at) {
        const h = hashed();
        at = isStep(h) || h === "move" ? h : v!.fresh && !v!.startedAt ? "hello" : (nextStep(steps) ?? "end");
      }
      failed = null;
      // The place for the copies passed its check, whoever saw it first.
      if (checking && steps.find((s) => s.id === "backups")?.state === "done") {
        checking = false;
        if (at === "backups") await on("That place works. Your apps are copied there every day.");
        else if (at === "move") await need(at);
      }
    } catch (e) {
      failed = e;
    }
  }
  // What one step needs, read when it opens.
  async function need(x: At | "") {
    try {
      if (x === "company") zone = must(await api.GET("/v0/update-settings")).timeZone ?? "";
      if (x === "backups" || x === "move") target = must(await api.GET("/v0/backup-target"));
      if (x === "mail") mail = must(await api.GET("/v0/mail"));
      if (x === "mail" || x === "people") team = (await readTeam(true, [])).d;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => void load());
  $effect(() => void need(at));
  $effect(() => {
    const t = setInterval(() => document.hidden || load(), at === "move" ? 3000 : 8000);
    return () => clearInterval(t);
  });
  const moves = $derived(move?.run?.phase === "Running");

  let title = $state<HTMLElement>();
  function go(to: At, receipt = "") {
    at = to;
    acted = false;
    said = receipt;
    history.replaceState(null, "", isStep(to) || to === "move" ? `#${to}` : location.pathname);
    scrollTo(0, 0);
    // The new question is read out, and Tab goes on from it.
    requestAnimationFrame(() => title?.focus({ preventScroll: true }));
    if (to === "end") moment.show("happy");
  }
  /** On to the next question; what was just done is said above it. */
  async function on(receipt = "") {
    await load();
    go(nextStep(steps, isStep(at) ? at : undefined) ?? "end", receipt);
  }

  let busy = $state("");
  async function keep(key: string, body: Kept, then: () => unknown) {
    busy = key;
    try {
      setup.set(must(await api.PATCH("/v0/setup", { body })));
      failed = null;
      await then();
    } catch (e) {
      failed = e;
    } finally {
      busy = "";
    }
  }
  const begin = (to?: At) => keep("start", { started: true }, () => go(to ?? (builtIn && steps.some((s) => s.id === "people" && s.state === "open") ? "people" : undefined) ?? nextStep(steps) ?? "end"));
  const put = (state: "later" | "skipped") => keep(state, { step: at as StepId, state }, () => on(state === "later" ? `All right, ${WORDS[at as StepId].title === "AI" ? "the AI" : WORDS[at as StepId].title.toLowerCase()} can wait.` : "All right, we go without."));
  const finish = () => keep("finish", { finished: true }, () => onnavigate("/"));
  function look() {
    setup.putAside(true);
    onnavigate("/");
  }

  async function saveName(e: SubmitEvent) {
    e.preventDefault();
    busy = "name";
    try {
      const n = must(await api.PUT("/v0/company", { body: { name: name.trim() } })).name;
      failed = null;
      await on(`Hello, ${n}.`);
    } catch (err) {
      failed = err;
    } finally {
      busy = "";
    }
  }
  async function saveModel(body: S["ModelsRequest"]) {
    applied(await api.PUT("/v0/models", { body }));
    await on(body.provider === "cell" ? "Your own AI downloads once, about 2.5 GB. Then I can help." : "Thank you. In about a minute I can think, and you can ask me anything.");
  }
  // The check of a new place started, or ended; one that passed is seen in load.
  async function targetChanged(started = false) {
    if (started) checking = true;
    await load();
    if (started || !checking) return;
    await need(at);
    if (target?.check?.state === "failed") checking = false;
  }

  // Someone signed in with the built-in account, in a cell nobody else is in yet.
  const builtIn = $derived(me.username === "admin");
  const nobody = $derived(builtIn && !team?.users.some((u) => u.active && !u.machine && u.username !== "admin"));
  const mine = $derived(team?.users.find((u) => u.username === me.username)?.email ?? "");
  const first = $derived.by(() => {
    const part = me.username.split(/[._-]/)[0] ?? "";
    return builtIn || part.length < 2 ? "" : part[0]!.toUpperCase() + part.slice(1);
  });
  let invite = $state<{ again: () => void }>();
  const other = $derived(steps.filter((s) => s.state === "later"));
</script>

{#snippet head(over: string, h: string, sub: string, mood: "hello" | "ask" | "happy" | "neutral" = "ask")}
  <div class="face"><Mascot {mood} size={56} ring /></div>
  {#if over}<p class="over" role="status">{#if said}<Icon name="check" size={14} />{/if}{over}</p>{/if}
  <h1 bind:this={title} tabindex="-1">{h}</h1>
  <p class="why">{sub}</p>
{/snippet}

<div class="set" class:mid={at === "hello" || at === "end"}>
  {#if !v || !at}
    <div class="q">
      {#if failed}<Failure error={failed} doing="reading the setup" onretry={load} />{:else}<h1 class="agentv" aria-busy="true">Looking at your cell</h1>{/if}
    </div>
  {:else}
    {#if at !== "end"}<div class="tr"><Track {steps} at={isStep(at) ? at : undefined} onpick={(id) => (v.startedAt || !v.fresh ? go(id) : begin(id))} /></div>{/if}

    {#if at === "hello"}
      <div class="q">
        {#if move?.run}
          {@render head(first ? `Welcome, ${first}.` : "Welcome.", moves ? "Your old cell is moving in." : "Your old cell is here.", `${move.run.from || "Its content"} ${moves ? "comes over by itself. What it brings is ticked here as it arrives; I ask you only for the rest." : "came over. I ask you only for what it did not bring."}`, "hello")}
        {:else}
          {@render head(first ? `Welcome, ${first}.` : "Welcome.", "Let's make this cell yours.", done ? `${Word(done)} of ${Word(steps.length).toLowerCase()} things ${done === 1 ? "is" : "are"} done already. I ask you for the rest, one at a time, and you can change every answer later.` : `${Word(steps.length)} short questions, one at a time. I do the work behind them, and you can change every answer later.`, "hello")}
        {/if}
        <div class="act">
          <button class="b p big" disabled={!!busy} onclick={() => begin()}>{busy === "start" ? "One moment …" : "Let's go"}</button>
          <button class="b big" disabled={!!busy} onclick={() => begin("move")}>{move?.run ? "See the move" : "We have a cell already"}</button>
        </div>
        <button class="lk" onclick={look}>Look around first</button>
      </div>
    {:else if at === "move"}
      <div class="q">
        {@render head(said, move?.run ? (moves ? "Your old cell is moving in." : "Your old cell is here.") : target?.configured ? "Which cell should come here?" : "Where does your old cell keep its copies?", move?.run ? "You can go on; the move does not need you." : target?.configured ? "I bring its apps, people, mail and knowledge. You see what comes before anything changes." : "Name the same place here, and I find the old cell in it. From then on this cell keeps its own copies there too.")}
        <div class="act"><button class="b" class:p={!!move?.run} onclick={() => on()}>{move?.run ? "Go on" : "Start fresh instead"}</button></div>
      </div>
      <div class="dsec card">
        {#if target?.configured || move?.run}<MoveSheet bring />{:else if target}<TargetSheet {target} admin asks onchanged={targetChanged} />{/if}
      </div>
    {:else if at === "end"}
      <div class="q">
        {@render head("", steps.some((s) => s.state === "open") ? "Your cell runs." : "Your cell is ready.", "From here on I look after it: backups, updates, repairs. I come to you when something needs your yes.", "happy")}
        <ul class="has">
          {#each steps as s (s.id)}
            <li class={s.state}>
              <span><Icon name={s.state === "done" ? "check" : s.state === "later" ? "clock" : WORDS[s.id].icon} size={14} /></span>
              <b>{s.state === "done" ? WORDS[s.id].has : `${WORDS[s.id].title}: ${s.state === "later" && s.until ? `I ask again ${againOn(s.until)}.` : s.state === "skipped" ? "left out." : "still open."}`}</b>
              {#if s.state !== "done"}<button class="lk" onclick={() => go(s.id)}>Do it now ›</button>{/if}
            </li>
          {/each}
        </ul>
        <div class="act">
          <button class="b p big" disabled={!!busy} onclick={finish}>Open my cell</button>
          <a class="b big" href="/assistant">Connect my own assistant</a>
        </div>
        {#if other.length}<p class="note">What waits also stands on Start when its day comes.</p>{/if}
      </div>
    {:else if words && step}
      <div class="q">
        {#if at === "people" && nobody}
          {@render head(said, "First, who are you?", "You are signed in with the built-in account. Make one in your own name: it runs the cell too, and the record then says who did what.")}
        {:else}
          {@render head(said, words.question, words.why)}
        {/if}
      </div>

      {#key at}
        <div class="dsec card">
          {#if at === "company"}
            <form onsubmit={saveName}>
              <!-- svelte-ignore a11y_autofocus -->
              <input class="name" bind:value={name} maxlength="100" required autocomplete="organization" placeholder="Mueller Bau GmbH" aria-label="The company's name" autofocus />
              {#if step.suggestion && name === step.suggestion}<p class="note">I took it from your mail address. Correct it if it is not quite right.</p>{/if}
              <div class="act"><button class="b p" disabled={!name.trim() || busy === "name"}>{busy === "name" ? "Saving …" : "That's us"}</button></div>
            </form>
            {#if zone}<p class="zone"><Icon name="clock" size={14} />I work by {zoneTime(zone)}, as your browser does.</p>{/if}
          {:else if at === "models"}
            <ProviderForm first asks save={saveModel} />
            <p class="zone"><Icon name="key" size={14} />No key yet? <a class="lk" href="/guide/models" target="_blank">How to get one ›</a></p>
          {:else if at === "backups"}
            {#if step.state === "done"}<p class="ok"><Icon name="check" size={16} />{words.has} <a class="lk" href={words.page}>Look at them ›</a></p>
            {:else if target}<TargetSheet {target} admin asks onchanged={targetChanged} />
              <p class="zone"><Icon name="cloud" size={14} />No storage yet? <a class="lk" href="/guide/backups" target="_blank">Which one to take ›</a></p>{/if}
          {:else if at === "mail"}
            {#if mail && team}
              {#if mail.ownServer && !mail.configured}
                <p class="q2">Your cell runs its own mail server. I can send with it right away.</p>
                <div class="act"><button class="b p" disabled={busy === "own"} onclick={async () => { busy = "own"; try { mail = applied(await api.PUT("/v0/mail", { body: { own: true } })); await on("Mail goes out with your own server now."); } catch (e) { failed = e; } finally { busy = ""; } }}>Send with my own server</button></div>
                <details><summary>Send through another server</summary><RelayForm {mail} address={mine} ondone={() => on("The login works. Mail goes out through it now.")} /></details>
              {:else}
                <RelayForm {mail} address={mine} ondone={() => on("The login works. Mail goes out through it now.")} />
              {/if}
              <p class="zone"><Icon name="info" size={14} />Your mail provider shows server and port under SMTP. <a class="lk" href="/guide/mail" target="_blank">Show me how ›</a></p>
            {/if}
          {:else if at === "apps"}
            <Pick ongo={() => on("Your apps are on the way.")} onchanged={() => ((acted = true), load())} />
          {:else if at === "people" && team}
            {#if nobody}
              <Invite d={team} setup="you" onchanged={() => ((acted = true), load())}>
                {#snippet next()}<p class="note cen">Sign out here, then come back with your own account. The setup goes on where you left it.</p><div class="act cen"><button class="b p" onclick={() => signOut().catch((e) => (failed = e))}>Sign out now</button><button class="b" onclick={() => on()}>Go on for now</button></div>{/snippet}
              </Invite>
            {:else}
              <Invite bind:this={invite} d={team} setup="colleague" onchanged={async () => { acted = true; await load(); await need("people"); }}>
                {#snippet next()}<div class="act cen"><button class="b" onclick={() => invite?.again()}>Invite someone else</button><button class="b p" onclick={() => on()}>Go on</button></div>{/snippet}
              </Invite>
            {/if}
          {/if}
          {#if failed}<div class="fl"><Failure error={failed} doing="the first setup" onretry={() => ((failed = null), need(at))} /></div>{/if}
        </div>
      {/key}
      <div class="aft">
        {#if acted}
          <!-- Its card leads on. -->
        {:else if step.state === "done"}
          <div class="act"><button class="b p" onclick={() => on()}>Go on</button></div>
        {:else}
          <div class="act">
            {#if at === "backups" && checking}
              <button class="b" onclick={() => on("I am checking that place and tell you if it does not work.")}>Go on while I check</button>
            {:else}
              <button class="b" disabled={!!busy} onclick={() => put("later")}>Later</button>
              {#if words.skip && !(at === "people" && nobody)}<button class="lk" disabled={!!busy} onclick={() => put("skipped")}>{words.skip}</button>{/if}
            {/if}
          </div>
          {#if !(at === "backups" && checking)}<p class="note">{at === "people" && nobody ? "Until then, nobody can tell later who changed what." : words.without}</p>{/if}
        {/if}
        {#if thinks && ask.can}<button class="lk ask" onclick={() => ask.open("", `the setup question "${words.question}"`, false, words.question)}><Icon name="chat" size={14} />Ask me about this</button>{/if}
      </div>
    {/if}
    {#if failed && !words}<div class="q"><Failure error={failed} doing="the first setup" onretry={load} /></div>{/if}
    {#if at === "move" && move?.run}<p class="note foot">Started {ago(move.run.started)} by {move.run.by}.</p>{/if}
  {/if}
</div>

<style>
  .set {
    display: grid;
    grid-template-columns: minmax(0, 5fr) minmax(0, 7fr);
    gap: var(--s8);
    grid-template-rows: auto auto 1fr;
    align-items: start;
    padding: var(--s8) var(--pad) calc(var(--s8) + 72px);
    max-width: 1180px;
  }
  /* The question, its control beside it, and under the question the ways past it; in one column the control comes first. */
  .card {
    grid-column: 2;
    grid-row: 2 / span 2;
  }
  .aft {
    display: grid;
    justify-items: start;
    margin-top: calc(-1 * var(--s8));
  }
  .aft > .lk {
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .tr {
    grid-column: 1 / -1;
    margin: 0 calc(-1 * var(--pad));
  }
  .q {
    display: grid;
    justify-items: start;
    min-width: 0;
    padding-top: var(--s4);
  }
  .mid .q {
    grid-column: 1 / -1;
    max-width: 640px;
  }
  .face {
    margin-bottom: var(--s4);
  }
  .over {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0 0 8px;
    font-size: var(--t-lead);
    font-weight: 500;
    color: var(--mute);
  }
  h1 {
    margin: 0;
    font-size: var(--t-num);
    font-weight: 700;
    letter-spacing: var(--tr-d);
    line-height: 1.1;
    text-wrap: balance;
    outline: 0;
  }
  .mid h1 {
    font-size: var(--t-hero);
    line-height: 1.05;
  }
  .why {
    margin: var(--s3) 0 0;
    font-size: var(--t-lead);
    line-height: 1.5;
    color: var(--t2);
    text-wrap: pretty;
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: var(--s5);
  }
  .act .lk {
    margin-left: 8px;
    font-size: var(--t-sm);
  }
  .big {
    height: var(--h-l);
    padding: 0 20px;
    font-size: var(--t-body);
  }
  .q > .lk {
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .ask {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .q .b:not(.p),
  .aft .b:not(.p) {
    background: var(--surface);
  }
  .note {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
    text-wrap: pretty;
  }
  .cen {
    justify-content: center;
    text-align: center;
  }
  .foot {
    grid-column: 1 / -1;
  }
  .card {
    min-width: 0;
    animation: rise 0.4s var(--ease) both;
  }
  .card .act {
    margin-top: var(--s4);
  }
  .name {
    width: 100%;
    height: 64px;
    padding: 0 20px;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--bg-page);
    font: inherit;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .zone,
  .ok,
  .q2 {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 8px;
    margin: var(--s5) 0 0;
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .ok,
  .q2 {
    margin: 0;
    padding: 0;
    border: 0;
    color: var(--ink);
  }
  details {
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  summary {
    margin-bottom: var(--s3);
    cursor: pointer;
    color: var(--mute);
  }
  .fl {
    margin-top: var(--s4);
  }
  .has {
    width: 100%;
    margin: var(--s5) 0 0;
    padding: 0;
    list-style: none;
  }
  .has li {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    min-height: 48px;
    border-top: 1px solid var(--hl);
    font-size: var(--t-body);
  }
  .has li:first-child {
    border-top: 0;
  }
  .has span {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--surface);
    color: var(--mute);
  }
  .has .done span {
    background: var(--ink);
    color: var(--bg-page);
  }
  .has b {
    font-weight: 500;
  }
  .has li:not(.done) b {
    color: var(--mute);
  }
  .has .lk {
    font-size: var(--t-sm);
  }
  @media (max-width: 980px) {
    .set {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: none;
      gap: var(--s5);
    }
    .card {
      grid-column: auto;
      grid-row: auto;
    }
    .aft {
      margin-top: calc(-1 * var(--s3));
    }
  }
  @media (max-width: 720px) {
    .set {
      padding: var(--s4) var(--s4) calc(var(--s8) + 72px);
    }
    .tr {
      margin: 0 calc(-1 * var(--s4));
    }
    .q {
      padding-top: 0;
    }
    .mid h1 {
      font-size: var(--t-num);
    }
    .card {
      padding: var(--s4);
    }
  }
</style>
