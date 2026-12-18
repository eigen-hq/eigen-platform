<script lang="ts">
  // One person's mailbox: its mail passwords, sharing it with several
  // people, and removing it.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { bytes } from "../../../lib/change";
  import { Doing } from "../../../lib/doing.svelte";
  import { day } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import "../../../ds/page/sheet.css";

  let {
    box,
    onchanged,
    ongone,
    onshared,
    onclose,
  }: {
    box: components["schemas"]["Mailboxes"]["mailboxes"][number];
    onchanged: () => unknown;
    /** It is removed: what to say on the page. */
    ongone: (said: string) => void;
    /** It became a shared mailbox of this name. */
    onshared: (name: string) => void;
    onclose: () => void;
  } = $props();

  const doing = new Doing(() => onchanged());
  let passwordFor = $state("");
  let secret = $state<{ id: string; value: string } | null>(null);
  let asking = $state<"" | "share" | "remove">("");
  let copied = $state(false);

  const addPassword = () =>
    doing.act("pw", async () => {
      const p = must(await api.POST("/v0/users/{name}/mailbox/passwords", { params: { path: { name: box.name } }, body: { description: passwordFor.trim() } }));
      secret = { id: p.id, value: p.secret };
      passwordFor = "";
      return "";
    });
  const removePassword = (id: string) =>
    doing.act("pw", async () => {
      must(await api.DELETE("/v0/users/{name}/mailbox/passwords/{id}", { params: { path: { name: box.name, id } } }));
      if (secret?.id === id) secret = null;
      return "";
    });
  const remove = () =>
    doing.act("box", async () => {
      const { name, address } = box;
      must(await api.DELETE("/v0/users/{name}/mailbox", { params: { path: { name } } }));
      ongone(`${address} is gone with its mail. Mail to it bounces now.`);
      return "";
    });
  const share = () =>
    doing.act("box", async () => {
      const m = must(await api.POST("/v0/users/{name}/mailbox/share", { params: { path: { name: box.name } }, body: {} }));
      onshared(m.name);
      return "";
    });
  const copy = (v: string) =>
    doing.act("copy", async () => {
      await navigator.clipboard.writeText(v);
      copied = true;
      setTimeout(() => (copied = false), 1600);
      return "";
    });
</script>

{#snippet failure(key: string)}{#if doing.tried[key]}<Failure error={doing.tried[key].error} onretry={doing.tried[key].again} />{/if}{/snippet}

<Sheet title={box.address} icon="mail" {onclose}>
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{box.description || box.name}</span>
      <span class="ap-z"><span class="zs {box.person === 'active' ? '' : 'off'}"><i></i>{box.person === "active" ? "In use" : box.person === "locked" ? "Locked" : "Person gone"}</span><span>{bytes(box.used)} of mail, since {day(box.created)}</span></span>
    </div>
  </div>
  {#if box.person !== "active"}<p class="sh-p">{box.person === "locked" ? "The person is locked: no mail password until an admin unlocks them." : "The person is gone; their mail stays until you remove the mailbox."}</p>{/if}
  {#if box.apps.length}<div class="pcard"><Row icon="apps" title="Apps that open it" note="{box.apps.map((a) => a.title).join(', ')}, as the person, with no mail password" /></div>{/if}
  <h3 class="sh-h">Mail passwords</h3>
  <div class="pcard">
    {#each box.passwords as p (p.id)}
      <Row icon="key" title={p.description} note="made {day(p.created)}">
        {#snippet trail()}<button class="b" disabled={doing.busy === "pw"} onclick={() => removePassword(p.id)}>End it</button>{/snippet}
      </Row>
    {:else}
      <Row icon="key" title="None yet" note="A phone or a mail program needs one to sign in." />
    {/each}
  </div>
  {#if secret}
    {@const s = secret}
    <div class="secret"><code>{s.value}</code><button class="b" onclick={() => copy(s.value)}><Icon name="copy" size={14} />{copied ? "Copied" : "Copy"}</button></div>
    <p class="sh-p">Shown only now. Enter it in the mail app with {box.address} as the user.</p>
  {/if}
  {#if box.person === "active"}
    <form class="frm line" onsubmit={(e) => (e.preventDefault(), passwordFor.trim() && addPassword())}>
      <input bind:value={passwordFor} placeholder="Where it is used, such as Phone" aria-label="Where the mail password is used" maxlength="100" />
      <button class="b p" disabled={!passwordFor.trim() || doing.busy === "pw"}>Make one</button>
    </form>
  {/if}
  {@render failure("pw")}{@render failure("copy")}
  <h3 class="sh-h">Share</h3>
  {#if asking === "share"}
    <div class="cfm"><span>Its {bytes(box.used)} of mail and every folder stay, and mail to {box.address} keeps arriving. Nobody signs in as {box.name} any more: its mail passwords end. Then you choose who reads it.</span><button class="b p" disabled={doing.busy === "box"} onclick={share}>Turn it into a shared mailbox</button><button class="b" onclick={() => (asking = "")}>Keep it</button></div>
  {:else}
    <p class="sh-p">For an address several people answer, such as contact@, or the mail of someone who left.</p>
    <div class="ap-a"><button class="b" onclick={() => (asking = "share")}>Turn into a shared mailbox</button></div>
  {/if}
  <h3 class="sh-h">Remove</h3>
  {#if asking === "remove"}
    <div class="cfm"><span>{bytes(box.used)} of mail goes with it, for good. Mail to {box.address} bounces after.</span><button class="b p" disabled={doing.busy === "box"} onclick={remove}>Remove</button><button class="b" onclick={() => (asking = "")}>Keep it</button></div>
  {:else}
    <div class="ap-a"><button class="b" onclick={() => (asking = "remove")}>Remove the mailbox</button></div>
  {/if}
  {@render failure("box")}
</Sheet>

<style>
  .line {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: var(--s3);
  }
  .line input {
    flex: 1 1 200px;
    width: auto;
  }
</style>
