<script lang="ts">
  // One computer (E-623, E-830): its picture, what it needs with the way to
  // do it, what the company put on it, what to do when it is lost, and the
  // way out of the list. A lost one, and one whose person left (E-898), shows
  // what happened so far as steps, and erasing it, which nothing brings back,
  // asks for its name.
  import { api, must } from "../../lib/api/client";
  import { mark } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Step from "../../ds/page/Step.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Anatomy from "../../ds/viz/Anatomy.svelte";
  import Laptop from "../../ds/viz/Laptop.svelte";
  import { appKeys, day, mailTo, makeOf, partsOf, systemOf, titleOf, toCome, type Device } from "./devices";

  let { d, mine, admin, who, lose = false, email, removeCommand, removable, onclose, onchanged, onremoved }: {
    d: Device;
    /** The reader's own computer. */
    mine: boolean;
    admin: boolean;
    who: string;
    /** Opened to report it lost. */
    lose?: boolean;
    email?: string;
    removeCommand: string;
    removable: boolean;
    onclose: () => void;
    onchanged: () => void;
    onremoved: () => void;
  } = $props();
  const first = $derived(who.split(/\s+/)[0]!);
  const gone = $derived(d.state === "lost" || d.state === "left" || d.state === "erased");
  const says = $derived(
    d.state === "waiting" ? "It joined; its first report comes within a minute." :
    d.state === "quiet" ? `It has not reported since ${ago(d.seen)}. It may be switched off, or no longer in use.` :
    d.state === "unknown" ? "Nothing to do. It could not tell everything about itself." :
    d.state === "closed" ? "Company apps are closed on this computer. They open again by themselves within a minute once this is done:" :
    d.closes ? `Company apps stay open on it until ${day(d.closes)}. To keep them open after that:` :
    d.issues.length || gone ? "" : "All is well: encrypted, up to date and with room left.",
  );
  const facts = $derived(([["Person", who], ["Model", makeOf(d)], ["Serial number", d.serial], ["System", systemOf(d)], ["Last update", d.updated && ago(d.updated)], ["Last heard", d.state === "waiting" ? "" : ago(d.seen)], ["Joined", ago(d.joined)]] as [string, string | undefined][]).filter((f): f is [string, string] => !!f[1]));

  const ICON = { encryption: "lock", updates: "up", restart: "reset", room: "db" } as const;

  // svelte-ignore state_referenced_locally
  let asking = $state<"" | "lose" | "erase" | "remove">(lose ? "lose" : "");
  let typed = $state("");
  let busy = $state(false);
  let failed = $state<{ error: unknown; doing: string; again: () => void } | null>(null);
  async function run(doing: string, work: () => Promise<void>) {
    busy = true;
    failed = null;
    try {
      await work();
      asking = "";
    } catch (error) {
      failed = { error, doing, again: () => run(doing, work) };
    } finally {
      busy = false;
    }
  }
  const at = () => ({ params: { path: { id: d.id } } });
  const report = () => run("reporting it lost", async () => {
    try {
      must(mine ? await api.PUT("/v0/me/devices/{id}/lost", at()) : await api.PUT("/v0/devices/{id}/lost", at()));
    } finally {
      onchanged(); // it is reported also when signing out did not work
    }
  });
  const found = () => run("unlocking it", async () => {
    must(mine ? await api.DELETE("/v0/me/devices/{id}/lost", at()) : await api.DELETE("/v0/devices/{id}/lost", at()));
    onchanged();
  });
  const erase = () => run("erasing it", async () => {
    must(await api.POST("/v0/devices/{id}/erase", { ...at(), body: { name: typed.trim() } }));
    typed = "";
    onchanged();
  });
  const allow = (allowed: boolean) => run("letting it in", async () => {
    must(await api.PUT("/v0/devices/{id}/allowed", { ...at(), body: { allowed } }));
    onchanged();
  });
  const remove = () => run("removing the computer", async () => {
    must(mine ? await api.DELETE("/v0/me/devices/{id}", at()) : await api.DELETE("/v0/devices/{id}", at()));
    onremoved();
  });
</script>

{#snippet wipe()}
  {#if asking === "erase"}
    <form class="frm" onsubmit={(e) => (e.preventDefault(), erase())}>
      <p class="says">Everything on it goes for good, its person's own files too. Nothing brings them back.</p>
      <label>To be sure it is this one, type its name: {titleOf(d)}<input bind:value={typed} autocomplete="off" spellcheck="false" /></label>
      <div class="acts"><button class="b warn" disabled={busy || typed.trim() !== titleOf(d)}>Erase it for good</button><button type="button" class="b" onclick={() => ((asking = ""), (typed = ""))}>Not now</button></div>
    </form>
  {:else}<button class="b" onclick={() => (asking = "erase")}>Erase it</button>{/if}
{/snippet}
{#snippet miss()}{#if failed}<div class="act"><Failure error={failed.error} doing={failed.doing} onretry={failed.again} /></div>{/if}{/snippet}

<Sheet title={titleOf(d)} icon="desktop" mid {onclose}>
  {#if d.state === "left"}
    <div class="pic solo"><Laptop state="left" os={d.os} size={220} /></div>
    <ol class="steps">
      <Step n={1} title="{first} left" note="Signed out everywhere {ago(d.left ?? d.seen)}." state="done" />
      <Step n={2} title={d.locked ? "It locked itself" : d.back ? "It was not on since" : "It locks itself"} note={d.locked ? "Nobody gets into it, and its screen asks to bring it back." : d.back ? "So it never had to lock." : `As soon as it is on and online. It was last heard ${ago(d.seen)}.`} state={d.locked || d.back ? "done" : "now"} />
      {#if d.back}
        <Step n={3} title="The company has it back" note="Switch it on: within a minute it {d.locked ? "unlocks and leaves" : "leaves"} this list. To get at the files on it you need {first}'s password for it. For its next person, install it anew; they then add it as theirs." state="now" />
      {:else if d.erasing}
        <Step n={3} title="It erases itself" note="As soon as it is on and online. If it comes back before, say so, and nothing is erased." state="now">{#if admin}<button class="b p" disabled={busy} onclick={found}>We have it back</button>{/if}</Step>
      {:else}
        <Step n={3} title="It comes back" note="Say so once you have it: it unlocks and leaves this list by itself. If it will not come back, erase it." state="now" always>
          {#if !admin}<small class="hint">An admin can say so.</small>
          {:else if asking === "erase"}{@render wipe()}
          {:else}<div class="act"><button class="b p" disabled={busy} onclick={found}>We have it back</button>{@render wipe()}</div>{/if}
        </Step>
      {/if}
    </ol>
    {@render miss()}
  {:else if gone}
    <div class="pic solo"><Laptop state={d.state} os={d.os} size={220} /></div>
    <ol class="steps">
      <Step n={1} title="{mine ? "You are" : `${first} is`} signed out everywhere" note="Reported lost {ago(d.lost ?? d.seen)}. {mine ? "Sign in again on your other devices, and give mail programs a new password." : `${first} signs in again on the other devices.`}" state="done" />
      <Step n={2} title={d.locked || d.erased ? "It locked itself" : "It locks itself"} note={d.locked || d.erased ? "Nobody gets into it, and its screen says whom to tell when it is found." : `As soon as it is on and online. It was last heard ${ago(d.seen)}.`} state={d.locked || d.erased ? "done" : "now"} />
      <Step n={3} title={d.erased ? "It is erased" : d.erasing ? "It erases itself" : "Erase it, if it will not come back"} note={d.erased ? `It said so ${ago(d.erased)}. Everything on it is gone.` : d.erasing ? "As soon as it is on and online. Until then you can still call it back." : d.encrypted ? "Not urgent: its disk is encrypted, so nobody can read it without the password." : d.encrypted === false ? "Better now than later: its disk is not encrypted, so someone who takes it out can read it. Change the passwords that were saved on it, too." : "It never said whether its disk is encrypted, so rather erase it than hope."} state={d.erased ? "done" : d.locked || d.erasing ? "now" : "later"} always>
        {#if !d.erased && !d.erasing}
          {#if !admin}<small class="hint">An admin can do that.</small>
          {:else}{@render wipe()}{/if}
        {/if}
      </Step>
    </ol>
    {#if !d.erased}<div class="act"><button class="b p" disabled={busy} onclick={found}><Icon name="undo" size={14} />It turned up</button></div>{/if}
    {@render miss()}
  {:else}
    <div class="pic">{#if d.state === "waiting"}<Laptop state="waiting" size={200} />{:else}<Anatomy state={d.state} os={d.os} parts={partsOf(d, ago)} label="What it told" />{/if}</div>
    {#if says}<p class="says">{says}</p>{/if}
    {#each d.issues as i (i.key)}<Row title={i.say} note={i.do}>{#snippet lead()}<span class="todo"><Icon name={ICON[i.key]} size={18} /></span>{/snippet}</Row>{/each}
    {#if d.allowedBy}
      <Notice kind="note">Company apps stay open on it although it is not safe: {d.allowedBy} let it in.{#if admin}{" "}<button type="button" class="lk" disabled={busy} onclick={() => allow(false)}>Put it under the rule again</button>{/if}</Notice>
    {/if}
    {#if d.issues.length && !mine && email || admin && d.closes}
      <div class="act">
        {#if d.issues.length && email && !mine}<a class="b p" href={mailTo(d, email, first)}><Icon name="mail" size={14} />Write to {first}</a>{/if}
        {#if admin && (d.closes || d.state === "closed")}<button class="b" disabled={busy} onclick={() => allow(true)}>Let it in anyway</button>{/if}
      </div>
    {/if}
    {#if !asking}{@render miss()}{/if}

    {#if d.apps.length || d.failed.length}
      <h3 class="sh">From the company</h3>
      {#if d.apps.length}<ul class="apps">{#each d.apps as a (a.id)}<li class={a.state}><AppIcon title={a.name} mark={mark(appKeys(a))} size={36} /><span><b>{a.name}</b><small>{a.state === "there" ? "Is there" : a.state === "coming" ? "On its way" : "Did not install, tries again"}</small></span></li>{/each}</ul>{/if}
      {#each d.failed as f (f)}<Row title="It could not {f}" note="It tries again by itself. Ask below if it stays like this." icon="wrench" />{/each}
    {/if}
  {/if}

  <Tech cells={facts} />

  {#if !gone && d.state !== "waiting" && (mine || admin)}
    <h3 class="sh">Lost or stolen?</h3>
    {#if asking === "lose"}
      <p class="says">It locks itself as soon as it is on and online. {mine ? "You are" : `${first} is`} signed out everywhere at once, on the phone too, since nobody can tell which sign-in is on this computer. If it turns up, one click undoes the lock.</p>
      <div class="act"><button class="b p" disabled={busy} onclick={report}><Icon name="lock" size={14} />{busy ? "One moment …" : "Lock it now"}</button><button class="b" onclick={() => (asking = "")}>It is here</button></div>
      {@render miss()}
    {:else}<button class="b" onclick={() => (asking = "lose")}><Icon name="lock" size={14} />It is lost</button>{/if}
  {/if}

  {#if removable && d.state !== "lost" && !toCome(d)}
    <h3 class="sh">{d.back ? "Installed anew already?" : "No longer in use?"}</h3>
    {#if asking === "remove"}
      <p class="says">It leaves the list and what it told is deleted. The company's settings go from it, its apps stay.{#if !d.erased} To take the company's program off the computer too, remove “cell-device” in its app store, or run this on it:{/if}</p>
      {#if !d.erased}<code>{removeCommand}</code>{/if}
      <div class="act"><button class="b warn" disabled={busy} onclick={remove}>Remove it</button><button class="b" onclick={() => (asking = "")}>Keep it</button></div>
      {@render miss()}
    {:else}
      <button class="b" onclick={() => (asking = "remove")}><Icon name="out" size={14} />Remove this computer</button>
    {/if}
  {/if}
</Sheet>

<style>
  .pic {
    display: grid;
    margin-bottom: var(--s5);
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: var(--s3);
  }
  .todo {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--warn) 18%, transparent);
    color: var(--warn);
  }
  .solo {
    justify-items: center;
  }
  .steps {
    margin: 0;
    padding: 0;
  }
  .hint {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .apps {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: var(--s3);
    margin: 0 0 var(--s3);
    padding: 0;
    list-style: none;
  }
  .apps li {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .apps b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .apps small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .apps .failed small {
    color: var(--warn-ink);
  }
  .sh {
    margin: var(--s5) 0 var(--s2);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  code {
    display: block;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-family: var(--font-mono);
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
</style>
