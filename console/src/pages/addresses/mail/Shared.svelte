<script lang="ts">
  // One shared mailbox (E-573): who reads it, who answers as it, how they
  // open it, and removing it.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { bytes } from "../../../lib/change";
  import { Doing } from "../../../lib/doing.svelte";
  import { initials, sharedUse } from "../../../lib/mailview";
  import { day } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import "../../../ds/page/sheet.css";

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
  let sender = $state("");
  let removing = $state(false);
  // Who may be added: active people with a mailbox of their own here.
  const canRead = $derived(boxes.mailboxes.filter((m) => m.person === "active" && !sm.people.some((p) => p.username === m.name)));
  const sendsAs = $derived(sm.people.filter((p) => p.sends));
  const notSending = $derived(sm.people.filter((p) => !p.sends));
  const STATE: Record<string, string> = { reads: "reads it", locked: "locked: reads nothing until unlocked", noMailbox: "reads nothing: needs a mailbox of their own here" };

  const setPerson = (username: string, sends: boolean) =>
    doing.act("p", async () => {
      must(await api.PUT("/v0/shared-mailboxes/{name}/people/{username}", { params: { path: { name: sm.name, username } }, body: { sends } }));
      reader = sender = "";
      readerSends = false;
      return "";
    });
  const takeAway = (username: string) =>
    doing.act("p", async () => {
      must(await api.DELETE("/v0/shared-mailboxes/{name}/people/{username}", { params: { path: { name: sm.name, username } } }));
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

<Sheet title={sm.address} icon="mail" {onclose}>
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{sm.description}</span>
      <span class="ap-z"><span class="zs {sharedUse(sm.people).reads ? '' : 'off'}"><i></i>{sharedUse(sm.people).reads ? "Shared" : "Nobody reads it"}</span><span>{bytes(sm.used)} of mail, since {day(sm.created)}</span></span>
    </div>
  </div>
  <h3 class="sh-h">Who reads it</h3>
  <div class="pcard">
    {#each sm.people as p (p.username)}
      <Row title={p.name || p.username} note={STATE[p.state] ?? p.state}>
        {#snippet lead()}<span class="fa">{initials(p.name || p.username)}</span>{/snippet}
        {#snippet trail()}<button class="b" disabled={doing.busy === "p"} onclick={() => takeAway(p.username)}>Take away</button>{/snippet}
      </Row>
    {:else}
      <Row icon="team" title="Nobody yet" note="Mail to it arrives and waits. Add the people who answer it." />
    {/each}
  </div>
  {#if canRead.length}
    <form class="frm line" onsubmit={(e) => (e.preventDefault(), reader && setPerson(reader, readerSends))}>
      <select bind:value={reader} aria-label="Who reads it">
        <option value="" disabled>Pick a person</option>
        {#each canRead as m (m.name)}<option value={m.name}>{m.description || m.name}</option>{/each}
      </select>
      <label class="tick"><input type="checkbox" bind:checked={readerSends} />Also sends as it</label>
      <button class="b p" disabled={!reader || doing.busy === "p"}>Add</button>
    </form>
  {:else if !sm.people.length}
    <p class="sh-p">People read it with the login of their own mailbox here. Give someone a mailbox first.</p>
  {/if}
  <h3 class="sh-h">Who sends as it</h3>
  <div class="pcard">
    {#each sendsAs as p (p.username)}
      <Row title={p.name || p.username} note={p.state === "reads" ? `sends as ${sm.address}` : `may send as ${sm.address}, but ${STATE[p.state] ?? p.state}`}>
        {#snippet lead()}<span class="fa">{initials(p.name || p.username)}</span>{/snippet}
        {#snippet trail()}<button class="b" disabled={doing.busy === "p"} onclick={() => setPerson(p.username, false)}>Only reads</button>{/snippet}
      </Row>
    {:else}
      <Row icon="out" title="Nobody" note="The mail server refuses mail from {sm.address} until someone may." />
    {/each}
  </div>
  {#if notSending.length}
    <form class="frm line" onsubmit={(e) => (e.preventDefault(), sender && setPerson(sender, true))}>
      <select bind:value={sender} aria-label="Who sends as it">
        <option value="" disabled>Pick a reader</option>
        {#each notSending as p (p.username)}<option value={p.username}>{p.name || p.username}</option>{/each}
      </select>
      <button class="b p" disabled={!sender || doing.busy === "p"}>Let them send</button>
    </form>
  {/if}
  {#if doing.tried.p}<Failure error={doing.tried.p.error} onretry={doing.tried.p.again} />{/if}
  <h3 class="sh-h">How they open it</h3>
  <p class="sh-p">In their own mail app, signed in as themselves: it shows under Shared Folders, {sm.address}. To answer as {sm.address}, they add it as a sender address in the app. Apps of the cell that read their mail see it too.</p>
  <Tech cells={[["Folder (IMAP)", `Shared Folders/${sm.address}/INBOX`], ["Sending (SMTP)", `${boxes.host}, port ${boxes.smtpPort}, their own login`], ["Sender", sm.address]]} />
  <h3 class="sh-h">Remove</h3>
  {#if removing}
    <div class="cfm"><span>{bytes(sm.used)} of mail goes with it, for good, and nobody reads it any more. Mail to {sm.address} bounces after.</span><button class="b p" disabled={doing.busy === "p"} onclick={remove}>Remove</button><button class="b" onclick={() => (removing = false)}>Keep it</button></div>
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
