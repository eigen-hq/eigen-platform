<script lang="ts">
  // What only the person can give the cell (E-680): its logins at an AI, a
  // storage and a mail provider. Asked one at a time while the apps are set
  // up, so nobody waits for them; each can wait or be left out.
  import { untrack } from "svelte";
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import type { Duty } from "../../lib/duty";
  import { waiting, type RoomCheck } from "../../lib/fits";
  import { fetched } from "../../lib/fetching";
  import { AI_SERVICES, ANTHROPIC } from "../../lib/keyhelp";
  import { isKey, KEYS, missing, type Key } from "../../lib/onboard";
  import { sizeOf } from "../../lib/room";
  import { WORDS } from "../../lib/setup";
  import { Word } from "../../lib/soul";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { say } from "@cell/ui/keyboard";
  import { ask } from "../../shell/ask.svelte";
  import { setup } from "../../shell/setup.svelte";
  import RelayForm from "../addresses/mail/RelayForm.svelte";
  import DutySteps from "../ai/DutySteps.svelte";
  import ProviderForm from "../ai/ProviderForm.svelte";
  import TargetSheet from "../backups/TargetSheet.svelte";
  import type { Grow } from "../storage/grow.svelte";
  import NoRoom from "../storage/NoRoom.svelte";
  import type { Onboard } from "./onboard.svelte";

  type S = components["schemas"];
  let { on, title = $bindable(), address, at = $bindable(), said = $bindable(), grow, onnext }: { on: Onboard; title?: HTMLElement; /** The person's own mail address. */ address: string; at: Key | undefined; said: string; /** The way to one more machine. */ grow: Grow; onnext: () => void } = $props();

  // The own mail server that starts by itself asks for nothing more.
  const open = $derived(missing(on.steps).filter((k) => k !== "mail" || !on.mailStarts));
  const step = $derived(on.steps.find((s) => s.id === at));
  const words = $derived(at && WORDS[at]);
  const left = $derived(open.length);
  const thinks = $derived(on.steps.find((s) => s.id === "models")?.state === "done");

  let target = $state<S["BackupTarget"]>();
  let mail = $state<S["Mail"]>();
  // Whether the cell's own mail server has room to start, while it sleeps (E-797).
  let room = $state.raw<RoomCheck>();
  let checking = $state(false);
  let failed = $state<unknown>(null);
  let busy = $state("");
  async function need(k?: Key) {
    try {
      if (k === "backups") target = must(await api.GET("/v0/backup-target"));
      if (k === "mail") {
        const m = must(await api.GET("/v0/mail"));
        // Without an answer the start itself says it.
        room = m.ownServer?.asleep ? (await api.POST("/v0/room", { body: { services: ["mail"] } })).data : undefined;
        mail = m;
      }
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => void need(at));

  /** On to the next login that is missing; without one, on to the people. */
  function go(receipt: string, from: Key) {
    said = receipt;
    const after = KEYS.slice(KEYS.indexOf(from) + 1);
    const next = after.find((k) => open.includes(k)) ?? open.find((k) => k !== from);
    if (!next) return onnext();
    at = next;
    requestAnimationFrame(() => title?.focus({ preventScroll: true }));
  }
  async function act(key: string, run: () => Promise<void>) {
    busy = key;
    failed = null;
    try {
      await run();
    } catch (e) {
      failed = e;
    } finally {
      busy = "";
    }
  }
  // Whoever goes for a login later need not be led back to it now.
  const forget = (k: Key) => (k === "models" ? fetched(ANTHROPIC.id, ...AI_SERVICES.map((s) => s.id)) : k === "backups" && fetched("hetzner"));
  // The others that are still open: each wants a login from somewhere else, so whoever has no time for one has none for them (E-1520).
  const others = $derived(open.filter((k) => k !== at));
  const putAll = () => act("later", async () => {
    for (const k of [at!, ...others]) {
      await on.put(k, "later");
      forget(k);
    }
    said = "All right, they can wait. I ask you again.";
    onnext();
  });
  const put = (state: "later" | "skipped") => act(state, async () => {
    const k = at!;
    await on.put(k, state);
    forget(k);
    go(state === "skipped" ? "All right, we go without." : k === "models" ? "All right, the AI can wait." : k === "backups" ? "All right, the backups can wait until tomorrow." : "All right, mail can wait.", k);
  });
  async function saveModel(body: S["ModelsRequest"]) {
    applied(await api.PUT("/v0/models", { body }));
    await setup.load();
    forget("models");
    go(body.provider === "cell" ? "Your own AI downloads once, about 2.5 GB. Then I can help." : `Thank you. I can think now, and you can ask me anything. ${body.monthly ? `I spend at most $${body.monthly} a month.` : "Nothing limits what I spend."}`, "models");
  }
  // Their own assistant came by for the first time, while they were here.
  async function visited(d: Duty) {
    ask.duty = d.by ?? "";
    await setup.load();
    go("Your assistant came by. From now on it does the agents' work.", "models");
  }
  async function targetChanged(started = false) {
    if (started) {
      checking = true;
      return;
    }
    await Promise.all([setup.load(), need("backups")]);
    if (target?.check?.state === "failed") checking = false;
  }
  // It passed: this form or the setup's own look at the cell hears of it first.
  $effect(() => {
    if (!checking || on.steps.find((s) => s.id === "backups")?.state !== "done") return;
    checking = false;
    forget("backups");
    if (untrack(() => at) === "backups") untrack(() => go("That place works. The first copy goes there right away, then one every day.", "backups"));
  });
  async function mailed() {
    await setup.load();
    go("The login works. Invites and warnings go out by mail now.", "mail");
  }
  let gone = false;
  $effect(() => () => void (gone = true));
  // Its first start takes minutes: whoever waits goes on from here, and nobody has to.
  async function ownMail() {
    say("Your own mail server is on its way.");
    const sends = await on.ownMail();
    if (gone || at !== "mail") return;
    if (sends) return go("Your own mail server sends now.", "mail");
    await need("mail");
  }
  const tight = $derived(!!room && waiting(room).length > 0);
  // The form for another mailbox stands right here: no button leads away to it.
  const refused = $derived.by(() => {
    const e = on.mailRefused;
    if (!(e instanceof ApiError)) return e;
    if (tight && e.problem.code === "no-room") return null;
    return new ApiError({ ...e.problem, next: e.problem.next?.map((s) => (s.operation === "setMail" ? { text: s.text } : s)) });
  });
</script>

{#if at && words && step}
  <p class="over">{#if said}<Icon name="check" size={14} />{said}{:else if on.coming.length > on.up.length}I am building. Meanwhile, {left > 1 ? `${Word(left).toLowerCase()} things only you have.` : "one thing only you have."}{:else}{left > 1 ? `${Word(left)} things only you have.` : "One thing only you have."}{/if}</p>
  <h1 bind:this={title} tabindex="-1">{words.question}</h1>
  <p class="why">{words.why}</p>

  {#key at}
    <div class="dsec">
      {#if step.state === "done"}
        <p class="ok"><Icon name="check" size={16} /><span>{at === "models" && ask.duty ? "Your own assistant comes by and does the agents' work." : words.has} <a class="lk" href={words.page}>Look at it ›</a></span></p>
      {:else if at === "models"}
        <ProviderForm first asks save={saveModel}>
          {#snippet mine()}<DutySteps away onhere={visited} />{/snippet}
        </ProviderForm>
      {:else if at === "backups"}
        {#if target}<TargetSheet {target} admin asks onchanged={targetChanged} />{/if}
      {:else if mail}
        {#if on.mailStarts}
          <p class="ok"><Icon name="mail" size={16} /><span>Your own mail server is on its way. Go on meanwhile: once it is up, invites and warnings go out through it.</span></p>
        {:else if mail.ownServer && !mail.configured && !mail.ownServer.asleep}
          <p class="ok">Your cell runs its own mail server. I can send with it right away.</p>
          <div class="act"><button class="b p" onclick={ownMail}>Send with my own server</button></div>
          {#if refused}<Failure error={refused} doing="sending with your own mail server" onretry={ownMail} />{/if}
          <details><summary>Send through another server</summary><RelayForm {mail} {address} found={step.found} ondone={mailed} /></details>
        {:else}
          <RelayForm {mail} {address} found={step.found} ondone={mailed} />
          {#if mail.ownServer && !mail.configured}
            <details open={!!on.mailRefused}>
              <summary>No mailbox to send from?</summary>
              {#if tight && room}<NoRoom {room} {grow} without="A mailbox at any provider does the same and needs no room here." onfreed={() => need("mail")} />
              {:else if refused}<Failure error={refused} doing="sending with your own mail server" onretry={ownMail} />
              {:else}
                <p class="own">Then your cell's own mail server sends. It needs no login{room?.wishes[0]?.memory ? ` and takes ${sizeOf(room.wishes[0].memory)} of memory` : ""}. Until your host confirms its name, some of its mail may land in spam.</p>
                <button type="button" class="b" onclick={ownMail}>Send with my own server</button>
              {/if}
            </details>
          {/if}
        {/if}
        {#if !step.found?.server && !on.mailStarts}<p class="tip"><Icon name="info" size={14} /><span>Your mail provider shows server and port under SMTP. <a class="lk" href="/guide/mail" target="_blank">Show me how ›</a></span></p>{/if}
      {/if}
      {#if failed}<Failure error={failed} doing="the first setup" onretry={() => need(at)} />{/if}
    </div>
  {/key}

  <div class="act">
    {#if step.state === "done"}<button class="b p big" onclick={() => go("", at!)}>Continue</button>
    {:else if at === "backups" && checking}<button class="b big" onclick={() => go("I check that place and tell you if it does not work.", "backups")}>Go on while I check</button>
    {:else if at === "mail" && on.mailStarts}<button class="b p big" onclick={() => go("Your mail server starts, and I send with it once it is up.", "mail")}>Go on while it starts</button>
    {:else}
      {#if others.length}
        <button class="b big" disabled={!!busy} onclick={putAll}>{others.length > 1 ? "All three later" : "Both later"}</button>
        <button class="lk" disabled={!!busy} onclick={() => put("later")}>Next question</button>
      {:else}<button class="b big" disabled={!!busy} onclick={() => put("later")}>Later</button>{/if}
      {#if words.skip}<button class="lk" disabled={!!busy} onclick={() => put("skipped")}>{words.skip}</button>{/if}
    {/if}
    {#if thinks && ask.can && isKey(at)}<button class="lk ask" onclick={() => ask.open("", `the setup question "${words.question}"`, false, words.question)}><Icon name="chat" size={14} />Ask me about this</button>{/if}
  </div>
  {#if step.state !== "done" && !(at === "backups" && checking) && !(at === "mail" && on.mailStarts)}<p class="note">{words.without}</p>{/if}
{/if}

<style>
  .dsec {
    animation: rise 0.45s var(--ease) both;
  }
  .ok,
  .tip {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin: 0;
    font-size: var(--t-sm);
    line-height: 20px;
  }
  .ok > :global(svg),
  .tip > :global(svg) {
    flex: none;
    height: 20px;
  }
  .ok > :global(svg) {
    color: var(--ok);
  }
  .tip {
    margin-top: var(--s4);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
    color: var(--mute);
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
  .own {
    margin: 0 0 var(--s3);
    max-width: 60ch;
    line-height: var(--lh);
    color: var(--t2);
  }
  .ask {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-left: auto;
  }
</style>
