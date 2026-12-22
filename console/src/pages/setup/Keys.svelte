<script lang="ts">
  // What only the person can give the cell (E-680): its logins at an AI, a
  // storage and a mail provider. Asked one at a time while the apps are set
  // up, so nobody waits for them; each can wait or be left out.
  import { api, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { isKey, KEYS, missing, type Key } from "../../lib/onboard";
  import { WORDS } from "../../lib/setup";
  import { Word } from "../../lib/soul";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { setup } from "../../shell/setup.svelte";
  import RelayForm from "../addresses/mail/RelayForm.svelte";
  import ProviderForm from "../ai/ProviderForm.svelte";
  import TargetSheet from "../backups/TargetSheet.svelte";
  import type { Onboard } from "./onboard.svelte";

  type S = components["schemas"];
  let { on, title = $bindable(), address, at = $bindable(), said = $bindable(), onnext }: { on: Onboard; title?: HTMLElement; /** The person's own mail address. */ address: string; at: Key | undefined; said: string; onnext: () => void } = $props();

  const open = $derived(missing(on.steps));
  const step = $derived(on.steps.find((s) => s.id === at));
  const words = $derived(at && WORDS[at]);
  const left = $derived(open.length);
  const thinks = $derived(on.steps.find((s) => s.id === "models")?.state === "done");

  let target = $state<S["BackupTarget"]>();
  let mail = $state<S["Mail"]>();
  let checking = $state(false);
  let failed = $state<unknown>(null);
  let busy = $state("");
  async function need(k?: Key) {
    try {
      if (k === "backups") target = must(await api.GET("/v0/backup-target"));
      if (k === "mail") mail = must(await api.GET("/v0/mail"));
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
    const next = after.find((k) => missing(on.steps).includes(k)) ?? missing(on.steps).find((k) => k !== from);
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
  const put = (state: "later" | "skipped") => act(state, async () => {
    const k = at!;
    await on.put(k, state);
    go(state === "skipped" ? "All right, we go without." : k === "models" ? "All right, the AI can wait." : k === "backups" ? "All right, the backups can wait until tomorrow." : "All right, mail can wait.", k);
  });
  async function saveModel(body: S["ModelsRequest"]) {
    applied(await api.PUT("/v0/models", { body }));
    await setup.load();
    go(body.provider === "cell" ? "Your own AI downloads once, about 2.5 GB. Then I can help." : "Thank you. I can think now, and you can ask me anything.", "models");
  }
  async function targetChanged(started = false) {
    if (started) {
      checking = true;
      return;
    }
    await Promise.all([setup.load(), need("backups")]);
    if (on.steps.find((s) => s.id === "backups")?.state === "done") {
      if (at === "backups") go("That place works. Your apps are copied there every day.", "backups");
      checking = false;
    } else if (target?.check?.state === "failed") checking = false;
  }
  async function mailed() {
    await setup.load();
    go("The login works. Invites and warnings go out by mail now.", "mail");
  }
  const ownMail = () => act("own", async () => {
    mail = applied(await api.PUT("/v0/mail", { body: { own: true } }));
    await mailed();
  });
</script>

{#if at && words && step}
  <p class="over" role="status">{#if said}<Icon name="check" size={14} />{said}{:else if on.coming.length > on.up.length}I am building. Meanwhile, {left > 1 ? `${Word(left).toLowerCase()} things only you have.` : "one thing only you have."}{:else}{left > 1 ? `${Word(left)} things only you have.` : "One thing only you have."}{/if}</p>
  <h1 bind:this={title} tabindex="-1">{words.question}</h1>
  <p class="why">{words.why}</p>

  {#key at}
    <div class="dsec">
      {#if step.state === "done"}
        <p class="ok"><Icon name="check" size={16} /><span>{words.has} <a class="lk" href={words.page}>Look at it ›</a></span></p>
      {:else if at === "models"}
        <ProviderForm first asks save={saveModel}>
          {#snippet tip()}<p class="tip"><Icon name="key" size={14} /><span>No key yet? <a class="lk" href="/guide/models" target="_blank">How to get one ›</a></span></p>{/snippet}
        </ProviderForm>
      {:else if at === "backups"}
        {#if target}<TargetSheet {target} admin asks onchanged={targetChanged} />{/if}
        <p class="tip"><Icon name="cloud" size={14} /><span>No storage yet? <a class="lk" href="/guide/backups" target="_blank">Which one to take ›</a></span></p>
      {:else if mail}
        {#if mail.ownServer && !mail.configured}
          <p class="ok">{mail.ownServer.asleep ? "Your cell has a mail server of its own. I start it once you want it." : "Your cell runs its own mail server. I can send with it right away."}</p>
          <div class="act"><button class="b p" disabled={busy === "own"} onclick={ownMail}>Send with my own server</button></div>
          <details><summary>Send through another server</summary><RelayForm {mail} {address} found={step.found} ondone={mailed} /></details>
        {:else}
          <RelayForm {mail} {address} found={step.found} ondone={mailed} />
        {/if}
        {#if !step.found?.server}<p class="tip"><Icon name="info" size={14} /><span>Your mail provider shows server and port under SMTP. <a class="lk" href="/guide/mail" target="_blank">Show me how ›</a></span></p>{/if}
      {/if}
      {#if failed}<Failure error={failed} doing="the first setup" onretry={() => need(at)} />{/if}
    </div>
  {/key}

  <div class="act">
    {#if step.state === "done"}<button class="b p big" onclick={() => go("", at!)}>Go on</button>
    {:else if at === "backups" && checking}<button class="b big" onclick={() => go("I check that place and tell you if it does not work.", "backups")}>Go on while I check</button>
    {:else}
      <button class="b big" disabled={!!busy} onclick={() => put("later")}>Later</button>
      {#if words.skip}<button class="lk" disabled={!!busy} onclick={() => put("skipped")}>{words.skip}</button>{/if}
    {/if}
    {#if thinks && ask.can && isKey(at)}<button class="lk ask" onclick={() => ask.open("", `the setup question "${words.question}"`, false, words.question)}><Icon name="chat" size={14} />Ask me about this</button>{/if}
  </div>
  {#if step.state !== "done" && !(at === "backups" && checking)}<p class="note">{words.without}</p>{/if}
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
  :global(.frm) .tip {
    margin-top: 4px;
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
  .ask {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-left: auto;
  }
</style>
