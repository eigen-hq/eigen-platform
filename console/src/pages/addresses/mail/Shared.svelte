<script lang="ts">
  // One shared mailbox (E-573): who reads it, who answers as it, the app
  // that answers it by itself (E-985), how they open it, and removing it.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { bytes } from "../../../lib/change";
  import { Doing } from "../../../lib/doing.svelte";
  import { initials, sharedUse } from "../../../lib/mailview";
  import { dayIn } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import AppIcon from "@cell/ui/AppIcon.svelte";
  import { mark } from "../../../lib/logos";
  import Switch from "../../deploy/Switch.svelte";

  type Boxes = components["schemas"]["Mailboxes"];
  let {
    box: sm,
    boxes,
    onchanged,
    ongone,
    onclose,
  }: {
    box: NonNullable<Boxes["shared"]>[number];
    boxes: Boxes;
    onchanged: () => unknown;
    ongone: (said: string) => void;
    onclose: () => void;
  } = $props();

  const doing = new Doing(() => onchanged());
  let reader = $state("");
  let readerSends = $state(false);
  let removing = $state(false);
  // Who may be added: active people with a mailbox of their own here.
  const canRead = $derived(boxes.mailboxes.filter((m) => m.person === "active" && !sm.people.some((p) => p.username === m.name)));
  const STATE: Record<string, string> = { reads: "", locked: "locked", noMailbox: "needs a mailbox of their own" };

  const setPerson = (username: string, sends: boolean) =>
    doing.act("p", async () => {
      must(await api.PUT("/v0/shared-mailboxes/{name}/people/{username}", { params: { path: { name: sm.name, username } }, body: { sends } }));
      reader = "";
      readerSends = false;
      return "";
    });
  const takeAway = (username: string) =>
    doing.act("p", async () => {
      must(await api.DELETE("/v0/shared-mailboxes/{name}/people/{username}", { params: { path: { name: sm.name, username } } }));
      return "";
    });
  // The apps that can answer mail by themselves and do not read this one yet.
  const canAnswer = $derived(boxes.mailApps.filter((a) => !sm.apps.some((x) => x.name === a.name)));
  const setApp = (app: string, sends: boolean) =>
    doing.act("p", async () => {
      must(await api.PUT("/v0/shared-mailboxes/{name}/apps/{app}", { params: { path: { name: sm.name, app } }, body: { sends } }));
      return "";
    });
  const takeApp = (app: string) =>
    doing.act("p", async () => {
      must(await api.DELETE("/v0/shared-mailboxes/{name}/apps/{app}", { params: { path: { name: sm.name, app } } }));
      return "";
    });
  const remove = () =>
    doing.act("p", async () => {
      const { name, address } = sm;
      must(await api.DELETE("/v0/shared-mailboxes/{name}", { params: { path: { name } } }));
      ongone(`${address} is gone with its mail. Mail to it bounces now.`);
      return "";
    });
</script>

<Sheet title={sm.address} icon="mail" mid {onclose}>
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{sm.description}</span>
      <span class="ap-z"><span class="zs {sharedUse(sm).reads ? '' : 'off'}"><i></i>{sharedUse(sm).reads ? "Shared" : "Nobody reads it"}</span><span>{sm.used ? `${bytes(sm.used)} of mail` : "Empty"}, since {dayIn(sm.created)}</span></span>
    </div>
  </div>
  <h3 class="sh-h">Who reads it</h3>
  <div class="pcard">
    {#each sm.people as p (p.username)}
      <Row title={p.name || p.username} note={STATE[p.state] ?? p.state}>
        {#snippet lead()}<span class="fa" class:on={p.sends} data-i={initials(p.name || p.username)}></span>{/snippet}
        {#snippet trail()}
          <span class="an" aria-hidden="true">answers too</span>
          <Switch on={p.sends} label="{p.name || p.username} answers as {sm.address}" disabled={doing.busy === "p"} onflip={() => setPerson(p.username, !p.sends)} />
          <button class="b" disabled={doing.busy === "p"} onclick={() => takeAway(p.username)}>Take away</button>
        {/snippet}
      </Row>
    {:else}
      <Row icon="team" title="Nobody yet" note="its mail waits" />
    {/each}
  </div>
  {#if canRead.length}
    <form class="frm line" onsubmit={(e) => (e.preventDefault(), reader && setPerson(reader, readerSends))}>
      <select bind:value={reader} aria-label="Who reads it">
        <option value="" disabled>Pick a person</option>
        {#each canRead as m (m.name)}<option value={m.name}>{m.description || m.name}</option>{/each}
      </select>
      <label class="tick"><input type="checkbox" bind:checked={readerSends} />Answers too</label>
      <button class="b p" disabled={!reader || doing.busy === "p"}>Add</button>
    </form>
  {:else if !sm.people.length}
    <p class="sh-p">Give someone a mailbox first.</p>
  {/if}
  {#if sm.apps.length || canAnswer.length}
    <h3 class="sh-h">Answers by itself</h3>
    <div class="pcard">
      {#each sm.apps as a (a.name)}
        <Row title={a.title} note={a.state === "reads" ? "everyone who opens it sees this mail" : "gets no mail from here right now"}>
          {#snippet lead()}<AppIcon title={a.title} mark={mark([a.name])} size={32} />{/snippet}
          {#snippet trail()}
            <span class="an" aria-hidden="true">answers too</span>
            <Switch on={a.sends} label="{a.title} answers as {sm.address}" disabled={doing.busy === "p"} onflip={() => setApp(a.name, !a.sends)} />
            <button class="b" disabled={doing.busy === "p"} onclick={() => takeApp(a.name)}>Take away</button>
          {/snippet}
        </Row>
      {/each}
      {#each canAnswer as a (a.name)}
        <Row title={a.title} note="everyone who opens it would see this mail">
          {#snippet lead()}<AppIcon title={a.title} mark={mark([a.name])} size={32} />{/snippet}
          {#snippet trail()}<button class="b p" disabled={doing.busy === "p"} onclick={() => setApp(a.name, true)}>Let it answer</button>{/snippet}
        </Row>
      {/each}
    </div>
  {/if}
  {#if doing.tried.p}<Failure error={doing.tried.p.error} onretry={doing.tried.p.again} />{/if}
  <h3 class="sh-h">How they open it</h3>
  <p class="sh-p">In their own mail app, under Shared Folders. To answer as {sm.address}, they add it there as a sender.</p>
  <Tech cells={[["Folder (IMAP)", `Shared Folders/${sm.address}/INBOX`], ["Sending (SMTP)", `${boxes.host}, port ${boxes.smtpPort}, their own login`], ["Sender", sm.address]]} />
  <h3 class="sh-h">Remove</h3>
  {#if removing}
    <div class="cfm"><span>{bytes(sm.used)} of mail goes with it, for good. Mail to {sm.address} bounces after.</span><button class="b p" disabled={doing.busy === "p"} onclick={remove}>Remove</button><button class="b" onclick={() => (removing = false)}>Keep it</button></div>
  {:else}
    <div class="ap-a"><button class="b" onclick={() => (removing = true)}>Remove the shared mailbox</button></div>
  {/if}
</Sheet>

<style>
  .fa {
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--surface);
    font-weight: 600;
  }
  .on {
    box-shadow: inset 0 0 0 1.5px var(--viz);
  }
  .an {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: var(--s3);
  }
  .line select {
    flex: 1 1 200px;
    width: auto;
  }
</style>
